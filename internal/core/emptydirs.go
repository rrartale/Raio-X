package core

// Pastas vazias: procura, só lendo, pastas sem nenhum arquivo dentro de uma
// pasta de trabalho e manda as que o usuário escolher para a Lixeira. Uma
// árvore inteira de pastas vazias vira um item só (a pasta de cima). Links e
// junctions não são seguidos; pastas de controle (.git, .svn…), pastas
// conhecidas do Windows (Documentos, Imagens…) e pastas ocultas do sistema
// contam como conteúdo, para nunca serem oferecidas.

import (
	"context"
	"errors"
	"fmt"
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

// emptyRecentDays: pastas alteradas há menos que isso podem estar sendo
// usadas por um programa agora; ficam fora do "Selecionar as antigas".
const emptyRecentDays = 7

// emptyMaxItems limita a lista (pastas demais ficam para uma próxima busca).
const emptyMaxItems = 20000

// EmptyDir é uma pasta vazia (ou uma árvore de pastas vazias).
type EmptyDir struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	Rel        string `json:"rel"`
	Nested     int    `json:"nested"` // subpastas vazias dentro dela
	Mod        int64  `json:"mod"`    // ms: a alteração mais recente da árvore
	Recent     bool   `json:"recent"`
	Selectable bool   `json:"selectable"`
	Reason     string `json:"reason"`
	Sent       bool   `json:"sent"`
	NowEmpty   bool   `json:"nowEmpty"` // ficou vazia depois de um envio
	fid        FileID
}

// EmptyScanResult é o resultado da busca.
type EmptyScanResult struct {
	ID         string         `json:"id"`
	Root       string         `json:"root"`
	Items      []EmptyDir     `json:"items"`
	Dirs       int            `json:"dirs"`    // pastas lidas
	Skipped    int            `json:"skipped"` // links, pastas de controle e do sistema
	Denied     int            `json:"denied"`  // sem permissão de leitura
	Truncated  bool           `json:"truncated"`
	Cancelled  bool           `json:"cancelled"`
	DurationMs int64          `json:"durationMs"`
	Bin        RecycleBinInfo `json:"bin"`
}

// EmptyCleanResult resume o envio à Lixeira.
type EmptyCleanResult struct {
	OpID      string         `json:"opId"`
	Sent      []TrashOutcome `json:"sent"`
	Preserved []TrashOutcome `json:"preserved"`
	Folders   int            `json:"folders"` // pastas enviadas, contando as de dentro
	Bin       RecycleBinInfo `json:"bin"`
	// NowEmpty são as pastas de cima que ficaram vazias com o envio; já
	// entram na lista (Items) para poderem ser enviadas também.
	NowEmpty []EmptyDir `json:"nowEmpty"`
	Items    []EmptyDir `json:"items"` // a lista inteira, já atualizada
}

// EmptyScan guarda a última busca, para o envio conferir cada pasta.
type EmptyScan struct {
	ID     string
	root   string
	guard  *Guard
	mu     sync.Mutex
	result EmptyScanResult
	byID   map[string]*EmptyDir
}

// emptyControlDirs nunca são oferecidas nem abertas: apagar uma pasta vazia
// de dentro delas pode estragar o repositório ou o sistema.
var emptyControlDirs = map[string]bool{
	".git": true, ".svn": true, ".hg": true, ".bzr": true,
	"$recycle.bin": true, "system volume information": true, "$windows.~bt": true, "$windows.~ws": true,
}

// knownFolders são as pastas do Windows que devem existir mesmo vazias.
func knownFolders() map[string]bool {
	ids := []*windows.KNOWNFOLDERID{
		windows.FOLDERID_Desktop, windows.FOLDERID_Documents, windows.FOLDERID_Downloads,
		windows.FOLDERID_Music, windows.FOLDERID_Pictures, windows.FOLDERID_Videos,
		windows.FOLDERID_Favorites, windows.FOLDERID_Links, windows.FOLDERID_SavedGames,
		windows.FOLDERID_Contacts, windows.FOLDERID_SavedSearches, windows.FOLDERID_Profile,
		windows.FOLDERID_RoamingAppData, windows.FOLDERID_LocalAppData, windows.FOLDERID_LocalAppDataLow,
		windows.FOLDERID_StartMenu, windows.FOLDERID_Startup, windows.FOLDERID_Templates,
		windows.FOLDERID_PublicDesktop, windows.FOLDERID_PublicDocuments, windows.FOLDERID_PublicDownloads,
		windows.FOLDERID_SkyDrive, windows.FOLDERID_CameraRoll, windows.FOLDERID_Screenshots,
	}
	m := map[string]bool{}
	for _, id := range ids {
		if p, err := windows.KnownFolderPath(id, 0); err == nil && p != "" {
			m[strings.ToLower(filepath.Clean(p))] = true
		}
	}
	return m
}

type emptyWalker struct {
	ctx     context.Context
	known   map[string]bool
	cutoff  int64
	res     *EmptyScanResult
	items   []EmptyDir
	onCount func(int)
}

// isContentDir diz se a pasta conta como conteúdo (não é aberta nem oferecida).
func (w *emptyWalker) isContentDir(path string, fi fs.FileInfo) bool {
	if isLinkLike(fi) || emptyControlDirs[strings.ToLower(fi.Name())] || w.known[strings.ToLower(path)] {
		return true
	}
	if a, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		const hiddenSystem = windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM
		if a.FileAttributes&hiddenSystem == hiddenSystem {
			return true
		}
	}
	return false
}

// visit devolve se a pasta está vazia (sem arquivo nenhum, em nenhum nível),
// quantas subpastas vazias ela tem e a alteração mais recente da árvore.
// As pastas vazias de uma pasta que não está vazia viram itens.
func (w *emptyWalker) visit(dir string, mod int64, depth int) (empty bool, nested int, newest int64) {
	newest = mod
	if w.ctx.Err() != nil || depth > 256 {
		return false, 0, newest
	}
	w.res.Dirs++
	if w.onCount != nil && w.res.Dirs%500 == 0 {
		w.onCount(w.res.Dirs)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		w.res.Denied++
		return false, 0, newest
	}
	type child struct {
		path   string
		nested int
		newest int64
	}
	var empties []child
	empty = true
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if !e.IsDir() && e.Type()&fs.ModeSymlink == 0 && e.Type()&fs.ModeIrregular == 0 {
			empty = false // arquivo comum
			continue
		}
		fi, err := os.Lstat(p)
		if err != nil {
			empty = false
			w.res.Denied++
			continue
		}
		if !fi.IsDir() && !isLinkLike(fi) {
			empty = false
			continue
		}
		if w.isContentDir(p, fi) {
			empty = false
			w.res.Skipped++
			continue
		}
		ce, cn, cnew := w.visit(p, fi.ModTime().UnixMilli(), depth+1)
		if cnew > newest {
			newest = cnew
		}
		if ce {
			empties = append(empties, child{p, cn, cnew})
			nested += cn + 1
		} else {
			empty = false
		}
	}
	if empty {
		return true, nested, newest // o pai decide se vira item
	}
	for _, c := range empties {
		w.add(c.path, c.nested, c.newest)
	}
	return false, 0, newest
}

func (w *emptyWalker) add(path string, nested int, newest int64) {
	if len(w.items) >= emptyMaxItems {
		w.res.Truncated = true
		return
	}
	it := EmptyDir{ID: strconv.Itoa(len(w.items) + 1), Path: path, Nested: nested, Mod: newest, Recent: newest >= w.cutoff, Selectable: true}
	if fid, err := fileIdentity(path); err == nil {
		it.fid = fid
	}
	w.items = append(w.items, it)
}

// FindEmptyDirs procura as pastas vazias dentro de root (que já deve ter
// passado por ValidateWorkFolder). Somente leitura.
func FindEmptyDirs(ctx context.Context, g *Guard, root string, onCount func(int)) (*EmptyScan, error) {
	start := time.Now()
	fi, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("\"%s\" não é uma pasta", root)
	}
	es := &EmptyScan{ID: newID(), root: root, guard: g, byID: map[string]*EmptyDir{}}
	es.result = EmptyScanResult{ID: es.ID, Root: root}
	w := &emptyWalker{ctx: ctx, known: knownFolders(), cutoff: time.Now().AddDate(0, 0, -emptyRecentDays).UnixMilli(), res: &es.result, onCount: onCount}
	rootEmpty, _, _ := w.visit(root, fi.ModTime().UnixMilli(), 0)
	if rootEmpty {
		// A pasta escolhida nunca sai: as de dentro dela viram itens.
		entries, _ := os.ReadDir(root)
		w.items = nil
		for _, e := range entries {
			p := filepath.Join(root, e.Name())
			cfi, err := os.Lstat(p)
			if err != nil || !cfi.IsDir() || w.isContentDir(p, cfi) {
				continue
			}
			sub := &emptyWalker{ctx: ctx, known: w.known, cutoff: w.cutoff, res: &EmptyScanResult{}}
			if ce, cn, cnew := sub.visit(p, cfi.ModTime().UnixMilli(), 1); ce {
				w.add(p, cn, cnew)
			}
		}
	}
	es.result.Cancelled = ctx.Err() != nil
	sort.SliceStable(w.items, func(a, b int) bool { return strings.ToLower(w.items[a].Path) < strings.ToLower(w.items[b].Path) })
	for i := range w.items {
		it := &w.items[i]
		if rel, err := filepath.Rel(root, it.Path); err == nil {
			it.Rel = rel
		}
		if err := g.checkForbidden(it.Path); err != nil {
			it.Selectable, it.Reason = false, err.Error()
		}
		es.byID[it.ID] = it
	}
	es.result.Items = w.items
	es.result.DurationMs = time.Since(start).Milliseconds()
	es.result.Bin = RecycleBinStatus(root)
	return es, nil
}

// Result devolve uma cópia do resultado atual.
func (es *EmptyScan) Result() EmptyScanResult {
	es.mu.Lock()
	defer es.mu.Unlock()
	r := es.result
	r.Items = append([]EmptyDir(nil), es.result.Items...)
	for i := range r.Items {
		if it := es.byID[r.Items[i].ID]; it != nil {
			r.Items[i] = *it
		}
	}
	return r
}

// stillEmpty confere de novo, pelas mesmas regras, que não há nenhum arquivo.
func stillEmpty(path string, known map[string]bool) bool {
	w := &emptyWalker{ctx: context.Background(), known: known, res: &EmptyScanResult{}}
	fi, err := os.Lstat(path)
	if err != nil || !fi.IsDir() || w.isContentDir(path, fi) {
		return false
	}
	empty, _, _ := w.visit(path, 0, 0)
	return empty
}

// revalidate devolve o motivo para não enviar a pasta, ou "".
func (es *EmptyScan) revalidate(it *EmptyDir, known map[string]bool) string {
	if es.guard != nil {
		if err := es.guard.checkForbidden(it.Path); err != nil {
			return err.Error()
		}
	}
	if !IsWithin(es.root, it.Path, false) {
		return "A pasta fica fora da pasta escolhida."
	}
	if err := EnsureInside(es.root, it.Path); err != nil {
		return err.Error()
	}
	fi, err := os.Lstat(it.Path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "A pasta não existe mais."
		}
		return "Não foi possível verificar a pasta: " + err.Error()
	}
	if isLinkLike(fi) || !fi.IsDir() {
		return "A pasta foi trocada por um link ou por um arquivo depois da busca."
	}
	if fid, err := fileIdentity(it.Path); err != nil || (!it.fid.IsZero() && fid != it.fid) {
		return "A pasta foi substituída por outra depois da busca."
	}
	if !stillEmpty(it.Path, known) {
		return "Apareceu um arquivo dentro dela depois da busca; ela foi mantida."
	}
	return ""
}

// Clean manda as pastas escolhidas para a Lixeira, conferindo cada uma antes.
func (es *EmptyScan) Clean(ids []string, j *Journal) (EmptyCleanResult, error) {
	var res EmptyCleanResult
	es.mu.Lock()
	var items []*EmptyDir
	for _, id := range ids {
		if it, ok := es.byID[id]; ok && !it.Sent {
			items = append(items, it)
		}
	}
	es.mu.Unlock()
	if len(items) == 0 {
		return res, errors.New("nenhuma pasta selecionada")
	}
	if ok, reason := RecycleCheck(es.root, 0); !ok {
		return res, errors.New(reason)
	}
	w, err := j.Begin(OpHeader{Type: "cleanup", Folder: es.root, Description: fmt.Sprintf("Pastas vazias: %d pasta(s)", len(items))})
	if err != nil {
		return res, fmt.Errorf("não foi possível criar o registro da operação: %v", err)
	}
	defer w.Close()
	res.OpID = w.ID
	known := knownFolders()
	var ready []*EmptyDir
	var paths []string
	for _, it := range items {
		if !it.Selectable {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Reason: it.Reason})
			continue
		}
		if reason := es.revalidate(it, known); reason != "" {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Reason: reason})
			continue
		}
		ready = append(ready, it)
		paths = append(paths, it.Path)
	}
	for i, err := range recycleBatch(paths) {
		it := ready[i]
		if err != nil {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Reason: err.Error()})
			continue
		}
		_ = w.Append(OpEntry{Kind: "trash", From: it.Path, Note: "Pasta vazia"})
		res.Sent = append(res.Sent, TrashOutcome{Path: it.Path})
		res.Folders += it.Nested + 1
		es.mu.Lock()
		it.Sent, it.Selectable, it.Reason = true, false, "Enviada à Lixeira."
		es.mu.Unlock()
	}
	var sentPaths []string
	for _, x := range res.Sent {
		sentPaths = append(sentPaths, x.Path)
	}
	res.NowEmpty = es.addNowEmpty(sentPaths, known)
	res.Bin = RecycleBinStatus(es.root)
	es.mu.Lock()
	es.result.Bin = res.Bin
	es.mu.Unlock()
	res.Items = es.Result().Items
	return res, nil
}

// nowEmptyTops sobe a partir de cada pasta enviada e devolve, para cada uma,
// a pasta mais alta que ficou vazia (nunca a pasta escolhida, pelas mesmas
// regras da busca). Uma pasta dentro de outra da lista fica de fora.
func (es *EmptyScan) nowEmptyTops(sent []string, known map[string]bool) []string {
	w := &emptyWalker{ctx: context.Background(), known: known, res: &EmptyScanResult{}}
	var tops []string
	for _, p := range sent {
		top := ""
		for d := filepath.Dir(p); IsWithin(es.root, d, false); d = filepath.Dir(d) {
			fi, err := os.Lstat(d)
			if err != nil || !fi.IsDir() || w.isContentDir(d, fi) {
				break
			}
			if es.guard != nil && es.guard.checkForbidden(d) != nil {
				break
			}
			if !stillEmpty(d, known) {
				break
			}
			top = d
		}
		if top != "" {
			tops = append(tops, top)
		}
	}
	sort.Slice(tops, func(a, b int) bool { return len(tops[a]) < len(tops[b]) })
	var out []string
	for _, t := range tops {
		dup := false
		for _, o := range out {
			if IsWithin(o, t, true) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, t)
		}
	}
	return out
}

// addNowEmpty põe na lista as pastas que ficaram vazias. Itens ainda não
// enviados que estão dentro delas saem da lista: vão junto com a de cima.
func (es *EmptyScan) addNowEmpty(sent []string, known map[string]bool) []EmptyDir {
	tops := es.nowEmptyTops(sent, known)
	if len(tops) == 0 {
		return nil
	}
	var added []EmptyDir
	es.mu.Lock()
	defer es.mu.Unlock()
	for _, t := range tops {
		w := &emptyWalker{ctx: context.Background(), known: known, res: &EmptyScanResult{}}
		empty, nested, newest := w.visit(t, 0, 0)
		if !empty {
			continue
		}
		kept := es.result.Items[:0]
		for _, it := range es.result.Items {
			if !it.Sent && IsWithin(t, it.Path, false) {
				delete(es.byID, it.ID)
				continue
			}
			kept = append(kept, it)
		}
		es.result.Items = kept
		it := EmptyDir{ID: "v" + strconv.Itoa(len(es.result.Items)+len(added)+1) + "-" + newID(), Path: t, Nested: nested, Mod: newest, Selectable: true, NowEmpty: true}
		if rel, err := filepath.Rel(es.root, t); err == nil {
			it.Rel = rel
		}
		if fid, err := fileIdentity(t); err == nil {
			it.fid = fid
		}
		es.result.Items = append(es.result.Items, it)
		es.byID[it.ID] = &es.result.Items[len(es.result.Items)-1]
		added = append(added, it)
	}
	// O append pode ter mudado o lugar dos itens na memória: refaz o índice.
	for i := range es.result.Items {
		es.byID[es.result.Items[i].ID] = &es.result.Items[i]
	}
	return added
}
