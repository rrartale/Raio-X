package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ArtifactKind descreve um nome de pasta procurado na limpeza de projetos.
type ArtifactKind struct {
	Name    string `json:"name"`
	Group   string `json:"group"` // build | cache | temp
	Label   string `json:"label"`
	Default bool   `json:"default"` // marcado por padrão na interface
}

// ArtifactKinds são os únicos nomes procurados (comparação exata).
var ArtifactKinds = []ArtifactKind{
	{"node_modules", "build", "Dependências do Node.js", true},
	{".next", "build", "Build do Next.js", true},
	{"dist", "build", "Saída de build", true},
	{"build", "build", "Saída de build", true},
	{"target", "build", "Saída de build (Rust, Maven, sbt)", true},
	{".venv", "build", "Ambiente virtual Python", true},
	{"venv", "build", "Ambiente virtual Python", true},
	{".nuxt", "build", "Build do Nuxt", true},
	{".output", "build", "Saída do Nuxt/Nitro", true},
	{".svelte-kit", "build", "Build do SvelteKit", true},
	{"obj", "build", "Intermediários do .NET", true},
	{".tox", "build", "Ambientes do tox", true},
	{"bin", "build", "Saída de compilação do .NET", true},
	{"vendor", "build", "Dependências do Composer, Bundler ou Go", true},
	{"out", "build", "Saída de build (Next.js export, Electron, tsc, IntelliJ)", true},
	{".idea", "ide", "Configurações do IDE JetBrains", true},
	{".turbo", "cache", "Cache do Turborepo", true},
	{"__pycache__", "cache", "Bytecode Python", true},
	{".cache", "cache", "Cache de ferramentas JS/Python", true},
	{".parcel-cache", "cache", "Cache do Parcel", true},
	{".vite", "cache", "Cache do Vite", true},
	{".angular", "cache", "Cache do Angular CLI", true},
	{".pytest_cache", "cache", "Cache do pytest", true},
	{".mypy_cache", "cache", "Cache do mypy", true},
	{".ruff_cache", "cache", "Cache do Ruff", true},
	{".gradle", "cache", "Cache do Gradle no projeto", true},
	{".dart_tool", "cache", "Cache do Dart/Flutter", true},
	{"coverage", "cache", "Relatório de cobertura de testes", true},
	{".nyc_output", "cache", "Dados de cobertura (nyc)", true},
	{"tmp", "temp", "Pasta temporária do projeto", true},
	{"temp", "temp", "Pasta temporária do projeto", true},
	{".tmp", "temp", "Pasta temporária do projeto", true},
	{".temp", "temp", "Pasta temporária do projeto", true},
}

func artifactKind(n string) (ArtifactKind, bool) {
	for _, a := range ArtifactKinds {
		if n == a.Name {
			return a, true
		}
	}
	return ArtifactKind{}, false
}

func isArtifactName(n string) bool { _, ok := artifactKind(n); return ok }

// Artifact é uma pasta recriável encontrada.
type Artifact struct {
	ID          string `json:"id"`
	Project     string `json:"project"`
	ProjectPath string `json:"projectPath"`
	Path        string `json:"path"`
	Rel         string `json:"rel"`
	Kind        string `json:"kind"`
	Group       string `json:"group"`
	Label       string `json:"label"`
	Size        int64  `json:"size"`
	Files       int64  `json:"files"`
	LastMod     int64  `json:"lastMod"`
	AgeDays     int    `json:"ageDays"`
	AgeKnown    bool   `json:"ageKnown"`
	AgeNote     string `json:"ageNote"`
	Recent      bool   `json:"recent"`
	Eligible    bool   `json:"eligible"`
	Reason      string `json:"reason"`
	Sized       bool   `json:"sized"`
	Sent        bool   `json:"sent"`

	fid     FileID
	dirMod  int64
	incompl bool
	nonPyc  string
	srcLike string
	docLike string
	gitRoot string
}

// ProjectTotal agrega artefatos por projeto (para o gráfico).
type ProjectTotal struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Recoverable int64  `json:"recoverable"`
	Diagnostic  int64  `json:"diagnostic"`
	Count       int    `json:"count"`
}

// ProjectResult é o resultado da busca por pastas recriáveis.
type ProjectResult struct {
	ScanID      string         `json:"scanId"`
	Root        string         `json:"root"`
	Artifacts   []Artifact     `json:"artifacts"`
	Recoverable int64          `json:"recoverable"`
	Diagnostic  int64          `json:"diagnostic"`
	Top         []ProjectTotal `json:"top"`
	Denied      []string       `json:"denied"`
	Partial     bool           `json:"partial"`
	WorkOK      bool           `json:"workOk"`
	WorkReason  string         `json:"workReason"`
	DurationMs  int64          `json:"durationMs"`
	// ScanRoot é a pasta analisada; Root é a pasta de trabalho atual, que pode
	// ser uma subpasta dela (Narrowed) escolhida depois da análise.
	ScanRoot    string           `json:"scanRoot"`
	Narrowed    bool             `json:"narrowed"`
	Suggestions []WorkSuggestion `json:"suggestions"`
}

// WorkSuggestion é uma subpasta permitida que contém projetos encontrados.
type WorkSuggestion struct {
	Path        string `json:"path"`
	Recoverable int64  `json:"recoverable"`
	Diagnostic  int64  `json:"diagnostic"`
	Count       int    `json:"count"`
	Eligible    int    `json:"eligible"`
}

// ProjectProgress é o andamento da busca.
type ProjectProgress struct {
	ScanID    string `json:"scanId"`
	Phase     string `json:"phase"`
	Current   string `json:"current"`
	Dirs      int64  `json:"dirs"`
	Found     int64  `json:"found"`
	Sized     int64  `json:"sized"`
	Bytes     int64  `json:"bytes"`
	Running   bool   `json:"running"`
	Cancelled bool   `json:"cancelled"`
}

// ProjectScan procura pastas recriáveis em uma pasta de projetos.
type ProjectScan struct {
	ID      string
	Root    string
	guard   *Guard
	cancel  context.CancelFunc
	done    chan struct{}
	started time.Time

	phase                     atomic.Value
	current                   atomic.Value
	dirs, found, sized, bytes atomic.Int64
	running, cancelled        atomic.Bool

	mu     sync.Mutex
	result ProjectResult
	byID   map[string]*Artifact
	now    time.Time
	names  map[string]bool
	// todos os achados da busca e a pasta de trabalho em uso (ver Restrict)
	all      []*Artifact
	denied   []string
	partial  bool
	workRoot string
}

// NewProjectScan cria a busca (validar o caminho para leitura antes). Sem
// names, procura todos os tipos conhecidos; nomes desconhecidos são ignorados.
func NewProjectScan(root string, g *Guard, names ...string) *ProjectScan {
	ps := &ProjectScan{ID: newID(), Root: root, guard: g, done: make(chan struct{}), byID: map[string]*Artifact{}, names: map[string]bool{}}
	for _, n := range names {
		if isArtifactName(n) {
			ps.names[n] = true
		}
	}
	if len(ps.names) == 0 {
		for _, k := range ArtifactKinds {
			ps.names[k.Name] = true
		}
	}
	ps.phase.Store("Procurando pastas")
	ps.current.Store(root)
	return ps
}

// Start inicia a busca em segundo plano.
func (ps *ProjectScan) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	ps.cancel = cancel
	ps.started = time.Now()
	ps.now = time.Now()
	ps.running.Store(true)
	go func() {
		defer close(ps.done)
		defer cancel()
		ps.run(ctx)
		ps.running.Store(false)
	}()
}

// Cancel interrompe a busca.
func (ps *ProjectScan) Cancel() {
	if ps.cancel != nil {
		ps.cancel()
	}
}

// Wait aguarda o término.
func (ps *ProjectScan) Wait() { <-ps.done }

// Progress devolve o andamento.
func (ps *ProjectScan) Progress() ProjectProgress {
	ph, _ := ps.phase.Load().(string)
	cur, _ := ps.current.Load().(string)
	return ProjectProgress{ScanID: ps.ID, Phase: ph, Current: cur, Dirs: ps.dirs.Load(), Found: ps.found.Load(),
		Sized: ps.sized.Load(), Bytes: ps.bytes.Load(), Running: ps.running.Load(), Cancelled: ps.cancelled.Load()}
}

// Result devolve o resultado (após o término).
func (ps *ProjectScan) Result() ProjectResult {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return ps.result
}

func (ps *ProjectScan) run(ctx context.Context) {
	root := ps.Root
	dirMax := map[string]int64{}
	gitRoots := map[string]bool{}
	var denied []string
	var found []*Artifact

	stack := []string{root}
	for len(stack) > 0 {
		if ctx.Err() != nil {
			break
		}
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		ps.current.Store(dir)
		ps.dirs.Add(1)
		f, err := os.Open(dir)
		if err != nil {
			denied = append(denied, dir)
			continue
		}
		entries, err := f.ReadDir(-1)
		f.Close()
		if err != nil {
			denied = append(denied, dir)
		}
		var maxm int64
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || isLinkLike(info) {
				continue
			}
			name := e.Name()
			p := filepath.Join(dir, name)
			if info.IsDir() {
				// Nunca desce em pastas recriáveis (mesmo as não escolhidas):
				// evita varrer node_modules inteiros e contar pastas aninhadas.
				if k, ok := artifactKind(name); ok {
					if ps.names[name] {
						found = append(found, &Artifact{ID: newID(), Path: p, Kind: name, Group: k.Group, Label: k.Label, dirMod: info.ModTime().UnixNano()})
						ps.found.Add(1)
					}
					continue
				}
				if name == ".git" {
					gitRoots[strings.ToLower(dir)] = true
					for _, gf := range []string{"index", "HEAD"} {
						if gi, err := os.Stat(filepath.Join(p, gf)); err == nil && gi.ModTime().UnixMilli() > maxm {
							maxm = gi.ModTime().UnixMilli()
						}
					}
					continue
				}
				stack = append(stack, p)
				continue
			}
			if name == ".git" {
				gitRoots[strings.ToLower(dir)] = true
			}
			if m := info.ModTime().UnixMilli(); m > maxm {
				maxm = m
			}
		}
		dirMax[strings.ToLower(dir)] = maxm
	}
	walkCancelled := ctx.Err() != nil

	// Propaga a data mais recente para as pastas ancestrais.
	rootKey := strings.ToLower(root)
	sub := map[string]int64{}
	for d, m := range dirMax {
		if m == 0 {
			continue
		}
		cur := d
		for {
			if sub[cur] >= m {
				break
			}
			sub[cur] = m
			if cur == rootKey {
				break
			}
			parent := filepath.Dir(cur)
			if parent == cur || !IsWithin(rootKey, parent, true) {
				break
			}
			cur = parent
		}
	}

	// Calcula tamanhos em paralelo.
	ps.phase.Store("Calculando tamanhos")
	jobs := make(chan *Artifact)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for a := range jobs {
				ps.sizeArtifact(ctx, a)
			}
		}()
	}
	for _, a := range found {
		if ctx.Err() != nil {
			break
		}
		jobs <- a
	}
	close(jobs)
	wg.Wait()
	cancelled := ctx.Err() != nil
	ps.cancelled.Store(cancelled)

	// Projeto, idade e validação de contexto.
	ps.phase.Store("Validando contexto")
	indexes := map[string]*GitIndex{}
	indexErr := map[string]error{}
	now := ps.now
	for _, a := range found {
		parent := filepath.Dir(a.Path)
		proj := parent
		for cur := parent; IsWithin(root, cur, true); cur = filepath.Dir(cur) {
			if gitRoots[strings.ToLower(cur)] {
				proj = cur
				a.gitRoot = cur
				break
			}
			if filepath.Dir(cur) == cur {
				break
			}
		}
		a.ProjectPath = proj
		a.Project = filepath.Base(proj)
		if rel, err := filepath.Rel(proj, a.Path); err == nil {
			a.Rel = rel
		}
		last := sub[strings.ToLower(proj)]
		a.AgeDays = -1
		switch {
		case walkCancelled:
			a.AgeNote = "Análise interrompida antes de ler todos os arquivos"
		case last == 0:
			a.AgeNote = "Nenhum arquivo do projeto fora dos artefatos"
		case time.UnixMilli(last).After(now.Add(24 * time.Hour)):
			a.AgeNote = "Data de alteração no futuro"
		case hasDeniedUnder(denied, proj):
			a.AgeNote = "Há subpastas do projeto sem permissão de leitura"
		default:
			a.AgeKnown = true
			a.LastMod = last
			a.AgeDays = int(now.Sub(time.UnixMilli(last)).Hours() / 24)
			if a.AgeDays < 0 {
				a.AgeDays = 0
			}
			a.Recent = a.AgeDays <= 7
		}
		if a.Recent {
			a.AgeNote = "Em uso recente"
		}
		var idx *GitIndex
		var ierr error
		if a.gitRoot != "" {
			k := strings.ToLower(a.gitRoot)
			if _, ok := indexes[k]; !ok {
				indexes[k], indexErr[k] = LoadGitIndex(a.gitRoot)
			}
			idx, ierr = indexes[k], indexErr[k]
		}
		a.Eligible, a.Reason = validateArtifact(a, idx, ierr)
		if cancelled || walkCancelled {
			a.Eligible = false
			a.Reason = "Análise interrompida: refaça a análise completa para liberar a limpeza desta pasta."
		}
		if fid, err := fileIdentity(a.Path); err == nil {
			a.fid = fid
		} else {
			a.Eligible = false
			a.Reason = "Não foi possível identificar a pasta: " + err.Error()
		}
	}

	ps.mu.Lock()
	ps.all, ps.denied, ps.partial = found, denied, walkCancelled || cancelled
	ps.mu.Unlock()
	ps.publish(root, found, denied)
}

// publish monta o resultado visível para a pasta de trabalho indicada.
func (ps *ProjectScan) publish(work string, found []*Artifact, denied []string) {
	res := ProjectResult{ScanID: ps.ID, Root: work, ScanRoot: ps.Root, Narrowed: !samePath(work, ps.Root), Partial: ps.partial, Denied: denied}
	if _, err := ps.guard.ValidateWorkFolder(work); err != nil {
		res.WorkReason = err.Error()
		res.Suggestions = ps.suggestWorkFolders(work, found)
	} else {
		res.WorkOK = true
	}
	totals := map[string]*ProjectTotal{}
	for _, a := range found {
		res.Artifacts = append(res.Artifacts, *a)
		k := strings.ToLower(a.ProjectPath)
		t := totals[k]
		if t == nil {
			t = &ProjectTotal{Name: a.Project, Path: a.ProjectPath}
			totals[k] = t
		}
		t.Count++
		if a.Eligible {
			res.Recoverable += a.Size
			t.Recoverable += a.Size
		} else {
			res.Diagnostic += a.Size
			t.Diagnostic += a.Size
		}
	}
	for _, t := range totals {
		res.Top = append(res.Top, *t)
	}
	sort.Slice(res.Top, func(i, j int) bool {
		return res.Top[i].Recoverable+res.Top[i].Diagnostic > res.Top[j].Recoverable+res.Top[j].Diagnostic
	})
	if len(res.Top) > 10 {
		res.Top = res.Top[:10]
	}
	sort.Slice(res.Artifacts, func(i, j int) bool { return res.Artifacts[i].Size > res.Artifacts[j].Size })
	res.DurationMs = time.Since(ps.started).Milliseconds()
	ps.mu.Lock()
	ps.result = res
	ps.workRoot = work
	ps.byID = map[string]*Artifact{}
	for _, a := range found {
		ps.byID[a.ID] = a
	}
	ps.mu.Unlock()
}

// suggestWorkFolders propõe, quando a pasta analisada não pode receber
// limpeza, as pastas permitidas mais altas (dentro dela) que contêm projetos.
func (ps *ProjectScan) suggestWorkFolders(work string, found []*Artifact) []WorkSuggestion {
	byKey := map[string]*WorkSuggestion{}
	for _, a := range found {
		best := ""
		for cur := a.ProjectPath; IsWithin(work, cur, false); cur = filepath.Dir(cur) {
			if ps.guard.checkForbidden(cur) != nil {
				break
			}
			best = cur
		}
		if best == "" {
			continue
		}
		k := strings.ToLower(best)
		s := byKey[k]
		if s == nil {
			s = &WorkSuggestion{Path: best}
			byKey[k] = s
		}
		s.Count++
		if a.Eligible {
			s.Recoverable += a.Size
			s.Eligible++
		} else {
			s.Diagnostic += a.Size
		}
	}
	out := make([]WorkSuggestion, 0, len(byKey))
	for _, s := range byKey {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Recoverable != out[j].Recoverable {
			return out[i].Recoverable > out[j].Recoverable
		}
		return out[i].Diagnostic > out[j].Diagnostic
	})
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

// Restrict limita a limpeza a uma subpasta da pasta analisada, sem refazer a
// busca. A subpasta precisa ser uma pasta de trabalho válida; um caminho vazio
// volta à pasta analisada. Cada pasta continua sendo revalidada no envio.
func (ps *ProjectScan) Restrict(sub string) (ProjectResult, error) {
	if ps.running.Load() {
		return ProjectResult{}, errors.New("a busca ainda está em andamento")
	}
	work := ps.Root
	if strings.TrimSpace(sub) != "" {
		n, err := ps.guard.ValidateWorkFolder(sub)
		if err != nil {
			return ProjectResult{}, err
		}
		if !IsWithin(ps.Root, n, true) {
			return ProjectResult{}, fmt.Errorf("\"%s\" fica fora da pasta analisada \"%s\"", n, ps.Root)
		}
		work = n
	}
	ps.mu.Lock()
	all, denied := ps.all, ps.denied
	ps.mu.Unlock()
	var found []*Artifact
	for _, a := range all {
		if IsWithin(work, a.Path, false) {
			found = append(found, a)
		}
	}
	var den []string
	for _, d := range denied {
		if IsWithin(work, d, true) {
			den = append(den, d)
		}
	}
	ps.publish(work, found, den)
	return ps.Result(), nil
}

func hasDeniedUnder(denied []string, proj string) bool {
	for _, d := range denied {
		if IsWithin(proj, d, true) {
			return true
		}
	}
	return false
}

var sourceLikeExt = map[string]bool{".go": true, ".rs": true, ".java": true, ".kt": true, ".cs": true, ".c": true, ".cc": true, ".cpp": true,
	".h": true, ".hpp": true, ".py": true, ".tsx": true, ".jsx": true, ".vue": true, ".svelte": true, ".swift": true, ".rb": true,
	".php": true, ".sh": true, ".ps1": true, ".bat": true, ".cmd": true, ".sln": true, ".csproj": true, ".gradle": true}

// documentos pessoais: numa pasta temporária, indicam que alguém guardou algo ali
var personalDocExt = map[string]bool{".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true,
	".odt": true, ".ods": true, ".odp": true, ".rtf": true, ".jpg": true, ".jpeg": true, ".png": true, ".heic": true, ".gif": true,
	".mp4": true, ".mov": true, ".mkv": true, ".mp3": true, ".wav": true, ".zip": true, ".rar": true, ".7z": true, ".psd": true, ".ai": true,
	".sql": true, ".bak": true, ".key": true, ".pem": true, ".pfx": true, ".env": true}

// tipos cujo conteúdo é conferido contra arquivos com cara de código-fonte
func checksSource(kind string) bool {
	switch kind {
	case "dist", "build", "target", ".output", "coverage", "bin", "out", "tmp", "temp", ".tmp", ".temp":
		return true
	}
	return false
}

func (ps *ProjectScan) sizeArtifact(ctx context.Context, a *Artifact) {
	stack := []string{a.Path}
	checkSrc := checksSource(a.Kind)
	checkDoc := a.Group == "temp"
	for len(stack) > 0 {
		if ctx.Err() != nil {
			return
		}
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		f, err := os.Open(dir)
		if err != nil {
			a.incompl = true
			continue
		}
		entries, err := f.ReadDir(-1)
		f.Close()
		if err != nil {
			a.incompl = true
		}
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || isLinkLike(info) {
				continue
			}
			if info.IsDir() {
				stack = append(stack, filepath.Join(dir, e.Name()))
				continue
			}
			a.Size += info.Size()
			a.Files++
			ps.bytes.Add(info.Size())
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if a.Kind == "__pycache__" && ext != ".pyc" && a.nonPyc == "" {
				a.nonPyc = e.Name()
			}
			if checkDoc && a.docLike == "" && (personalDocExt[ext] || strings.HasPrefix(strings.ToLower(e.Name()), ".env")) {
				a.docLike = e.Name()
			}
			if checkSrc && a.srcLike == "" {
				name := strings.ToLower(e.Name())
				if sourceLikeExt[ext] || (ext == ".ts" && !strings.HasSuffix(name, ".d.ts")) {
					a.srcLike = e.Name()
				}
			}
		}
	}
	a.Sized = true
	ps.sized.Add(1)
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func anyExists(dir string, names ...string) string {
	for _, n := range names {
		if strings.Contains(n, "*") {
			if m, _ := filepath.Glob(filepath.Join(dir, n)); len(m) > 0 {
				return filepath.Base(m[0])
			}
			continue
		}
		if exists(filepath.Join(dir, n)) {
			return n
		}
	}
	return ""
}

// validateArtifact decide se a pasta pode ser oferecida para limpeza ou se
// fica apenas no diagnóstico, com o motivo.
func validateArtifact(a *Artifact, idx *GitIndex, idxErr error) (bool, string) {
	parent := filepath.Dir(a.Path)
	if a.incompl {
		return false, "Há subpastas sem permissão de leitura; o conteúdo não pôde ser confirmado."
	}
	var ok string
	if a.Group != "temp" && hasCacheDirTag(a.Path) {
		ok = "Marcada como cache pela própria ferramenta (CACHEDIR.TAG)."
	} else {
		reason, fail := kindContext(a, parent)
		if fail {
			return false, reason
		}
		ok = reason
	}
	if a.srcLike != "" && checksSource(a.Kind) {
		return false, "Contém arquivos com cara de código-fonte (ex.: " + a.srcLike + "); preservada por segurança."
	}
	if a.docLike != "" {
		return false, "Contém arquivos que parecem documentos ou dados pessoais (ex.: " + a.docLike + "); uma pasta temporária com isso pode guardar algo importante."
	}
	if a.gitRoot != "" {
		if idxErr != nil {
			return false, "Projeto versionado com Git, mas o índice não pôde ser lido para confirmar que não há arquivos versionados: " + idxErr.Error()
		}
		if n, first := idx.TrackedUnder(a.Path); n > 0 {
			return false, fmt.Sprintf("Contém %d arquivo(s) versionado(s) no Git (ex.: %s); preservada.", n, first)
		}
		ok += " Nenhum arquivo versionado no Git."
	}
	return true, ok
}

const cacheDirTagSig = "Signature: 8a477f597d28d172789f06886806bc55"

// hasCacheDirTag reconhece o padrão CACHEDIR.TAG (bford.info/cachedir), usado
// por Cargo, pytest, Ruff e outras ferramentas para marcar caches descartáveis.
func hasCacheDirTag(dir string) bool {
	f, err := os.Open(filepath.Join(dir, "CACHEDIR.TAG"))
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, len(cacheDirTagSig))
	n, _ := f.Read(buf)
	return string(buf[:n]) == cacheDirTagSig
}

var projectMarkers = []string{"package.json", "pyproject.toml", "setup.py", "setup.cfg", "requirements.txt", "Pipfile", "Cargo.toml", "go.mod",
	"pom.xml", "build.gradle", "build.gradle.kts", "settings.gradle", "composer.json", "Gemfile", "pubspec.yaml", "CMakeLists.txt",
	"Makefile", "deno.json", "*.csproj", "*.fsproj", "*.sln", ".git"}

// kindContext confere o arquivo de projeto que justifica cada tipo de pasta.
// Devolve (motivo, falhou).
func kindContext(a *Artifact, parent string) (string, bool) {
	need := func(okText, failText string, names ...string) (string, bool) {
		if m := anyExists(parent, names...); m != "" {
			return okText + " (" + m + " encontrado).", false
		}
		return failText, true
	}
	switch a.Kind {
	case "venv":
		if exists(filepath.Join(a.Path, "pyvenv.cfg")) {
			return "Ambiente virtual Python (pyvenv.cfg); recriável com python -m venv e pip install.", false
		}
		return "Não contém pyvenv.cfg; não parece um ambiente virtual Python.", true
	case ".nuxt", ".output":
		return need("Build do Nuxt/Nitro", "Não há package.json nem nuxt.config ao lado; a finalidade não pôde ser confirmada.", "nuxt.config.*", "package.json")
	case ".svelte-kit":
		return need("Build do SvelteKit", "Não há package.json nem svelte.config ao lado.", "svelte.config.*", "package.json")
	case ".angular":
		return need("Cache do Angular CLI", "Não há angular.json ao lado.", "angular.json")
	case ".parcel-cache", ".vite":
		return need("Cache de build", "Não há package.json ao lado; a finalidade não pôde ser confirmada.", "package.json")
	case ".cache":
		return need("Cache de ferramentas do projeto", "Não há arquivo de projeto ao lado; uma pasta .cache solta pode pertencer a outro programa.", "package.json", "pyproject.toml")
	case "coverage", ".nyc_output":
		return need("Relatório de cobertura de testes, recriado ao rodar os testes", "Não há arquivo de projeto ao lado; a finalidade não pôde ser confirmada.",
			"package.json", "pyproject.toml", "setup.cfg", ".nycrc", "jest.config.*", "vitest.config.*", "go.mod", "pom.xml")
	case ".pytest_cache", ".mypy_cache", ".ruff_cache":
		return need("Cache de ferramenta Python", "Não há arquivo de projeto Python ao lado.", "pyproject.toml", "setup.py", "setup.cfg", "pytest.ini", "tox.ini", "requirements.txt", "*.py")
	case ".tox":
		return need("Ambientes do tox, recriados ao rodar tox", "Não há tox.ini nem pyproject.toml ao lado.", "tox.ini", "pyproject.toml", "setup.cfg")
	case ".gradle":
		return need("Cache do Gradle no projeto", "Não há build.gradle nem settings.gradle ao lado.", "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts")
	case ".dart_tool":
		return need("Cache do Dart/Flutter", "Não há pubspec.yaml ao lado.", "pubspec.yaml")
	case "obj":
		return need("Arquivos intermediários do .NET, recriados ao compilar", "Não há projeto .NET (.csproj/.fsproj/.vbproj) ao lado; uma pasta obj solta pode não ser de build.", "*.csproj", "*.fsproj", "*.vbproj")
	case "out":
		return need("Saída de build, recriada ao compilar", "Uso duvidoso: não há arquivo de projeto ao lado (package.json, next.config, *.iml, build.gradle, pom.xml); a finalidade não pôde ser determinada.",
			"next.config.*", "forge.config.*", "package.json", "tsconfig.json", "*.iml", "build.gradle", "build.gradle.kts", "pom.xml")
	case ".idea":
		if anyExists(a.Path, "workspace.xml", "modules.xml", "misc.xml") == "" {
			return "Não contém os arquivos típicos do JetBrains (workspace.xml, modules.xml, misc.xml); a finalidade não pôde ser confirmada.", true
		}
		return "Configurações do IDE JetBrains, recriadas ao abrir o projeto. Atenção: configurações locais (execuções, layout, histórico) se perdem.", false
	case "bin":
		// bin costuma guardar scripts e ferramentas; só a saída de compilação do .NET é aceita.
		return need("Saída de compilação do .NET, recriada ao compilar", "Uso duvidoso: bin só é aceita ao lado de um projeto .NET (.csproj/.fsproj/.vbproj); fora disso pode guardar scripts ou ferramentas.", "*.csproj", "*.fsproj", "*.vbproj")
	case "vendor":
		switch {
		case exists(filepath.Join(parent, "composer.json")) && exists(filepath.Join(parent, "composer.lock")) && exists(filepath.Join(a.Path, "autoload.php")):
			return "Dependências do Composer (composer.json, composer.lock e vendor\\autoload.php); reinstaláveis com composer install.", false
		case exists(filepath.Join(parent, "Gemfile.lock")) && exists(filepath.Join(a.Path, "bundle")):
			return "Dependências do Bundler (Gemfile.lock e vendor\\bundle); reinstaláveis com bundle install.", false
		case exists(filepath.Join(parent, "go.mod")) && exists(filepath.Join(a.Path, "modules.txt")):
			return "Dependências do Go (go.mod e vendor\\modules.txt); recriáveis com go mod vendor.", false
		}
		return "Uso duvidoso: vendor só é aceita quando é gerenciada pelo Composer (composer.lock e autoload.php), Bundler (Gemfile.lock) ou Go (modules.txt); fora disso pode conter bibliotecas copiadas à mão.", true
	case "tmp", "temp", ".tmp", ".temp":
		return need("Pasta temporária dentro de um projeto, sem código-fonte nem documentos", "Pasta temporária fora de um projeto reconhecido; ela pode guardar arquivos de outra finalidade.", projectMarkers...)
	}
	return legacyKindContext(a, parent)
}

// legacyKindContext cobre os tipos originais da limpeza de projetos.
func legacyKindContext(a *Artifact, parent string) (string, bool) {
	var ok string
	switch a.Kind {
	case "node_modules":
		if m := anyExists(parent, "package.json"); m != "" {
			ok = "package.json ao lado: dependências reinstaláveis com npm, pnpm ou yarn install."
		} else {
			return "Não há package.json ao lado da pasta; a finalidade não pôde ser confirmada.", true
		}
	case ".next":
		if m := anyExists(parent, "package.json", "next.config.*"); m != "" {
			ok = "Cache e saída de build do Next.js (" + m + " encontrado); recriado por next build/dev."
		} else {
			return "Não há package.json nem next.config ao lado; a finalidade não pôde ser confirmada.", true
		}
	case ".turbo":
		if m := anyExists(parent, "turbo.json", "package.json"); m != "" {
			ok = "Cache do Turborepo (" + m + " encontrado)."
		} else {
			return "Não há turbo.json nem package.json ao lado; a finalidade não pôde ser confirmada.", true
		}
	case ".venv":
		if exists(filepath.Join(a.Path, "pyvenv.cfg")) {
			ok = "Ambiente virtual Python (pyvenv.cfg); recriável com python -m venv e pip install."
		} else {
			return "Não contém pyvenv.cfg; não parece um ambiente virtual Python.", true
		}
	case "__pycache__":
		if a.nonPyc != "" {
			return "Contém arquivos que não são bytecode Python (ex.: " + a.nonPyc + ").", true
		}
		ok = "Somente bytecode Python (.pyc), recriado automaticamente."
	case "dist":
		if m := anyExists(parent, "package.json", "pyproject.toml", "setup.py", "setup.cfg", "vite.config.*", "webpack.config.*", "tsconfig.json", "rollup.config.*"); m != "" {
			ok = "Saída de build (" + m + " encontrado)."
		} else {
			return "Uso duvidoso: não há arquivo de configuração de build ao lado; a finalidade não pôde ser determinada.", true
		}
	case "build":
		if m := anyExists(parent, "package.json", "build.gradle", "build.gradle.kts", "settings.gradle", "CMakeLists.txt", "pyproject.toml", "setup.py", "pubspec.yaml", "meson.build"); m != "" {
			ok = "Saída de build (" + m + " encontrado)."
		} else {
			return "Uso duvidoso: não há arquivo de configuração de build ao lado; a finalidade não pôde ser determinada.", true
		}
	case "target":
		if m := anyExists(parent, "Cargo.toml", "pom.xml", "build.sbt"); m != "" {
			ok = "Saída de build (" + m + " encontrado)."
		} else {
			return "Uso duvidoso: não há Cargo.toml, pom.xml ou build.sbt ao lado; a finalidade não pôde ser determinada.", true
		}
	default:
		return "Tipo de pasta não reconhecido.", true
	}
	return ok, false
}

// TrashOutcome é o resultado de um item na limpeza.
type TrashOutcome struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Reason string `json:"reason"`
}

// CleanResult resume a limpeza de projetos.
type CleanResult struct {
	OpID      string         `json:"opId"`
	Sent      []TrashOutcome `json:"sent"`
	Preserved []TrashOutcome `json:"preserved"`
	SentBytes int64          `json:"sentBytes"`
}

// Clean envia à Lixeira as pastas escolhidas, revalidando cada uma.
func (ps *ProjectScan) Clean(ids []string, j *Journal) (CleanResult, error) {
	var res CleanResult
	ps.mu.Lock()
	work := ps.workRoot
	ps.mu.Unlock()
	if work == "" {
		work = ps.Root
	}
	root, err := ps.guard.ValidateWorkFolder(work)
	if err != nil {
		return res, fmt.Errorf("a pasta de projetos não pode ser usada para limpeza: %v", err)
	}
	ps.mu.Lock()
	items := make([]*Artifact, 0, len(ids))
	for _, id := range ids {
		if a, ok := ps.byID[id]; ok {
			items = append(items, a)
		}
	}
	ps.mu.Unlock()
	if len(items) == 0 {
		return res, errors.New("nenhuma pasta selecionada")
	}
	w, err := j.Begin(OpHeader{Type: "cleanup", Folder: root, Description: fmt.Sprintf("Limpeza de %d pasta(s) recriável(is)", len(items))})
	if err != nil {
		return res, fmt.Errorf("não foi possível criar o registro da operação: %v", err)
	}
	defer w.Close()
	res.OpID = w.ID
	vols := newRecycleVols()
	type gitIdx struct {
		idx *GitIndex
		err error
	}
	indexes := map[string]gitIdx{} // o índice do Git é lido uma vez por repositório
	var ready []*Artifact
	var paths []string
	for _, a := range items {
		keep := func(reason string) {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: a.Path, Size: a.Size, Reason: reason})
		}
		if !a.Eligible {
			keep("Pasta apenas de diagnóstico: " + a.Reason)
			continue
		}
		if err := EnsureInside(root, a.Path); err != nil {
			keep(err.Error())
			continue
		}
		fi, err := os.Lstat(a.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				keep("A pasta não existe mais.")
			} else {
				keep("Não foi possível verificar a pasta: " + err.Error())
			}
			continue
		}
		if isLinkLike(fi) || !fi.IsDir() {
			keep("O item foi substituído por um link ou arquivo após a análise.")
			continue
		}
		if fid, err := fileIdentity(a.Path); err != nil || fid != a.fid {
			keep("A pasta foi substituída por outra após a análise.")
			continue
		}
		if fi.ModTime().UnixNano() != a.dirMod {
			keep("O conteúdo da pasta mudou após a análise. Refaça a análise para conferir.")
			continue
		}
		// Revalida o contexto (marcadores e versionamento) com dados atuais.
		var gi gitIdx
		if a.gitRoot != "" {
			var ok bool
			if gi, ok = indexes[a.gitRoot]; !ok {
				gi.idx, gi.err = LoadGitIndex(a.gitRoot)
				indexes[a.gitRoot] = gi
			}
		}
		if ok, reason := validateArtifact(a, gi.idx, gi.err); !ok {
			keep("O contexto do projeto mudou: " + reason)
			continue
		}
		if ok, reason := vols.check(a.Path, a.Size); !ok {
			keep(reason)
			continue
		}
		ready = append(ready, a)
		paths = append(paths, a.Path)
	}
	for i, err := range recycleBatch(paths) {
		a := ready[i]
		if err != nil {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: a.Path, Size: a.Size, Reason: err.Error()})
			continue
		}
		_ = w.Append(OpEntry{Kind: "trash", From: a.Path, Size: a.Size, Note: a.Kind + " de " + a.Project})
		res.Sent = append(res.Sent, TrashOutcome{Path: a.Path, Size: a.Size})
		res.SentBytes += a.Size
		ps.mu.Lock()
		a.Sent = true
		a.Eligible = false
		a.Reason = "Enviada à Lixeira."
		ps.mu.Unlock()
	}
	return res, nil
}
