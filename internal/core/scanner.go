package core

import (
	"container/heap"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	topFilesCap   = 5000
	deniedListCap = 2000
)

type dirNode struct {
	name     string
	parent   *dirNode
	ownSize  int64
	size     int64
	files    int64
	subFiles int64
	children []*dirNode
	denied   bool
}

// FileEntry é um arquivo da lista dos maiores.
type FileEntry struct {
	Name     string `json:"name"`
	Ext      string `json:"ext"`
	Type     string `json:"type"`
	Category string `json:"category"`
	Path     string `json:"path"`
	Dir      string `json:"dir"`
	Size     int64  `json:"size"`
	ModTime  int64  `json:"modTime"` // Unix ms
	// Protected: fica em uma pasta crítica do Windows (nome da pasta crítica).
	// Preenchido ao montar a lista; o arquivo aparece, mas nunca é apagado.
	Protected string `json:"protected"`
}

type fileHeap []FileEntry

func (h fileHeap) Len() int            { return len(h) }
func (h fileHeap) Less(i, j int) bool  { return h[i].Size < h[j].Size }
func (h fileHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *fileHeap) Push(x interface{}) { *h = append(*h, x.(FileEntry)) }
func (h *fileHeap) Pop() interface{} {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// ScanProgress é enviado periodicamente à interface.
type ScanProgress struct {
	ScanID      string `json:"scanId"`
	Current     string `json:"current"`
	Files       int64  `json:"files"`
	Dirs        int64  `json:"dirs"`
	Bytes       int64  `json:"bytes"`
	Denied      int64  `json:"denied"`
	ElapsedMs   int64  `json:"elapsedMs"`
	Running     bool   `json:"running"`
	Cancelled   bool   `json:"cancelled"`
	Partial     bool   `json:"partial"`
	ErrorReason string `json:"error"`
}

// CategoryStat agrega espaço por categoria.
type CategoryStat struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Bytes int64  `json:"bytes"`
	Files int64  `json:"files"`
}

// Scan guarda o resultado de uma análise.
type Scan struct {
	ID       string
	Root     string
	started  time.Time
	finished time.Time
	cancel   context.CancelFunc

	root *dirNode

	filesN, dirsN, bytesN, deniedN, linksN atomic.Int64
	current                                atomic.Value
	running, cancelled                     atomic.Bool

	mu       sync.Mutex
	top      fileHeap
	topMin   atomic.Int64
	cats     map[string]*CategoryStat
	denied   []string
	errItems []string
	done     chan struct{}
}

// NewScan cria uma análise (ainda não iniciada).
func NewScan(root string) *Scan {
	s := &Scan{ID: newID(), Root: root, cats: map[string]*CategoryStat{}, done: make(chan struct{})}
	s.current.Store(root)
	return s
}

// Start executa a varredura em segundo plano.
func (s *Scan) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.started = time.Now()
	s.running.Store(true)
	s.root = &dirNode{name: s.Root}
	go func() {
		defer close(s.done)
		defer cancel()
		workers := runtime.NumCPU() * 2
		if workers < 4 {
			workers = 4
		}
		if workers > 32 {
			workers = 32
		}
		sem := make(chan struct{}, workers)
		var wg sync.WaitGroup
		s.walk(ctx, s.root, s.Root, sem, &wg)
		wg.Wait()
		finalize(s.root)
		if ctx.Err() != nil {
			s.cancelled.Store(true)
		}
		s.finished = time.Now()
		s.running.Store(false)
	}()
}

// Cancel interrompe a análise; o resultado fica marcado como parcial.
func (s *Scan) Cancel() {
	if s.cancel != nil {
		s.cancel()
	}
}

// Wait bloqueia até o fim da análise.
func (s *Scan) Wait() { <-s.done }

// Done indica se terminou.
func (s *Scan) Done() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

func (s *Scan) walk(ctx context.Context, n *dirNode, path string, sem chan struct{}, wg *sync.WaitGroup) {
	if ctx.Err() != nil {
		return
	}
	s.current.Store(path)
	s.dirsN.Add(1)
	f, err := os.Open(path)
	if err != nil {
		s.recordDenied(n, path, err)
		return
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		s.recordDenied(n, path, err)
	}
	type fileHit struct {
		name string
		size int64
		mod  int64
	}
	var subdirs []*dirNode
	var subpaths []string
	var big []fileHit
	localCats := map[string][2]int64{}
	min := s.topMin.Load()
	for _, e := range entries {
		if ctx.Err() != nil {
			return
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if isLinkLike(info) {
			s.linksN.Add(1)
			continue
		}
		if info.IsDir() {
			child := &dirNode{name: e.Name(), parent: n}
			subdirs = append(subdirs, child)
			subpaths = append(subpaths, filepath.Join(path, e.Name()))
			continue
		}
		size := info.Size()
		n.ownSize += size
		n.files++
		s.filesN.Add(1)
		s.bytesN.Add(size)
		cat := CategoryOf(e.Name())
		c := localCats[cat]
		c[0] += size
		c[1]++
		localCats[cat] = c
		if size > min {
			big = append(big, fileHit{e.Name(), size, info.ModTime().UnixMilli()})
		}
	}
	n.children = subdirs
	if len(localCats) > 0 || len(big) > 0 {
		s.mu.Lock()
		for k, v := range localCats {
			cs := s.cats[k]
			if cs == nil {
				cs = &CategoryStat{Key: k, Label: CategoryLabel(k)}
				s.cats[k] = cs
			}
			cs.Bytes += v[0]
			cs.Files += v[1]
		}
		for _, b := range big {
			if len(s.top) >= topFilesCap && b.size <= s.top[0].Size {
				continue
			}
			fe := FileEntry{Name: b.name, Ext: strings.ToLower(filepath.Ext(b.name)), Path: filepath.Join(path, b.name), Dir: path, Size: b.size, ModTime: b.mod}
			fe.Category = CategoryOf(b.name)
			fe.Type = TypeLabel(b.name)
			heap.Push(&s.top, fe)
			if len(s.top) > topFilesCap {
				heap.Pop(&s.top)
			}
			if len(s.top) >= topFilesCap {
				s.topMin.Store(s.top[0].Size)
			}
		}
		s.mu.Unlock()
	}
	for i, child := range subdirs {
		select {
		case sem <- struct{}{}:
			wg.Add(1)
			go func(c *dirNode, p string) {
				defer wg.Done()
				defer func() { <-sem }()
				s.walk(ctx, c, p, sem, wg)
			}(child, subpaths[i])
		default:
			s.walk(ctx, child, subpaths[i], sem, wg)
		}
	}
}

func (s *Scan) recordDenied(n *dirNode, path string, err error) {
	n.denied = true
	s.deniedN.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if errors.Is(err, fs.ErrPermission) {
		if len(s.denied) < deniedListCap {
			s.denied = append(s.denied, path)
		}
	} else if len(s.errItems) < deniedListCap {
		s.errItems = append(s.errItems, path)
	}
}

func finalize(n *dirNode) {
	n.size = n.ownSize
	n.subFiles = n.files
	for _, c := range n.children {
		finalize(c)
		n.size += c.size
		n.subFiles += c.subFiles
	}
}

// Progress devolve o andamento atual.
func (s *Scan) Progress() ScanProgress {
	cur, _ := s.current.Load().(string)
	end := time.Now()
	if !s.running.Load() && !s.finished.IsZero() {
		end = s.finished
	}
	return ScanProgress{
		ScanID: s.ID, Current: cur, Files: s.filesN.Load(), Dirs: s.dirsN.Load(), Bytes: s.bytesN.Load(),
		Denied: s.deniedN.Load(), ElapsedMs: end.Sub(s.started).Milliseconds(), Running: s.running.Load(),
		Cancelled: s.cancelled.Load(), Partial: s.cancelled.Load(),
	}
}

// ScanSummary é o resumo final.
type ScanSummary struct {
	ScanID       string         `json:"scanId"`
	Root         string         `json:"root"`
	Files        int64          `json:"files"`
	Dirs         int64          `json:"dirs"`
	Bytes        int64          `json:"bytes"`
	Partial      bool           `json:"partial"`
	Cancelled    bool           `json:"cancelled"`
	Denied       []string       `json:"denied"`
	DeniedTotal  int64          `json:"deniedTotal"`
	Errors       []string       `json:"errors"`
	LinksSkipped int64          `json:"linksSkipped"`
	Categories   []CategoryStat `json:"categories"`
	DurationMs   int64          `json:"durationMs"`
	FinishedAt   int64          `json:"finishedAt"`
}

// Summary monta o resumo (somente após o término).
func (s *Scan) Summary() ScanSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	cats := make([]CategoryStat, 0, len(s.cats))
	for _, c := range s.cats {
		cats = append(cats, *c)
	}
	sort.Slice(cats, func(i, j int) bool { return cats[i].Bytes > cats[j].Bytes })
	denied := append([]string(nil), s.denied...)
	sort.Strings(denied)
	errs := append([]string(nil), s.errItems...)
	sort.Strings(errs)
	return ScanSummary{
		ScanID: s.ID, Root: s.Root, Files: s.filesN.Load(), Dirs: s.dirsN.Load(), Bytes: s.bytesN.Load(),
		Partial: s.cancelled.Load(), Cancelled: s.cancelled.Load(), Denied: denied, DeniedTotal: s.deniedN.Load(),
		Errors: errs, LinksSkipped: s.linksN.Load(), Categories: cats,
		DurationMs: s.finished.Sub(s.started).Milliseconds(), FinishedAt: s.finished.UnixMilli(),
	}
}

// LevelChild é uma subpasta no nível exibido.
type LevelChild struct {
	Name    string  `json:"name"`
	Path    string  `json:"path"`
	Size    int64   `json:"size"`
	Files   int64   `json:"files"`
	Percent float64 `json:"percent"`
	Denied  bool    `json:"denied"`
	HasSub  bool    `json:"hasSub"`
	// Protected: pasta crítica do Windows (ou dentro de uma): nome dela.
	Protected string `json:"protected"`
}

// Level descreve uma pasta da árvore analisada.
type Level struct {
	Path        string       `json:"path"`
	Size        int64        `json:"size"`
	Files       int64        `json:"files"`
	OwnFiles    int64        `json:"ownFiles"`
	OwnSize     int64        `json:"ownSize"`
	Denied      bool         `json:"denied"`
	Children    []LevelChild `json:"children"`
	Breadcrumbs []Crumb      `json:"breadcrumbs"`
	// Protected: a pasta exibida fica em uma pasta crítica do Windows.
	Protected    string `json:"protected"`
	ProtectedWhy string `json:"protectedWhy"`
}

// Crumb é um item da trilha de navegação.
type Crumb struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func (s *Scan) find(path string) *dirNode {
	if samePath(path, s.Root) || path == "" {
		return s.root
	}
	rel, err := filepath.Rel(s.Root, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return nil
	}
	n := s.root
	for _, part := range strings.Split(rel, `\`) {
		var next *dirNode
		for _, c := range n.children {
			if strings.EqualFold(c.name, part) {
				next = c
				break
			}
		}
		if next == nil {
			return nil
		}
		n = next
	}
	return n
}

// Level devolve o conteúdo de uma pasta analisada.
func (s *Scan) Level(path string) (Level, error) {
	if !s.Done() {
		return Level{}, errors.New("a análise ainda está em andamento")
	}
	n := s.find(path)
	if n == nil {
		return Level{}, errors.New("pasta não encontrada nesta análise")
	}
	if path == "" {
		path = s.Root
	}
	lv := Level{Path: path, Size: n.size, Files: n.subFiles, OwnFiles: n.files, OwnSize: n.ownSize, Denied: n.denied}
	prot := SystemProtection()
	if d, ok := prot.Find(path); ok {
		lv.Protected, lv.ProtectedWhy = d.Label, d.Why
	}
	for _, c := range n.children {
		pct := 0.0
		if n.size > 0 {
			pct = float64(c.size) * 100 / float64(n.size)
		}
		child := LevelChild{Name: c.name, Path: filepath.Join(path, c.name), Size: c.size, Files: c.subFiles, Percent: pct, Denied: c.denied, HasSub: len(c.children) > 0}
		if d, ok := prot.Find(child.Path); ok {
			child.Protected = d.Label
		}
		lv.Children = append(lv.Children, child)
	}
	sort.Slice(lv.Children, func(i, j int) bool { return lv.Children[i].Size > lv.Children[j].Size })
	rel, _ := filepath.Rel(s.Root, path)
	lv.Breadcrumbs = []Crumb{{Name: s.Root, Path: s.Root}}
	if rel != "." && rel != "" {
		cur := s.Root
		for _, part := range strings.Split(rel, `\`) {
			cur = filepath.Join(cur, part)
			lv.Breadcrumbs = append(lv.Breadcrumbs, Crumb{Name: part, Path: cur})
		}
	}
	return lv, nil
}

// TopFiles devolve os maiores arquivos dentro de "under".
func (s *Scan) TopFiles(under string) []FileEntry {
	s.mu.Lock()
	all := append([]FileEntry(nil), s.top...)
	s.mu.Unlock()
	out := all[:0]
	prot := SystemProtection()
	for _, f := range all {
		if under == "" || samePath(under, s.Root) || IsWithin(under, f.Path, false) {
			if d, ok := prot.Find(f.Path); ok {
				f.Protected = d.Label
			}
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out
}
