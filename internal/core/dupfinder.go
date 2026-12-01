package core

// Arquivos repetidos: procura, só lendo, arquivos com exatamente o mesmo
// conteúdo dentro de uma pasta (ou de um disco inteiro) e manda para a
// Lixeira as cópias que o usuário escolher. Em cada grupo pelo menos um
// arquivo sempre fica.
//
// Como compara: primeiro pelo tamanho (sem ler nada), depois pelo começo e
// fim de cada arquivo e, só para quem continuar igual, pelo conteúdo inteiro
// (SHA-256). Hard links (o mesmo arquivo com dois nomes) não contam como
// cópia. Arquivos que estão só na nuvem (OneDrive) não são lidos, para não
// serem baixados.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// dupMaxGroups limita a lista (grupos demais ficam para uma próxima busca).
const dupMaxGroups = 20000

// dupEdge: quanto é lido do começo e do fim de cada arquivo na 2ª etapa.
const dupEdge = 64 << 10

// dupSkipDirs não são abertas: pastas de controle e de dependências, onde
// arquivos iguais são normais e apagar um estraga o projeto.
var dupSkipDirs = map[string]bool{
	"node_modules": true, ".venv": true, "venv": true, "__pycache__": true,
	".gradle": true, ".m2": true, ".nuget": true, ".cargo": true, ".rustup": true,
}

// dupProgramExt são partes de programas: iguais em vários lugares de propósito.
var dupProgramExt = map[string]bool{
	".dll": true, ".sys": true, ".ocx": true, ".drv": true, ".mui": true, ".cat": true, ".manifest": true,
}

// DupFile é um arquivo de um grupo de repetidos.
type DupFile struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	Rel        string `json:"rel"`
	Mod        int64  `json:"mod"` // ms
	Keep       bool   `json:"keep"`
	Selectable bool   `json:"selectable"`
	Reason     string `json:"reason"`
	Sent       bool   `json:"sent"`
	fid        FileID
}

// DupGroup reúne arquivos com o mesmo conteúdo.
type DupGroup struct {
	ID    string    `json:"id"`
	Size  int64     `json:"size"`
	Hash  string    `json:"hash"`
	Ext   string    `json:"ext"`
	Files []DupFile `json:"files"`
}

// DupScanResult é o resultado da busca.
type DupScanResult struct {
	ID         string         `json:"id"`
	Root       string         `json:"root"`
	MinSize    int64          `json:"minSize"`
	Groups     []DupGroup     `json:"groups"`
	Files      int            `json:"files"`     // arquivos lidos na listagem
	Compared   int            `json:"compared"`  // arquivos com o conteúdo comparado
	ReadBytes  int64          `json:"readBytes"` // quanto foi lido para comparar
	Skipped    int            `json:"skipped"`   // links, pastas de controle e dependências
	CloudOnly  int            `json:"cloudOnly"` // só na nuvem: não foram lidos
	HardLinks  int            `json:"hardLinks"`
	Denied     int            `json:"denied"`
	Truncated  bool           `json:"truncated"`
	Cancelled  bool           `json:"cancelled"`
	DurationMs int64          `json:"durationMs"`
	Bin        RecycleBinInfo `json:"bin"`
}

// DupFindProgress informa o andamento (evento "dupfind:progress").
type DupFindProgress struct {
	Phase string `json:"phase"` // "list", "edge", "full"
	Files int    `json:"files"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Bytes int64  `json:"bytes"`
	File  string `json:"file"`
}

// DupCleanResult resume o envio à Lixeira.
type DupCleanResult struct {
	OpID      string         `json:"opId"`
	Sent      []TrashOutcome `json:"sent"`
	Preserved []TrashOutcome `json:"preserved"`
	Freed     int64          `json:"freed"`
	Bin       RecycleBinInfo `json:"bin"`
	Groups    []DupGroup     `json:"groups"` // a lista inteira, já atualizada
}

// DupScan guarda a última busca, para o envio conferir cada arquivo.
type DupScan struct {
	ID     string
	root   string
	guard  *Guard
	mu     sync.Mutex
	result DupScanResult
}

type dupCand struct {
	path string
	size int64
	mod  int64
}

func isCloudOnly(fi fs.FileInfo) bool {
	a, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return ok && a != nil && a.FileAttributes&(attrRecallOnOpen|attrRecallOnDataAccess|windows.FILE_ATTRIBUTE_OFFLINE) != 0
}

func isHiddenSystem(fi fs.FileInfo) bool {
	const hs = windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM
	a, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return ok && a != nil && a.FileAttributes&hs == hs
}

// FindDuplicates procura arquivos repetidos dentro de root (já validada para
// leitura). Arquivos menores que minSize ficam de fora. Somente leitura.
func FindDuplicates(ctx context.Context, g *Guard, root string, minSize int64, onProgress func(DupFindProgress)) (*DupScan, error) {
	start := time.Now()
	fi, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("\"%s\" não é uma pasta", root)
	}
	if minSize < 1 {
		minSize = 1
	}
	ds := &DupScan{ID: newID(), root: root, guard: g}
	res := &ds.result
	*res = DupScanResult{ID: ds.ID, Root: root, MinSize: minSize}
	report := func(p DupFindProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	// 1) Lista os arquivos e agrupa por tamanho (sem ler o conteúdo).
	bySize := map[int64][]dupCand{}
	// AppData (dados dos programas) fica de fora e protegido, a não ser que a
	// pasta escolhida seja dentro dele: aí a escolha foi sua.
	appData := appDataDirs()
	rootInAppData := containsPath(appData, root)
	if rootInAppData {
		appData = nil
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if ctx.Err() != nil || depth > 256 {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			res.Denied++
			return
		}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			info, err := os.Lstat(p)
			if err != nil {
				res.Denied++
				continue
			}
			if isLinkLike(info) {
				res.Skipped++
				continue
			}
			if info.IsDir() {
				name := strings.ToLower(e.Name())
				if emptyControlDirs[name] || dupSkipDirs[name] || isHiddenSystem(info) ||
					(!rootInAppData && containsPath(appData, p)) {
					res.Skipped++
					continue
				}
				walk(p, depth+1)
				continue
			}
			if !info.Mode().IsRegular() {
				continue
			}
			res.Files++
			if res.Files%2000 == 0 {
				report(DupFindProgress{Phase: "list", Files: res.Files, File: p})
			}
			if info.Size() < minSize || isHiddenSystem(info) {
				continue
			}
			if isCloudOnly(info) {
				res.CloudOnly++
				continue
			}
			bySize[info.Size()] = append(bySize[info.Size()], dupCand{p, info.Size(), info.ModTime().UnixMilli()})
		}
	}
	walk(root, 0)

	var groups [][]dupCand
	total := 0
	for _, list := range bySize {
		if len(list) > 1 {
			groups = append(groups, list)
			total += len(list)
		}
	}
	// Maiores primeiro: se a busca for cancelada, o que já foi comparado é o que mais ocupa.
	sort.Slice(groups, func(a, b int) bool { return groups[a][0].size > groups[b][0].size })

	// 2) Hard links: o mesmo arquivo com dois nomes não é cópia.
	ids := map[string]FileID{}
	for gi, list := range groups {
		seen := map[FileID]bool{}
		kept := list[:0]
		for _, c := range list {
			fid, err := fileIdentity(c.path)
			if err == nil && !fid.IsZero() {
				if seen[fid] {
					res.HardLinks++
					continue
				}
				seen[fid] = true
				ids[c.path] = fid
			}
			kept = append(kept, c)
		}
		groups[gi] = kept
	}

	// 3) Começo e fim de cada arquivo; 4) conteúdo inteiro de quem empatou.
	done := 0
	var final [][]dupCand
	var hashes []string
	for _, list := range groups {
		if ctx.Err() != nil {
			break
		}
		if len(list) < 2 {
			continue
		}
		sub := [][]dupCand{list}
		if list[0].size > 2*dupEdge {
			byEdge := map[string][]dupCand{}
			for _, c := range list {
				done++
				h, n, err := edgeHash(c.path, c.size)
				res.ReadBytes += n
				if err != nil {
					res.Denied++
					continue
				}
				byEdge[h] = append(byEdge[h], c)
			}
			report(DupFindProgress{Phase: "edge", Files: res.Files, Done: done, Total: total, Bytes: res.ReadBytes, File: list[0].path})
			sub = sub[:0]
			for _, l := range byEdge {
				if len(l) > 1 {
					sub = append(sub, l)
				}
			}
		} else {
			done += len(list)
		}
		for _, l := range sub {
			byFull := map[string][]dupCand{}
			for _, c := range l {
				if ctx.Err() != nil {
					break
				}
				h, err := HashFile(ctx, c.path, func(n int64) { res.ReadBytes += n })
				res.Compared++
				if err != nil {
					if ctx.Err() == nil {
						res.Denied++
					}
					continue
				}
				byFull[h] = append(byFull[h], c)
				report(DupFindProgress{Phase: "full", Files: res.Files, Done: done, Total: total, Bytes: res.ReadBytes, File: c.path})
			}
			for h, same := range byFull {
				if len(same) > 1 {
					final = append(final, same)
					hashes = append(hashes, h)
				}
			}
		}
	}
	res.Cancelled = ctx.Err() != nil

	// 5) Monta os grupos e escolhe qual fica.
	order := make([]int, len(final))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		fa, fb := final[order[a]], final[order[b]]
		wa, wb := fa[0].size*int64(len(fa)-1), fb[0].size*int64(len(fb)-1)
		if wa != wb {
			return wa > wb
		}
		return fa[0].path < fb[0].path
	})
	if len(order) > dupMaxGroups {
		order, res.Truncated = order[:dupMaxGroups], true
	}
	n := 0
	for gi, oi := range order {
		list := final[oi]
		grp := DupGroup{ID: "g" + strconv.Itoa(gi+1), Size: list[0].size, Hash: hashes[oi], Ext: strings.ToLower(filepath.Ext(list[0].path))}
		for _, c := range list {
			n++
			f := DupFile{ID: strconv.Itoa(n), Path: c.path, Mod: c.mod, Selectable: true, fid: ids[c.path]}
			if rel, err := filepath.Rel(root, c.path); err == nil {
				f.Rel = rel
			}
			if reason := dupProtected(g, c.path, appData); reason != "" {
				f.Selectable, f.Reason = false, reason
			}
			grp.Files = append(grp.Files, f)
		}
		pickKeep(grp.Files)
		res.Groups = append(res.Groups, grp)
	}
	res.DurationMs = time.Since(start).Milliseconds()
	res.Bin = RecycleBinStatus(root)
	return ds, nil
}

// pickKeep marca qual arquivo do grupo fica: um protegido, se houver; senão o
// que não tem nome de cópia ("(1)", "- Cópia"), depois o mais antigo e, por
// fim, o de caminho mais curto.
func pickKeep(files []DupFile) {
	best := -1
	score := func(f DupFile) (int, int, int64, int) {
		prot, copyName := 1, 1
		if !f.Selectable {
			prot = 0
		}
		name := filepath.Base(f.Path)
		if NormalizeDupName(name) == strings.ToLower(name) {
			copyName = 0
		}
		return prot, copyName, f.Mod, len(f.Path)
	}
	for i := range files {
		files[i].Keep = false
		if best < 0 {
			best = i
			continue
		}
		p1, c1, m1, l1 := score(files[i])
		p2, c2, m2, l2 := score(files[best])
		if p1 != p2 {
			if p1 < p2 {
				best = i
			}
			continue
		}
		if c1 != c2 {
			if c1 < c2 {
				best = i
			}
			continue
		}
		if m1 != m2 {
			if m1 < m2 {
				best = i
			}
			continue
		}
		if l1 < l2 || (l1 == l2 && files[i].Path < files[best].Path) {
			best = i
		}
	}
	if best >= 0 {
		files[best].Keep = true
	}
}

// dupProtected devolve por que o arquivo não pode ir para a Lixeira, ou "".
func dupProtected(g *Guard, path string, appData []string) string {
	if g != nil {
		if err := g.checkForbidden(path); err != nil {
			return "Fica numa pasta protegida do sistema."
		}
	}
	if dupProgramExt[strings.ToLower(filepath.Ext(path))] {
		return "Parte de programa: cópias iguais em vários lugares são normais."
	}
	if containsPath(appData, path) {
		return "Fica na pasta de dados dos programas (AppData)."
	}
	return ""
}

func appDataDirs() []string {
	var out []string
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_RoamingAppData, windows.FOLDERID_LocalAppData, windows.FOLDERID_LocalAppDataLow} {
		if p, err := windows.KnownFolderPath(id, 0); err == nil && p != "" {
			out = append(out, filepath.Clean(p))
		}
	}
	return out
}

func containsPath(parents []string, p string) bool {
	for _, a := range parents {
		if IsWithin(a, p, true) {
			return true
		}
	}
	return false
}

// edgeHash lê o começo e o fim do arquivo.
func edgeHash(path string, size int64) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	buf := make([]byte, dupEdge)
	h := sha256.New()
	var read int64
	n, err := io.ReadFull(f, buf)
	read += int64(n)
	if err != nil {
		return "", read, err
	}
	h.Write(buf[:n])
	if _, err := f.Seek(size-dupEdge, io.SeekStart); err != nil {
		return "", read, err
	}
	n, err = io.ReadFull(f, buf)
	read += int64(n)
	if err != nil {
		return "", read, err
	}
	h.Write(buf[:n])
	return hex.EncodeToString(h.Sum(nil)), read, nil
}

// Result devolve uma cópia do resultado atual.
func (ds *DupScan) Result() DupScanResult {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	return ds.copyLocked()
}

func (ds *DupScan) copyLocked() DupScanResult {
	r := ds.result
	r.Groups = make([]DupGroup, len(ds.result.Groups))
	for i, g := range ds.result.Groups {
		g.Files = append([]DupFile(nil), g.Files...)
		r.Groups[i] = g
	}
	return r
}

// sameFile confere que o arquivo ainda é o mesmo da busca (mesmo lugar, mesma
// identidade, mesmo tamanho e data) e devolve o motivo se não for.
func (ds *DupScan) sameFile(f *DupFile, size int64) string {
	fi, err := os.Lstat(f.Path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "O arquivo não existe mais."
		}
		return "Não foi possível verificar o arquivo: " + err.Error()
	}
	if isLinkLike(fi) || !fi.Mode().IsRegular() {
		return "O arquivo foi trocado por um link depois da busca."
	}
	if fid, err := fileIdentity(f.Path); err != nil || (!f.fid.IsZero() && fid != f.fid) {
		return "O arquivo foi substituído por outro depois da busca."
	}
	if fi.Size() != size || fi.ModTime().UnixMilli() != f.Mod {
		return "O arquivo mudou depois da busca; ele foi mantido."
	}
	if isCloudOnly(fi) {
		return "O arquivo passou a ficar só na nuvem; ele foi mantido."
	}
	return ""
}

// Clean manda os arquivos escolhidos para a Lixeira. Antes, confere cada um
// de novo e confere que, no grupo, um arquivo com o mesmo conteúdo continua
// existindo e não será enviado.
func (ds *DupScan) Clean(ctx context.Context, ids []string, j *Journal) (DupCleanResult, error) {
	var res DupCleanResult
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	ds.mu.Lock()
	type pick struct{ g, f int }
	var picks []pick
	for gi := range ds.result.Groups {
		for fi, f := range ds.result.Groups[gi].Files {
			if want[f.ID] && !f.Sent {
				picks = append(picks, pick{gi, fi})
			}
		}
	}
	ds.mu.Unlock()
	if len(picks) == 0 {
		return res, errors.New("nenhum arquivo selecionado")
	}
	if ok, reason := RecycleCheck(ds.root, 0); !ok {
		return res, errors.New(reason)
	}
	w, err := j.Begin(OpHeader{Type: "cleanup", Folder: ds.root, Description: fmt.Sprintf("Arquivos repetidos: %d arquivo(s)", len(picks))})
	if err != nil {
		return res, fmt.Errorf("não foi possível criar o registro da operação: %v", err)
	}
	defer w.Close()
	res.OpID = w.ID

	// Por grupo: acha a cópia que fica (conferida pelo conteúdo) e confere
	// cada arquivo pedido. Grupos são independentes: num SSD, vários são
	// lidos ao mesmo tempo; num HD, um por vez (o disco não fica pulando).
	byGroup := map[int][]int{}
	var gorder []int
	for _, p := range picks {
		if _, ok := byGroup[p.g]; !ok {
			gorder = append(gorder, p.g)
		}
		byGroup[p.g] = append(byGroup[p.g], p.f)
	}
	results := make([][]dupChecked, len(gorder))
	workers := 1
	if letter := strings.TrimSuffix(filepath.VolumeName(ds.root), ":"); len(letter) == 1 {
		if media, _ := mediaType(letter); media == "SSD" {
			workers = 4
		}
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range jobs {
				results[k] = ds.checkGroup(ctx, gorder[k], byGroup[gorder[k]])
			}
		}()
	}
	for k := range gorder {
		jobs <- k
	}
	close(jobs)
	wg.Wait()

	var ready []dupChecked
	var paths []string
	for _, list := range results {
		for _, c := range list {
			if c.preserved != "" {
				res.Preserved = append(res.Preserved, TrashOutcome{Path: c.path, Size: c.size, Reason: c.preserved})
				continue
			}
			ready = append(ready, c)
			paths = append(paths, c.path)
		}
	}
	for i, err := range recycleBatch(paths) {
		c := ready[i]
		if err != nil {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: c.path, Size: c.size, Reason: err.Error()})
			continue
		}
		_ = w.Append(OpEntry{Kind: "trash", From: c.path, Kept: c.keeper, Size: c.size, Note: "Arquivo repetido"})
		res.Sent = append(res.Sent, TrashOutcome{Path: c.path, Size: c.size})
		res.Freed += c.size
		ds.mu.Lock()
		f := &ds.result.Groups[c.gi].Files[c.fi]
		f.Sent, f.Selectable, f.Reason = true, false, "Enviado à Lixeira."
		ds.mu.Unlock()
	}
	res.Bin = RecycleBinStatus(ds.root)
	ds.mu.Lock()
	ds.result.Bin = res.Bin
	r := ds.copyLocked()
	ds.mu.Unlock()
	res.Groups = r.Groups
	return res, nil
}

// dupChecked é um arquivo pedido para a Lixeira, já conferido.
type dupChecked struct {
	gi, fi    int
	path      string
	size      int64
	keeper    string
	preserved string // motivo para ficar; "" = pode ir
}

// checkGroup acha, no grupo gi, a cópia que fica (conferida pelo conteúdo) e
// confere cada arquivo pedido (fis). Nada é enviado aqui.
func (ds *DupScan) checkGroup(ctx context.Context, gi int, fis []int) []dupChecked {
	ds.mu.Lock()
	grp := ds.result.Groups[gi]
	files := append([]DupFile(nil), grp.Files...)
	ds.mu.Unlock()
	chosen := map[int]bool{}
	for _, fi := range fis {
		chosen[fi] = true
	}
	keeper := ""
	// a marcada para ficar primeiro, depois as outras não escolhidas
	var cands []int
	for i, f := range files {
		if !chosen[i] && !f.Sent && f.Keep {
			cands = append(cands, i)
		}
	}
	for i, f := range files {
		if !chosen[i] && !f.Sent && !f.Keep {
			cands = append(cands, i)
		}
	}
	for _, i := range cands {
		f := files[i]
		if ds.sameFile(&f, grp.Size) != "" {
			continue
		}
		if h, err := HashFile(ctx, f.Path, nil); err == nil && h == grp.Hash {
			keeper = f.Path
			break
		}
	}
	var out []dupChecked
	for _, fi := range fis {
		f := files[fi]
		c := dupChecked{gi: gi, fi: fi, path: f.Path, size: grp.Size, keeper: keeper}
		switch {
		case keeper == "":
			c.preserved = "Nenhuma outra cópia deste conteúdo foi encontrada intacta; o arquivo foi mantido para não perder o único."
		case !f.Selectable:
			c.preserved = f.Reason
		}
		if c.preserved == "" && ds.guard != nil {
			if err := ds.guard.checkForbidden(f.Path); err != nil {
				c.preserved = err.Error()
			}
		}
		if c.preserved == "" && !IsWithin(ds.root, f.Path, false) {
			c.preserved = "O arquivo fica fora da pasta escolhida."
		}
		if c.preserved == "" {
			c.preserved = ds.sameFile(&f, grp.Size)
		}
		if c.preserved == "" {
			if h, err := HashFile(ctx, f.Path, nil); err != nil || h != grp.Hash {
				c.preserved = "O conteúdo do arquivo mudou depois da busca; ele foi mantido."
			}
		}
		out = append(out, c)
	}
	return out
}
