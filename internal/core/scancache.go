package core

import (
	"bufio"
	"compress/gzip"
	"container/heap"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// A última análise completa fica guardada em disco, para a tela Análise de
// espaço abrir na hora com o resultado anterior, sem ler o disco de novo. O
// arquivo tem só o que a análise já mostrava: nomes e tamanhos das pastas e a
// lista dos maiores arquivos. Nunca o conteúdo de nenhum arquivo.
//
// Formato: o texto scanFileMagic e, compactado (gzip), o cabeçalho em JSON
// seguido da árvore de pastas em pré-ordem (nome, tamanho dos arquivos soltos,
// quantidade de arquivos, marcas e número de subpastas).

const (
	scanFileMagic   = "RXSCAN1\n"
	scanFileName    = "ultima.rxscan"
	scanFileVersion = 1
	scanMaxMeta     = 64 << 20   // cabeçalho (inclui os 5.000 maiores arquivos)
	scanMaxName     = 1 << 16    // um nome de pasta
	scanMaxNodes    = 50_000_000 // pastas num arquivo
	scanSlab        = 4096
)

var errScanFile = errors.New("a análise guardada está corrompida ou é de outra versão")

// scanSaveMu: uma gravação por vez (duas análises terminando juntas usariam o
// mesmo arquivo temporário).
var scanSaveMu sync.Mutex

type scanFileMeta struct {
	Version  int            `json:"version"`
	Root     string         `json:"root"`
	Finished int64          `json:"finished"` // Unix ms
	Duration int64          `json:"durationMs"`
	Files    int64          `json:"files"`
	Dirs     int64          `json:"dirs"`
	Bytes    int64          `json:"bytes"`
	Denied   int64          `json:"denied"`
	Links    int64          `json:"links"`
	Nodes    int64          `json:"nodes"`
	Cats     []CategoryStat `json:"cats"`
	DeniedL  []string       `json:"deniedList"`
	Errors   []string       `json:"errors"`
	Top      []FileEntry    `json:"top"`
}

// LastScanFile é o arquivo da última análise guardada dentro de dir.
func LastScanFile(dir string) string { return filepath.Join(dir, scanFileName) }

// SaveLast guarda a análise em dir, no lugar da anterior. Só análises
// completas são guardadas: uma interrompida mostraria números parciais como
// se fossem o disco inteiro.
func (s *Scan) SaveLast(dir string) error {
	if !s.Done() || s.cancelled.Load() || s.root == nil {
		return errors.New("só análises completas são guardadas")
	}
	scanSaveMu.Lock()
	defer scanSaveMu.Unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	p := LastScanFile(dir)
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = s.writeTo(f)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, p)
}

func (s *Scan) writeTo(w io.Writer) error {
	s.mu.Lock()
	meta := scanFileMeta{
		Version: scanFileVersion, Root: s.Root, Finished: s.finished.UnixMilli(), Duration: s.finished.Sub(s.started).Milliseconds(),
		Files: s.filesN.Load(), Dirs: s.dirsN.Load(), Bytes: s.bytesN.Load(), Denied: s.deniedN.Load(), Links: s.linksN.Load(),
		DeniedL: append([]string(nil), s.denied...), Errors: append([]string(nil), s.errItems...),
		Top: append([]FileEntry(nil), s.top...),
	}
	for _, c := range s.cats {
		meta.Cats = append(meta.Cats, *c)
	}
	s.mu.Unlock()
	meta.Nodes = countNodes(s.root)
	head, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, scanFileMagic); err != nil {
		return err
	}
	zw, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	bw := bufio.NewWriterSize(zw, 1<<20)
	var num [binary.MaxVarintLen64]byte
	put := func(v uint64) { bw.Write(num[:binary.PutUvarint(num[:], v)]) }
	put(uint64(len(head)))
	bw.Write(head)
	var walk func(n *dirNode)
	walk = func(n *dirNode) {
		put(uint64(len(n.name)))
		bw.WriteString(n.name)
		put(uint64(n.ownSize))
		put(uint64(n.files))
		var flags byte
		if n.denied {
			flags |= 1
		}
		bw.WriteByte(flags)
		put(uint64(len(n.children)))
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(s.root)
	if err := bw.Flush(); err != nil { // o bufio guarda o primeiro erro de escrita
		return err
	}
	return zw.Close()
}

func countNodes(n *dirNode) int64 {
	total := int64(1)
	for _, c := range n.children {
		total += countNodes(c)
	}
	return total
}

// LoadLastScan lê a análise guardada em dir e a devolve pronta para consulta
// (Summary, Level, TopFiles, Treemap), como se tivesse acabado de terminar.
// Um arquivo estragado ou de outra versão devolve erro e nada é usado.
func LoadLastScan(dir string) (*Scan, error) {
	f, err := os.Open(LastScanFile(dir))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readScan(f)
}

func readScan(r io.Reader) (*Scan, error) {
	magic := make([]byte, len(scanFileMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != scanFileMagic {
		return nil, errScanFile
	}
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, errScanFile
	}
	defer zr.Close()
	br := bufio.NewReaderSize(zr, 1<<20)
	get := func(max uint64) (uint64, error) {
		v, err := binary.ReadUvarint(br)
		if err != nil || v > max {
			return 0, errScanFile
		}
		return v, nil
	}
	n, err := get(scanMaxMeta)
	if err != nil {
		return nil, err
	}
	head := make([]byte, n)
	if _, err := io.ReadFull(br, head); err != nil {
		return nil, errScanFile
	}
	var meta scanFileMeta
	if json.Unmarshal(head, &meta) != nil || meta.Version != scanFileVersion || meta.Root == "" || meta.Duration < 0 ||
		meta.Nodes < 1 || meta.Nodes > scanMaxNodes || len(meta.Top) > topFilesCap {
		return nil, errScanFile
	}

	// As pastas são criadas em blocos: menos trabalho para o coletor de lixo.
	var slab []dirNode
	newNode := func() *dirNode {
		if len(slab) == 0 {
			slab = make([]dirNode, scanSlab)
		}
		nd := &slab[0]
		slab = slab[1:]
		return nd
	}
	var nodes int64
	nameBuf := make([]byte, 0, 512)
	readNode := func(parent *dirNode) (*dirNode, uint64, error) {
		if nodes++; nodes > meta.Nodes {
			return nil, 0, errScanFile
		}
		l, err := get(scanMaxName)
		if err != nil {
			return nil, 0, err
		}
		if uint64(cap(nameBuf)) < l {
			nameBuf = make([]byte, l)
		}
		nameBuf = nameBuf[:l]
		if _, err := io.ReadFull(br, nameBuf); err != nil {
			return nil, 0, errScanFile
		}
		own, err := get(math.MaxInt64)
		if err != nil {
			return nil, 0, err
		}
		files, err := get(math.MaxInt64)
		if err != nil {
			return nil, 0, err
		}
		flags, err := br.ReadByte()
		if err != nil {
			return nil, 0, errScanFile
		}
		kids, err := get(uint64(meta.Nodes))
		if err != nil {
			return nil, 0, err
		}
		nd := newNode()
		nd.name, nd.parent, nd.ownSize, nd.files, nd.denied = string(nameBuf), parent, int64(own), int64(files), flags&1 != 0
		return nd, kids, nil
	}

	// Sem recursão: um arquivo estragado não consegue estourar a pilha.
	type frame struct {
		n    *dirNode
		left uint64
	}
	root, kids, err := readNode(nil)
	if err != nil {
		return nil, err
	}
	stack := []frame{{root, kids}}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.left == 0 {
			stack = stack[:len(stack)-1]
			continue
		}
		top.left--
		parent := top.n
		c, ck, err := readNode(parent)
		if err != nil {
			return nil, err
		}
		parent.children = append(parent.children, c)
		if ck > 0 {
			stack = append(stack, frame{c, ck})
		}
	}
	if _, err := br.ReadByte(); err != io.EOF { // nada pode sobrar depois da árvore
		return nil, errScanFile
	}
	finalize(root)
	// Conferência: a árvore lida tem de bater com os totais do cabeçalho.
	if nodes != meta.Nodes || root.size != meta.Bytes || root.subFiles != meta.Files || !samePath(root.name, meta.Root) {
		return nil, errScanFile
	}

	s := &Scan{ID: newID(), Root: meta.Root, cats: map[string]*CategoryStat{}, done: make(chan struct{})}
	s.finished = time.UnixMilli(meta.Finished)
	s.started = s.finished.Add(-time.Duration(meta.Duration) * time.Millisecond)
	s.root = root
	s.current.Store(meta.Root)
	s.filesN.Store(meta.Files)
	s.dirsN.Store(meta.Dirs)
	s.bytesN.Store(meta.Bytes)
	s.deniedN.Store(meta.Denied)
	s.linksN.Store(meta.Links)
	for i := range meta.Cats {
		c := meta.Cats[i]
		s.cats[c.Key] = &c
	}
	s.denied, s.errItems = meta.DeniedL, meta.Errors
	s.top = fileHeap(meta.Top)
	for i := range s.top {
		s.top[i].Protected = "" // é calculado na hora de mostrar
	}
	heap.Init(&s.top)
	if len(s.top) >= topFilesCap {
		s.topMin.Store(s.top[0].Size)
	}
	close(s.done)
	return s, nil
}
