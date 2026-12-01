package core

// Sobras de repositório: analisa um repositório Git e as pastas ligadas a ele
// (worktrees, pastas ignoradas, clones temporários e sobras na %TEMP%) e
// recomenda, item a item, o que pode ir para a Lixeira. Tudo é lido sem
// alterar nada; o Git é chamado só com comandos de leitura.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// Recomendações (campo Rec).
const (
	RecDelete  = "delete"  // pode apagar
	RecRebuild = "rebuild" // pode apagar; recria ao compilar, instalar ou testar
	RecDecide  = "decide"  // depende de você
	RecKeep    = "keep"    // manter
)

// Seções (campo Section).
const (
	SecWorktree = "worktree" // worktrees registrados dentro da pasta
	SecIgnored  = "ignored"  // pastas e arquivos ignorados pelo Git
	SecInside   = "inside"   // itens pesados dentro de worktrees que ficam
	SecLocal    = "local"    // não versionados e não ignorados
	SecTemp     = "temp"     // %TEMP% com o nome do projeto
	SecExternal = "external" // worktrees registrados fora da pasta
)

// RepoItem é um item analisado.
type RepoItem struct {
	ID         string   `json:"id"`
	Path       string   `json:"path"`
	Rel        string   `json:"rel"`
	Section    string   `json:"section"`
	Kind       string   `json:"kind"`
	KindLabel  string   `json:"kindLabel"`
	IsDir      bool     `json:"isDir"`
	Size       int64    `json:"size"`
	Files      int64    `json:"files"`
	ReadOnly   int64    `json:"readOnly"`
	CloudOnly  int64    `json:"cloudOnly"`
	LastMod    int64    `json:"lastMod"`
	Rec        string   `json:"rec"`
	Reason     string   `json:"reason"`
	Badges     []string `json:"badges"`
	Links      []string `json:"links"`
	Branch     string   `json:"branch"`
	Selectable bool     `json:"selectable"`
	Sent       bool     `json:"sent"`
	Partial    bool     `json:"partial"`

	fid      FileID
	dirMod   int64
	worktree bool   // worktree registrado
	clone    string // pasta do clone aninhado (com .git), se houver
	base     string // pasta-limite para a revalidação (raiz, %TEMP% ou pasta-mãe)
	group    []string
}

// RepoTotals soma os tamanhos por recomendação.
type RepoTotals struct {
	Delete  int64 `json:"delete"`
	Rebuild int64 `json:"rebuild"`
	Decide  int64 `json:"decide"`
	Keep    int64 `json:"keep"`
}

// RecycleBinInfo descreve a Lixeira do volume.
type RecycleBinInfo struct {
	Volume    string `json:"volume"`
	Available bool   `json:"available"`
	Used      int64  `json:"used"`
	Items     int64  `json:"items"`
	Max       int64  `json:"max"` // 0 = desconhecido
	Note      string `json:"note"`
}

// RepoAuditResult é o resultado da análise.
type RepoAuditResult struct {
	ScanID     string         `json:"scanId"`
	Root       string         `json:"root"`
	Branch     string         `json:"branch"`
	GitFound   bool           `json:"gitFound"`
	GitNote    string         `json:"gitNote"`
	Refs       []string       `json:"refs"`
	Items      []RepoItem     `json:"items"`
	Totals     RepoTotals     `json:"totals"`
	Prunable   int            `json:"prunable"`
	Bin        RecycleBinInfo `json:"bin"`
	Warnings   []string       `json:"warnings"`
	Partial    bool           `json:"partial"`
	WorkOK     bool           `json:"workOk"`
	WorkReason string         `json:"workReason"`
	DurationMs int64          `json:"durationMs"`
}

// RepoProgress é o andamento da análise.
type RepoProgress struct {
	ScanID    string `json:"scanId"`
	Phase     string `json:"phase"`
	Current   string `json:"current"`
	Items     int64  `json:"items"`
	Measured  int64  `json:"measured"`
	Bytes     int64  `json:"bytes"`
	Running   bool   `json:"running"`
	Cancelled bool   `json:"cancelled"`
}

// RepoAudit é uma análise em andamento ou concluída.
type RepoAudit struct {
	ID      string
	Root    string
	guard   *Guard
	git     *gitCLI
	tempDir string
	cancel  context.CancelFunc
	done    chan struct{}
	started time.Time
	now     time.Time

	phase, current         atomic.Value
	items, measured, bytes atomic.Int64
	running, cancelled     atomic.Bool
	mu                     sync.Mutex
	result                 RepoAuditResult
	byID                   map[string]*RepoItem
	refs                   []string
	mainRoot               string
	worktreePaths          []string
}

// NewRepoAudit prepara a análise de root (validada para leitura).
func NewRepoAudit(root string, g *Guard) *RepoAudit {
	ra := &RepoAudit{ID: newID(), Root: root, guard: g, git: newGitCLI(), tempDir: filepath.Clean(os.TempDir()), done: make(chan struct{}), byID: map[string]*RepoItem{}}
	if lp, err := filepath.EvalSymlinks(ra.tempDir); err == nil {
		ra.tempDir = filepath.Clean(lp)
	}
	ra.phase.Store("Lendo o repositório")
	ra.current.Store(root)
	return ra
}

// Start inicia a análise em segundo plano.
func (ra *RepoAudit) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	ra.cancel = cancel
	ra.started = time.Now()
	ra.now = time.Now()
	ra.running.Store(true)
	go func() {
		defer close(ra.done)
		defer cancel()
		ra.run(ctx)
		ra.running.Store(false)
	}()
}

// Cancel interrompe a análise.
func (ra *RepoAudit) Cancel() {
	if ra.cancel != nil {
		ra.cancel()
	}
}

// Wait aguarda o término.
func (ra *RepoAudit) Wait() { <-ra.done }

// Progress devolve o andamento.
func (ra *RepoAudit) Progress() RepoProgress {
	ph, _ := ra.phase.Load().(string)
	cur, _ := ra.current.Load().(string)
	return RepoProgress{ScanID: ra.ID, Phase: ph, Current: cur, Items: ra.items.Load(), Measured: ra.measured.Load(), Bytes: ra.bytes.Load(),
		Running: ra.running.Load(), Cancelled: ra.cancelled.Load()}
}

// Result devolve o resultado (após o término).
func (ra *RepoAudit) Result() RepoAuditResult {
	ra.mu.Lock()
	defer ra.mu.Unlock()
	r := ra.result
	r.Items = make([]RepoItem, 0, len(ra.result.Items))
	for _, it := range ra.result.Items {
		if p, ok := ra.byID[it.ID]; ok {
			r.Items = append(r.Items, *p)
		}
	}
	return r
}

// ---------- análise ----------

func (ra *RepoAudit) run(ctx context.Context) {
	res := RepoAuditResult{ScanID: ra.ID, Root: ra.Root, GitFound: ra.git != nil}
	finish := func() {
		res.DurationMs = time.Since(ra.started).Milliseconds()
		res.Bin = RecycleBinStatus(ra.Root)
		if _, err := ra.guard.ValidateWorkFolder(ra.Root); err != nil {
			res.WorkReason = err.Error()
		} else {
			res.WorkOK = true
		}
		ra.mu.Lock()
		ra.result = res
		ra.mu.Unlock()
	}
	if !exists(filepath.Join(ra.Root, ".git")) {
		res.Warnings = append(res.Warnings, "A pasta escolhida não é a raiz de um repositório Git (não há .git nela). Escolha a pasta principal do projeto.")
		finish()
		return
	}
	if ra.git == nil {
		res.GitNote = "O Git não foi encontrado neste computador. A análise mede e lista as pastas, mas não consegue confirmar se worktrees e clones já foram integrados; por isso eles ficam como \"Manter\"."
	} else {
		res.Branch = ra.git.line(ctx, ra.Root, "rev-parse", "--abbrev-ref", "HEAD")
		ra.refs = ra.integrationRefs(ctx)
		res.Refs = ra.refs
		if len(ra.refs) == 0 {
			res.Warnings = append(res.Warnings, "Não encontrei a branch principal (main, master ou origin/HEAD). A integração é conferida só contra as branches remotas.")
		}
	}

	var items []*RepoItem
	add := func(it *RepoItem) {
		it.ID = newID()
		items = append(items, it)
		ra.items.Add(1)
	}

	// 1) Worktrees registrados.
	var wts []gitWorktree
	if ra.git != nil {
		ra.phase.Store("Lendo worktrees")
		out, err := ra.git.run(ctx, ra.Root, "worktree", "list", "--porcelain")
		if err != nil {
			res.Warnings = append(res.Warnings, "Não foi possível listar os worktrees: "+err.Error())
		}
		wts = parseWorktrees(out)
		if len(wts) > 0 {
			ra.mainRoot = wts[0].Path
		}
		for i, w := range wts {
			if i == 0 || w.Bare {
				continue
			}
			if w.Prunable || !exists(w.Path) {
				res.Prunable++
				continue
			}
			ra.worktreePaths = append(ra.worktreePaths, w.Path)
		}
	}
	if ra.mainRoot == "" {
		ra.mainRoot = ra.Root
	}

	// 2) Ignorados e não rastreados (o Git não desce em pastas ignoradas).
	var entries []statusEntry
	if ra.git != nil {
		ra.phase.Store("Lendo pastas ignoradas")
		out, err := ra.git.run(ctx, ra.Root, "status", "--porcelain=v1", "-z", "--ignored=matching", "--untracked-files=normal")
		if err != nil {
			res.Warnings = append(res.Warnings, "Não foi possível ler o status do Git: "+err.Error())
		}
		entries = parseStatusZ(out)
	} else {
		entries = ignoredWithoutGit(ra.Root)
	}
	for _, e := range entries {
		if e.Code != "!!" && e.Code != "??" {
			continue
		}
		p := filepath.Join(ra.Root, filepath.FromSlash(strings.TrimSuffix(e.Path, "/")))
		sec := SecIgnored
		if e.Code == "??" {
			sec = SecLocal
		}
		for _, it := range ra.expand(p, sec, 0) {
			it.base = ra.Root
			add(it)
		}
	}

	// 3) Worktrees (dentro e fora da pasta).
	for i, w := range wts {
		if i == 0 || w.Bare || w.Prunable || !exists(w.Path) || ctx.Err() != nil {
			continue
		}
		sec := SecExternal
		base := filepath.Dir(w.Path)
		if IsWithin(ra.Root, w.Path, false) {
			sec, base = SecWorktree, ra.Root
		}
		br := w.Branch
		if br == "" {
			br = "HEAD desanexado"
		}
		add(&RepoItem{Path: w.Path, Section: sec, Kind: "worktree", KindLabel: "Worktree do Git", IsDir: true, Branch: br, worktree: true, base: base})
	}

	// 4) %TEMP% com o nome do projeto.
	ra.phase.Store("Procurando sobras na pasta Temp")
	for _, it := range ra.tempItems() {
		add(it)
	}

	// 5) Medição em paralelo.
	ra.phase.Store("Medindo tamanhos")
	ra.measureAll(ctx, items)

	// 6) Classificação.
	ra.phase.Store("Conferindo commits e classificando")
	cited := ra.citedPaths(ctx, items)
	var inside []*RepoItem
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		ra.current.Store(it.Path)
		ra.classify(ctx, it, cited)
		// Worktree que fica: mostra o que pesa dentro dele (ignorado pelo Git).
		if it.worktree && it.Rec == RecKeep && it.Section == SecWorktree && ra.git != nil {
			inside = append(inside, ra.insideWorktree(ctx, it)...)
		}
	}
	if len(inside) > 0 {
		ra.measureAll(ctx, inside)
		for _, it := range inside {
			ra.classify(ctx, it, cited)
			if it.Size >= 10<<20 || it.Rec != RecKeep {
				add(it)
			}
		}
	}
	cancelled := ctx.Err() != nil
	ra.cancelled.Store(cancelled)
	res.Partial = cancelled

	for _, it := range items {
		if fid, err := fileIdentity(it.Path); err == nil {
			it.fid = fid
		}
		if fi, err := os.Lstat(it.Path); err == nil {
			it.dirMod = fi.ModTime().UnixNano()
		}
		if cancelled || it.Partial {
			if it.Rec != RecKeep {
				it.Rec = RecDecide
			}
			it.Reason = strings.TrimSpace(it.Reason + " Medição incompleta: refaça a análise para liberar este item.")
			it.Selectable = false
		} else {
			it.Selectable = it.Rec != RecKeep && it.Kind != "link"
		}
		switch it.Rec {
		case RecDelete:
			res.Totals.Delete += it.Size
		case RecRebuild:
			res.Totals.Rebuild += it.Size
		case RecDecide:
			res.Totals.Decide += it.Size
		default:
			res.Totals.Keep += it.Size
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Size > items[j].Size })
	ra.mu.Lock()
	for _, it := range items {
		ra.byID[it.ID] = it
		res.Items = append(res.Items, *it)
	}
	ra.mu.Unlock()
	if res.Prunable > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d worktree(s) registrado(s) não existem mais no disco. O registro é limpo (git worktree prune) depois de uma limpeza.", res.Prunable))
	}
	finish()
}

// integrationRefs escolhe as branches que contam como "integrado":
// origin/HEAD (ou origin/main/master) e main/master locais.
func (ra *RepoAudit) integrationRefs(ctx context.Context) []string {
	var refs []string
	seen := map[string]bool{}
	addRef := func(r string) {
		if r == "" || seen[r] {
			return
		}
		if ra.git.ok(ctx, ra.Root, "rev-parse", "--verify", "--quiet", r+"^{commit}") {
			seen[r] = true
			refs = append(refs, r)
		}
	}
	if h := ra.git.line(ctx, ra.Root, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); h != "" {
		addRef(h)
	}
	for _, r := range []string{"origin/main", "origin/master", "main", "master"} {
		addRef(r)
	}
	return refs
}

// containerNames são pastas ignoradas que costumam juntar muitas coisas
// diferentes; elas são abertas um nível para recomendar item a item.
var containerNames = map[string]bool{"tmp": true, ".tmp": true, "temp": true, ".temp": true, "build": true, "bin": true, "out": true,
	"output": true, "outputs": true, "releases": true, "release": true, "artifacts": true, "logs": true, ".claude": true, ".codex": true,
	"worktrees": true, "test-results": true, "visual-tests": true, ".cache": true}

// expand transforma uma entrada do status em itens, abrindo as pastas que
// contêm worktrees e as pastas "contêiner".
func (ra *RepoAudit) expand(p, sec string, depth int) []*RepoItem {
	fi, err := os.Lstat(p)
	if err != nil {
		return nil
	}
	if ra.isWorktreePath(p) {
		return nil // tratado na seção de worktrees
	}
	it := &RepoItem{Path: p, Section: sec, IsDir: fi.IsDir()}
	if isLinkLike(fi) {
		it.IsDir = false
		it.Kind = "link"
		return []*RepoItem{it}
	}
	if !fi.IsDir() || depth > 4 {
		return []*RepoItem{it}
	}
	name := strings.ToLower(fi.Name())
	open := ra.hasWorktreeBelow(p) || (depth == 0 && containerNames[name] && sec == SecIgnored)
	if k, ok := artifactKind(fi.Name()); ok && (k.Group == "build" || k.Group == "cache") && !containerNames[name] && !ra.hasWorktreeBelow(p) {
		open = false
	}
	if !open || exists(filepath.Join(p, ".git")) {
		return []*RepoItem{it}
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		return []*RepoItem{it}
	}
	var out []*RepoItem
	var loose []string
	for _, e := range ents {
		cp := filepath.Join(p, e.Name())
		if e.IsDir() || e.Type()&fs.ModeSymlink != 0 || e.Type()&fs.ModeIrregular != 0 {
			out = append(out, ra.expand(cp, sec, depth+1)...)
			continue
		}
		loose = append(loose, cp)
	}
	switch {
	case len(loose) > 0 && len(loose) <= 20:
		for _, f := range loose {
			out = append(out, &RepoItem{Path: f, Section: sec})
		}
	case len(loose) > 20:
		out = append(out, &RepoItem{Path: p, Section: sec, Kind: "files", KindLabel: fmt.Sprintf("%d arquivos soltos", len(loose)), group: loose})
	}
	return out
}

func (ra *RepoAudit) isWorktreePath(p string) bool {
	for _, w := range ra.worktreePaths {
		if samePath(w, p) {
			return true
		}
	}
	return false
}

func (ra *RepoAudit) hasWorktreeBelow(p string) bool {
	for _, w := range ra.worktreePaths {
		if IsWithin(p, w, false) {
			return true
		}
	}
	return false
}

// ignoredWithoutGit é a alternativa sem git.exe: lista o primeiro nível da
// pasta, menos o que o índice do Git diz que é versionado.
func ignoredWithoutGit(root string) []statusEntry {
	idx, _ := LoadGitIndex(root)
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []statusEntry
	for _, e := range ents {
		if e.Name() == ".git" {
			continue
		}
		p := filepath.Join(root, e.Name())
		if idx != nil {
			if n, _ := idx.TrackedUnder(p); n > 0 {
				continue
			}
		}
		rel := e.Name()
		if e.IsDir() {
			rel += "/"
		}
		out = append(out, statusEntry{Code: "!!", Path: rel})
	}
	return out
}

// tempItems procura na %TEMP% pastas e arquivos com o nome do projeto.
func (ra *RepoAudit) tempItems() []*RepoItem {
	name := strings.ToLower(filepath.Base(ra.mainRoot))
	if len(name) < 3 || ra.tempDir == "" || IsWithin(ra.tempDir, ra.Root, true) {
		return nil
	}
	ents, err := os.ReadDir(ra.tempDir)
	if err != nil {
		return nil
	}
	norm := func(s string) string {
		return strings.NewReplacer("-", "", "_", "", " ", "", ".", "").Replace(strings.ToLower(s))
	}
	key := norm(name)
	if len(key) < 3 {
		return nil
	}
	var out []*RepoItem
	for _, e := range ents {
		if !strings.Contains(norm(e.Name()), key) {
			continue
		}
		p := filepath.Join(ra.tempDir, e.Name())
		fi, err := os.Lstat(p)
		if err != nil {
			continue
		}
		it := &RepoItem{Path: p, Section: SecTemp, IsDir: fi.IsDir(), base: ra.tempDir}
		if isLinkLike(fi) {
			it.Kind, it.IsDir = "link", false
		}
		out = append(out, it)
	}
	return out
}

// insideWorktree lista o que é ignorado dentro de um worktree que fica.
func (ra *RepoAudit) insideWorktree(ctx context.Context, wt *RepoItem) []*RepoItem {
	out, err := ra.git.run(ctx, wt.Path, "status", "--porcelain=v1", "-z", "--ignored=matching", "--untracked-files=no")
	if err != nil {
		return nil
	}
	var list []*RepoItem
	for _, e := range parseStatusZ(out) {
		if e.Code != "!!" {
			continue
		}
		p := filepath.Join(wt.Path, filepath.FromSlash(strings.TrimSuffix(e.Path, "/")))
		for _, it := range ra.expand(p, SecInside, 0) {
			it.base = wt.Path
			it.Branch = filepath.Base(wt.Path)
			list = append(list, it)
		}
	}
	return list
}

// ---------- medição ----------

type treeStats struct {
	bytes, files, ro, cloud int64
	newest                  int64
	links                   []string
	incomplete              bool
}

const (
	attrRecallOnOpen       = 0x40000
	attrRecallOnDataAccess = 0x400000
)

func (ra *RepoAudit) measureAll(ctx context.Context, items []*RepoItem) {
	jobs := make(chan *RepoItem)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				ra.measure(ctx, it)
				ra.measured.Add(1)
			}
		}()
	}
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		jobs <- it
	}
	close(jobs)
	wg.Wait()
}

func (ra *RepoAudit) measure(ctx context.Context, it *RepoItem) {
	var st treeStats
	switch {
	case it.Kind == "link":
		if fi, err := os.Lstat(it.Path); err == nil {
			st.newest = fi.ModTime().UnixMilli()
		}
		if t, err := os.Readlink(it.Path); err == nil {
			st.links = []string{t}
		}
	case len(it.group) > 0:
		for _, f := range it.group {
			addFile(&st, f)
		}
	case !it.IsDir:
		addFile(&st, it.Path)
	default:
		st = ra.walk(ctx, it.Path)
	}
	ra.bytes.Add(st.bytes)
	it.Size, it.Files, it.ReadOnly, it.CloudOnly, it.LastMod, it.Links, it.Partial = st.bytes, st.files, st.ro, st.cloud, st.newest, st.links, st.incomplete
}

func addFile(st *treeStats, p string) {
	fi, err := os.Lstat(p)
	if err != nil {
		st.incomplete = true
		return
	}
	accountFile(st, fi)
}

func accountFile(st *treeStats, fi fs.FileInfo) {
	st.files++
	if a, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && a != nil {
		attrs := a.FileAttributes
		if attrs&(attrRecallOnOpen|attrRecallOnDataAccess|windows.FILE_ATTRIBUTE_OFFLINE) != 0 {
			st.cloud += fi.Size()
		} else {
			st.bytes += fi.Size()
		}
		if attrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
			st.ro++
		}
	} else {
		st.bytes += fi.Size()
	}
	if m := fi.ModTime().UnixMilli(); m > st.newest {
		st.newest = m
	}
}

// walk soma uma árvore sem seguir links, junctions ou pontos de montagem e
// sem baixar arquivos que estão só na nuvem.
func (ra *RepoAudit) walk(ctx context.Context, root string) treeStats {
	var st treeStats
	stack := []string{root}
	for len(stack) > 0 {
		if ctx.Err() != nil {
			st.incomplete = true
			return st
		}
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		f, err := os.Open(dir)
		if err != nil {
			st.incomplete = true
			continue
		}
		ents, err := f.ReadDir(-1)
		f.Close()
		if err != nil {
			st.incomplete = true
		}
		for _, e := range ents {
			fi, err := e.Info()
			if err != nil {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if isLinkLike(fi) {
				if len(st.links) < 5 {
					t, _ := os.Readlink(p)
					rel, _ := filepath.Rel(root, p)
					st.links = append(st.links, rel+" → "+t)
				}
				continue
			}
			if fi.IsDir() {
				stack = append(stack, p)
				continue
			}
			accountFile(&st, fi)
		}
	}
	return st
}

// ---------- classificação ----------

var secretLike = regexp.MustCompile(`(?i)^(\.env(\..*)?|.*\.(pem|key|pfx|p12|dpapi|kdbx)|id_(rsa|ed25519|ecdsa).*|credentials.*|secrets?(\..*)?)$`)
var dataLike = regexp.MustCompile(`(?i)\.(db|sqlite|sqlite3|mdb|accdb|dump|bak|backup)$`)
var tempSeg = map[string]bool{"tmp": true, ".tmp": true, "temp": true, ".temp": true}
var rebuildSeg = map[string]bool{"bin": true, "releases": true, "release": true, "dist": true, "out": true, "target": true, "test-results": true,
	"playwright-report": true, "coverage": true, ".nyc_output": true}

func (ra *RepoAudit) relOf(it *RepoItem) string {
	for _, b := range []string{ra.Root, ra.tempDir} {
		if b != "" && IsWithin(b, it.Path, false) {
			if r, err := filepath.Rel(b, it.Path); err == nil {
				return r
			}
		}
	}
	return it.Path
}

func (ra *RepoAudit) classify(ctx context.Context, it *RepoItem, cited map[string]bool) {
	it.Rel = ra.relOf(it)
	recent := it.LastMod > 0 && ra.now.Sub(time.UnixMilli(it.LastMod)) < 24*time.Hour
	set := func(rec, kind, label, reason string) {
		it.Rec, it.Reason = rec, reason
		if it.Kind != "files" {
			it.Kind = kind
		}
		if it.KindLabel == "" || it.Kind != "files" {
			it.KindLabel = label
		}
	}
	if it.ReadOnly > 0 {
		it.Badges = append(it.Badges, "somente leitura")
	}
	if it.CloudOnly > 0 {
		it.Badges = append(it.Badges, "parte só na nuvem")
	}
	if len(it.Links) > 0 && it.Kind != "link" {
		it.Badges = append(it.Badges, "contém links")
	}
	if recent {
		it.Badges = append(it.Badges, "alterado nas últimas 24 h")
	}

	switch {
	case it.Kind == "link":
		set(RecKeep, "link", "Link ou junction", "É um atalho do sistema de arquivos (link ou junction). O Raio-X não segue nem remove links; apagar o link não afetaria o destino.")
		return
	case it.worktree:
		ra.classifyWorktree(ctx, it, recent)
		return
	}

	name := filepath.Base(it.Path)
	lower := strings.ToLower(name)
	segs := strings.Split(strings.ToLower(filepath.ToSlash(it.Rel)), "/")
	inSeg := func(m map[string]bool) bool {
		for _, s := range segs[:len(segs)-1] {
			if m[s] {
				return true
			}
		}
		return false
	}

	// Segredos e dados locais nunca são recomendados.
	if !it.IsDir && it.Kind != "files" && secretLike.MatchString(name) {
		set(RecKeep, "secret", "Configuração ou chave local", "Pode conter senhas, chaves ou configurações locais. O Raio-X não recomenda apagar.")
		return
	}
	if it.Section == SecLocal {
		set(RecKeep, "local", "Não versionado", "Não está no Git nem é ignorado: pode ser trabalho em andamento que ainda não foi adicionado ao repositório.")
		return
	}

	// Clone aninhado (pasta com .git, no próprio item ou um nível abaixo).
	if it.IsDir {
		if c := findNestedRepo(it.Path); c != "" {
			it.clone = c
			ra.classifyClone(ctx, it, recent)
			return
		}
	}

	if it.Section == SecTemp {
		ra.classifyTemp(it, recent)
		return
	}
	if it.IsDir && hasPostgresInUse(it.Path) {
		set(RecKeep, "data", "Banco de dados local", "Há um banco PostgreSQL em execução nesta pasta (postmaster.pid).")
		return
	}
	if !it.IsDir && it.Kind != "files" && dataLike.MatchString(name) {
		set(RecDecide, "data", "Dados ou backup local", "Banco de dados ou backup local ignorado pelo Git. Confira se ainda precisa dele.")
		return
	}

	k, isArt := artifactKind(name)
	switch {
	case isArt && (k.Group == "build" || k.Group == "cache") && !tempSeg[lower]:
		set(RecRebuild, "build", k.Label, "Ignorado pelo Git e recriado ao instalar dependências, compilar ou usar a ferramenta.")
	case strings.HasPrefix(lower, "results") && inSegName(segs, "visual-tests", "tests", "e2e", "playwright"):
		set(RecRebuild, "build", "Resultados de testes", "Resultados de testes ignorados pelo Git; são gerados de novo ao rodar os testes.")
	case rebuildSeg[lower] || inSeg(rebuildSeg) || (len(segs) > 1 && segs[0] == "build"):
		set(RecRebuild, "build", "Saída de build", "Ignorado pelo Git; é gerado de novo ao compilar ou empacotar.")
		if strings.HasPrefix(lower, ".rollback") || strings.Contains(lower, "rollback") {
			it.KindLabel = "Cópias para voltar versão"
			it.Reason = "Cópias de versões anteriores guardadas para voltar versão localmente."
		}
	case tempSeg[lower] || inSeg(tempSeg):
		set(RecDelete, "temp", "Temporário", "Pasta temporária ignorada pelo Git.")
	default:
		set(RecDecide, "other", "Ignorado pelo Git", "Ignorado pelo Git, mas não é um tipo reconhecido de build ou temporário. Confira antes de apagar.")
	}
	// Dependências e caches citados nos docs são, em geral, instruções de
	// instalação, não evidências: a citação só vale para as demais pastas.
	if !isArt && cited[strings.ToLower(filepath.ToSlash(it.Rel))] {
		it.Badges = append(it.Badges, "citado nos docs")
		if it.Rec == RecDelete || it.Rec == RecRebuild {
			it.Rec = RecDecide
		}
		it.Reason = "Documentos versionados citam esta pasta (provável evidência de teste ou homologação). Apagar não afeta o projeto, só a trilha de evidências."
	}
	if recent && it.Rec == RecDelete {
		it.Rec = RecDecide
		it.Reason += " Foi alterado nas últimas 24 horas e pode estar em uso."
	}
}

func inSegName(segs []string, names ...string) bool {
	for _, s := range segs {
		for _, n := range names {
			if s == n {
				return true
			}
		}
	}
	return false
}

func (ra *RepoAudit) classifyWorktree(ctx context.Context, it *RepoItem, recent bool) {
	it.Kind, it.KindLabel = "worktree", "Worktree do Git"
	if ra.git == nil {
		it.Rec, it.Reason = RecKeep, "Sem o Git instalado não dá para confirmar se o trabalho deste worktree já foi integrado."
		return
	}
	if _, err := os.Stat(filepath.Join(it.Path, ".git")); err != nil {
		it.Rec, it.Reason = RecKeep, "O arquivo .git do worktree não foi encontrado."
		return
	}
	dirty, err := ra.git.dirtyCount(ctx, it.Path)
	if err != nil {
		it.Rec, it.Reason = RecKeep, "Não foi possível ler o estado do worktree: "+err.Error()
		return
	}
	head := ra.git.line(ctx, it.Path, "rev-parse", "HEAD")
	uniq, err := ra.git.countNotIn(ctx, ra.Root, head, ra.refs)
	if err != nil {
		it.Rec, it.Reason = RecKeep, "Não foi possível conferir os commits: "+err.Error()
		return
	}
	switch {
	case dirty > 0:
		it.Rec, it.Reason = RecKeep, fmt.Sprintf("Tem %d arquivo(s) alterado(s) ou novo(s) sem commit.", dirty)
	case uniq > 0:
		it.Rec, it.Reason = RecKeep, fmt.Sprintf("Tem %d commit(s) que não estão em %s nem em nenhuma branch remota.", uniq, refsLabel(ra.refs))
	case recent:
		it.Rec, it.Reason = RecDecide, "Sem alterações e já integrado, mas foi usado nas últimas 24 horas: confira se nenhuma sessão está trabalhando nele."
	default:
		it.Rec, it.Reason = RecDelete, "Sem alterações pendentes e com o commit atual já em "+refsLabel(ra.refs)+" ou numa branch remota. A branch continua no repositório."
	}
	// Worktrees fora da pasta costumam ser de outra ferramenta (Codex, outro
	// editor), que pode ainda contar com eles: nunca entram na seleção segura.
	if it.Section == SecExternal && it.Rec == RecDelete {
		it.Rec = RecDecide
		it.Reason += " Fica fora da pasta do projeto e pode pertencer a outra ferramenta; confira antes de enviar."
	}
}

func refsLabel(refs []string) string {
	if len(refs) == 0 {
		return "branches remotas"
	}
	return strings.Join(refs, " / ")
}

// classifyClone confere um clone aninhado contra o repositório principal.
func (ra *RepoAudit) classifyClone(ctx context.Context, it *RepoItem, recent bool) {
	it.Kind, it.KindLabel = "clone", "Cópia do repositório (clone)"
	gitPath := filepath.Join(it.clone, ".git")
	if fi, err := os.Stat(gitPath); err == nil && fi.IsDir() && !exists(filepath.Join(gitPath, "HEAD")) {
		it.Rec, it.Reason = RecDelete, "Clone incompleto: a pasta .git não tem HEAD nem branches, então nem o Git o reconhece."
		return
	}
	if ra.git == nil {
		it.Rec, it.Reason = RecKeep, "Sem o Git instalado não dá para conferir se este clone tem trabalho exclusivo."
		return
	}
	head := ra.git.line(ctx, it.clone, "rev-parse", "--verify", "--quiet", "HEAD")
	if head == "" {
		it.Rec, it.Reason = RecDelete, "Clone sem nenhum commit válido (HEAD ilegível)."
		return
	}
	dirty, _ := ra.git.dirtyCount(ctx, it.clone)
	tips := []string{head}
	if out, err := ra.git.run(ctx, it.clone, "for-each-ref", "--format=%(objectname)", "refs/heads"); err == nil {
		tips = append(tips, strings.Fields(out)...)
	}
	missing, err := ra.git.missingObjects(ctx, ra.Root, uniqueStrings(tips))
	if err != nil {
		it.Rec, it.Reason = RecKeep, "Não foi possível comparar com o repositório principal: "+err.Error()
		return
	}
	uniqueFiles := 0
	for _, tip := range missing {
		n, ok := ra.uniqueContent(ctx, it.clone, tip)
		if !ok {
			it.Rec, it.Reason = RecKeep, "Tem commits que não existem no repositório principal e não foi possível achar um ponto em comum (pode ser outro repositório)."
			return
		}
		uniqueFiles += n
	}
	switch {
	case uniqueFiles > 0:
		it.Rec, it.Reason = RecKeep, fmt.Sprintf("Tem %d arquivo(s) cujo conteúdo só existe neste clone.", uniqueFiles)
	case dirty > 0:
		it.Rec, it.Reason = RecDecide, fmt.Sprintf("Tem %d arquivo(s) alterado(s) sem commit neste clone.", dirty)
	case len(missing) > 0:
		it.Rec, it.Reason = RecDelete, "Tem commits que só existem aqui, mas o conteúdo de todos os arquivos já está no repositório principal (o trabalho foi integrado de outra forma)."
	default:
		it.Rec, it.Reason = RecDelete, "Cópia sem nada exclusivo: todos os commits já existem no repositório principal."
	}
	if recent && it.Rec == RecDelete {
		it.Rec = RecDecide
		it.Reason += " Foi alterado nas últimas 24 horas e pode estar em uso."
	}
}

// uniqueContent conta arquivos de tip (no clone) cujo conteúdo não existe no
// repositório principal, a partir do primeiro commit em comum.
func (ra *RepoAudit) uniqueContent(ctx context.Context, clone, tip string) (int, bool) {
	out, err := ra.git.run(ctx, clone, "rev-list", "--max-count=500", tip)
	if err != nil {
		return 0, false
	}
	revs := strings.Fields(out)
	miss, err := ra.git.missingObjects(ctx, ra.Root, revs)
	if err != nil {
		return 0, false
	}
	missSet := map[string]bool{}
	for _, m := range miss {
		missSet[m] = true
	}
	base := ""
	for _, r := range revs {
		if !missSet[r] {
			base = r
			break
		}
	}
	if base == "" {
		return 0, false
	}
	files, err := ra.git.run(ctx, clone, "diff", "--name-only", "--no-renames", "--diff-filter=AM", base, tip)
	if err != nil {
		return 0, false
	}
	var blobs []string
	for _, f := range strings.Split(strings.TrimSpace(files), "\n") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		if b := ra.git.line(ctx, clone, "rev-parse", tip+":"+f); b != "" {
			blobs = append(blobs, b)
		}
	}
	m, err := ra.git.missingObjects(ctx, ra.Root, blobs)
	if err != nil {
		return 0, false
	}
	return len(m), true
}

func (ra *RepoAudit) classifyTemp(it *RepoItem, recent bool) {
	it.Kind, it.KindLabel = "temp", "Sobra na pasta Temp"
	switch {
	case it.IsDir && hasPostgresInUse(it.Path):
		it.Rec, it.Reason = RecKeep, "Há um banco PostgreSQL em execução nesta pasta (postmaster.pid)."
	case recent:
		it.Rec, it.Reason = RecDecide, "Tem o nome do projeto e foi alterado nas últimas 24 horas: pode estar em uso."
	case it.IsDir && it.Files > 0 && it.ReadOnly == it.Files && exists(filepath.Join(it.Path, "cache", "download")):
		it.KindLabel = "Cache de módulos Go"
		it.Rec, it.Reason = RecDelete, "Cache de módulos do Go: o Go baixa de novo se precisar. Os arquivos são somente leitura por desenho, por isso a Limpeza de Disco do Windows não os remove."
	default:
		it.Rec, it.Reason = RecDelete, "Pasta temporária com o nome do projeto, sem uso nas últimas 24 horas."
		if it.ReadOnly > 0 {
			it.Reason += " Tem arquivos somente leitura, que a Limpeza de Disco do Windows não remove."
		}
	}
}

// findNestedRepo devolve a pasta com .git no item ou um nível abaixo dele.
func findNestedRepo(dir string) string {
	if exists(filepath.Join(dir, ".git")) {
		return dir
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		c := filepath.Join(dir, e.Name())
		if fi, err := os.Lstat(c); err != nil || isLinkLike(fi) {
			continue
		}
		if exists(filepath.Join(c, ".git")) {
			return c
		}
	}
	return ""
}

// hasPostgresInUse procura um postmaster.pid até dois níveis abaixo.
func hasPostgresInUse(dir string) bool {
	if exists(filepath.Join(dir, "postmaster.pid")) {
		return true
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range ents {
		if e.IsDir() && exists(filepath.Join(dir, e.Name(), "postmaster.pid")) {
			return true
		}
	}
	return false
}

// citedPaths procura, nos arquivos versionados, menções às pastas abertas
// (por exemplo "outputs/teste-20261012") e devolve os caminhos citados.
func (ra *RepoAudit) citedPaths(ctx context.Context, items []*RepoItem) map[string]bool {
	cited := map[string]bool{}
	if ra.git == nil {
		return cited
	}
	parents := map[string]bool{}
	for _, it := range items {
		if it.Section != SecIgnored || !IsWithin(ra.Root, it.Path, false) {
			continue
		}
		rel, err := filepath.Rel(ra.Root, filepath.Dir(it.Path))
		if err != nil || rel == "." {
			continue
		}
		parents[filepath.ToSlash(rel)] = true
	}
	if len(parents) == 0 {
		return cited
	}
	var alts []string
	for p := range parents {
		alts = append(alts, regexp.QuoteMeta(p))
	}
	sort.Strings(alts)
	re := "(" + strings.Join(alts, "|") + ")/[A-Za-z0-9._-]+"
	out, err := ra.git.run(ctx, ra.Root, "grep", "-I", "-h", "-o", "-E", re)
	if err != nil && out == "" {
		return cited
	}
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimRight(strings.TrimSpace(ln), ".")
		if ln != "" {
			cited[strings.ToLower(ln)] = true
		}
	}
	return cited
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// ---------- limpeza ----------

// RepoCleanResult resume o envio à Lixeira.
type RepoCleanResult struct {
	OpID      string         `json:"opId"`
	Sent      []TrashOutcome `json:"sent"`
	Preserved []TrashOutcome `json:"preserved"`
	Pending   []TrashOutcome `json:"pending"`
	SentBytes int64          `json:"sentBytes"`
	Pruned    bool           `json:"pruned"`
	PruneNote string         `json:"pruneNote"`
	Bin       RecycleBinInfo `json:"bin"`
}

// binMargin é a folga mantida abaixo da capacidade máxima da Lixeira: passar
// do limite faz o Windows apagar de vez os itens mais antigos dela.
const binMargin = 0.97

// Clean envia à Lixeira os itens escolhidos, do menor para o maior, parando
// cada item que não caiba na Lixeira (fica "pendente"). Cada item é
// revalidado imediatamente antes do envio.
func (ra *RepoAudit) Clean(ctx context.Context, ids []string, j *Journal) (RepoCleanResult, error) {
	var res RepoCleanResult
	if ra.running.Load() {
		return res, errors.New("a análise ainda está em andamento")
	}
	ra.mu.Lock()
	var items []*RepoItem
	for _, id := range ids {
		if it, ok := ra.byID[id]; ok && !it.Sent {
			items = append(items, it)
		}
	}
	ra.mu.Unlock()
	if len(items) == 0 {
		return res, errors.New("nenhum item selecionado")
	}
	sort.SliceStable(items, func(a, b int) bool { return items[a].Size < items[b].Size })
	w, err := j.Begin(OpHeader{Type: "cleanup", Folder: ra.Root, Description: fmt.Sprintf("Sobras de repositório: %d item(ns) de %s", len(items), filepath.Base(ra.Root))})
	if err != nil {
		return res, fmt.Errorf("não foi possível criar o registro da operação: %v", err)
	}
	defer w.Close()
	res.OpID = w.ID
	sentWorktree := false
	vols := newRecycleVols()
	var ready []*RepoItem
	var paths []string
	for _, it := range items {
		keep := func(reason string) {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Size: it.Size, Reason: reason})
		}
		if !it.Selectable {
			keep("Item apenas informativo: " + it.Reason)
			continue
		}
		if reason := ra.revalidate(ctx, it); reason != "" {
			keep(reason)
			continue
		}
		if ok, reason := vols.check(it.Path, it.Size); !ok {
			keep(reason)
			continue
		}
		if ok, bin := vols.reserve(it.Path, it.Size, binMargin); !ok {
			res.Pending = append(res.Pending, TrashOutcome{Path: it.Path, Size: it.Size, Reason: fmt.Sprintf("Não cabe na Lixeira agora (%s ocupados de %s). Esvazie a Lixeira e repita a limpeza; enviar assim faria o Windows apagar de vez os itens mais antigos dela.", FormatBytes(bin.Used), FormatBytes(bin.Max))})
			continue
		}
		ready = append(ready, it)
		if len(it.group) > 0 {
			paths = append(paths, it.group...)
		} else {
			paths = append(paths, it.Path)
		}
	}
	// Todos juntos para a Lixeira; um item de vários arquivos soltos só conta
	// como enviado se todos os arquivos dele foram.
	errs := recycleBatch(paths)
	k := 0
	for _, it := range ready {
		n := 1
		if len(it.group) > 0 {
			n = len(it.group)
		}
		var failed error
		for _, err := range errs[k : k+n] {
			if err != nil && failed == nil {
				failed = err
			}
		}
		k += n
		if failed != nil {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Size: it.Size, Reason: failed.Error()})
			continue
		}
		_ = w.Append(OpEntry{Kind: "trash", From: it.Path, Size: it.Size, Note: it.KindLabel})
		res.Sent = append(res.Sent, TrashOutcome{Path: it.Path, Size: it.Size})
		res.SentBytes += it.Size
		if it.worktree {
			sentWorktree = true
		}
		ra.mu.Lock()
		it.Sent, it.Selectable = true, false
		it.Reason = "Enviado à Lixeira."
		ra.mu.Unlock()
	}
	ra.mu.Lock()
	prunable := ra.result.Prunable
	ra.mu.Unlock()
	if (sentWorktree || prunable > 0) && ra.git != nil {
		if _, err := ra.git.run(ctx, ra.mainRoot, "worktree", "prune"); err != nil {
			res.PruneNote = "Não foi possível limpar o registro dos worktrees: " + err.Error()
		} else {
			res.Pruned = true
			res.PruneNote = "Registro dos worktrees removidos limpo (git worktree prune). As branches continuam no repositório."
		}
	}
	res.Bin = RecycleBinStatus(ra.Root)
	return res, nil
}

// revalidate confere, logo antes do envio, que o item é o mesmo da análise e
// que continua seguro. Devolve o motivo para preservar, ou "".
func (ra *RepoAudit) revalidate(ctx context.Context, it *RepoItem) string {
	if err := ra.guard.checkForbidden(it.Path); err != nil {
		return err.Error()
	}
	if it.base != "" && !samePath(it.base, filepath.Dir(it.Path)) {
		if err := EnsureInside(it.base, it.Path); err != nil {
			return err.Error()
		}
	}
	if len(it.group) > 0 {
		for _, f := range it.group {
			fi, err := os.Lstat(f)
			if err != nil || isLinkLike(fi) || fi.IsDir() {
				return "Os arquivos soltos mudaram desde a análise. Refaça a análise."
			}
		}
		return ""
	}
	fi, err := os.Lstat(it.Path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "O item não existe mais."
		}
		return "Não foi possível verificar o item: " + err.Error()
	}
	if isLinkLike(fi) || fi.IsDir() != it.IsDir {
		return "O item foi substituído por um link ou por outro tipo de item após a análise."
	}
	if fid, err := fileIdentity(it.Path); err != nil || (!it.fid.IsZero() && fid != it.fid) {
		return "O item foi substituído por outro após a análise."
	}
	if fi.ModTime().UnixNano() != it.dirMod {
		return "O conteúdo mudou após a análise. Refaça a análise para conferir."
	}
	if it.worktree {
		ra.classifyWorktree(ctx, it, false)
		if it.Rec == RecKeep {
			return "O worktree mudou: " + it.Reason
		}
	}
	if it.clone != "" && ra.git != nil {
		if n, err := ra.git.dirtyCount(ctx, it.clone); err == nil && n > 0 && it.Rec == RecDelete {
			return fmt.Sprintf("O clone passou a ter %d arquivo(s) alterado(s).", n)
		}
	}
	return ""
}

// RecycleBinStatus lê o uso e a capacidade máxima da Lixeira do volume de path.
func RecycleBinStatus(path string) RecycleBinInfo {
	info := RecycleBinInfo{Volume: filepath.VolumeName(path)}
	if info.Volume == "" || strings.HasPrefix(info.Volume, `\\`) {
		info.Note = "Pastas de rede não têm Lixeira."
		return info
	}
	root := info.Volume + `\`
	used, items, err := queryRecycleBin(root)
	if err != nil {
		info.Note = "A Lixeira não está disponível nesta unidade."
		return info
	}
	info.Available, info.Used, info.Items = true, used, items
	info.Max = recycleBinMax(root)
	return info
}
