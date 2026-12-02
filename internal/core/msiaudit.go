package core

// Auditoria do Windows Installer: lê a pasta de cache (normalmente
// C:\Windows\Installer), cruza cada arquivo com o inventário (msiinventory.go)
// e diz, com a evidência, se ele está vinculado a um produto.
//
// Tudo aqui é somente leitura. Esta função não apaga, não move e não altera
// permissão de nada: o "espaço autorizado para limpeza" é sempre zero. Um
// arquivo sem referência NÃO é tratado como seguro para apagar.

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
	"time"

	"golang.org/x/sys/windows"
)

// Classificações.
const (
	MsiProtected = "protected" // reservado pelo sistema
	MsiLinked    = "linked"    // tem referência a um produto ou patch
	MsiOrphan    = "orphan"    // possível órfão: nenhuma referência, com a coleta completa
	MsiUnknown   = "unknown"   // indeterminado: faltam evidências
	MsiConflict  = "conflict"  // inconsistente: as fontes discordam
	MsiMissing   = "missing"   // referência ausente: registrado, mas não está no disco
)

// MsiClassLabels dá o nome de cada classificação, na ordem de exibição.
var MsiClassLabels = []MsiStat{
	{Key: MsiLinked, Label: "Vinculado"},
	{Key: MsiProtected, Label: "Protegido"},
	{Key: MsiOrphan, Label: "Possível órfão"},
	{Key: MsiUnknown, Label: "Indeterminado"},
	{Key: MsiConflict, Label: "Inconsistente"},
	{Key: MsiMissing, Label: "Referência ausente"},
}

func msiClassLabel(key string) string {
	for _, c := range MsiClassLabels {
		if c.Key == key {
			return c.Label
		}
	}
	return key
}

// MsiRef é um produto (ou patch de um produto) ligado a um item do cache.
type MsiRef struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Version   string `json:"version"`
	Context   string `json:"context"`
	UserSID   string `json:"userSid"`
	Patch     string `json:"patch"` // código do patch, quando a ligação é por um patch
	State     string `json:"state"` // estado do patch
}

// MsiEntry é um item da pasta do cache (arquivo ou pasta do primeiro nível),
// ou uma referência registrada cujo arquivo não existe.
type MsiEntry struct {
	ID        string   `json:"id"`
	Class     string   `json:"class"`
	Label     string   `json:"label"` // nome da classificação
	Name      string   `json:"name"`
	Ext       string   `json:"ext"`  // .msi, .msp, .mst, "(pasta)" ou outra
	Kind      string   `json:"kind"` // msi | msp | mst | patchcache | guiddir | dir | file | link
	Path      string   `json:"path"`
	IsDir     bool     `json:"isDir"`
	Size      int64    `json:"size"`
	Files     int64    `json:"files"` // arquivos contados (1 para um arquivo)
	ModTime   int64    `json:"modTime"`
	Product   string   `json:"product"` // nome do produto principal ("" se não há)
	Publisher string   `json:"publisher"`
	Version   string   `json:"version"`
	Products  []MsiRef `json:"products"`
	Evidence  []string `json:"evidence"`
	Reason    string   `json:"reason"` // por que recebeu esta classificação
	Unread    bool     `json:"unread"` // não pôde ser lido por inteiro
}

// MsiStat é uma fatia de um gráfico (por classificação ou por extensão).
type MsiStat struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Bytes int64  `json:"bytes"`
	Count int    `json:"count"`
}

// MsiProductUse é o espaço do cache atribuído a um produto. Um arquivo usado
// por vários produtos é dividido entre eles, para a soma não passar do total.
type MsiProductUse struct {
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Bytes     int64  `json:"bytes"`
	Files     int    `json:"files"`
}

// MsiCoverage resume o quanto do inventário foi lido.
type MsiCoverage struct {
	Level      string   `json:"level"` // complete | partial | none
	OK         int      `json:"ok"`    // fontes completas
	Total      int      `json:"total"` // fontes consultadas
	Conclusive bool     `json:"conclusive"`
	Notes      []string `json:"notes"`
}

// MsiTotals são os indicadores do topo da tela.
type MsiTotals struct {
	Bytes          int64 `json:"bytes"`
	Files          int64 `json:"files"`
	Items          int   `json:"items"`
	LinkedBytes    int64 `json:"linkedBytes"`
	OrphanBytes    int64 `json:"orphanBytes"`
	UnknownBytes   int64 `json:"unknownBytes"`
	ProtectedBytes int64 `json:"protectedBytes"`
	ConflictBytes  int64 `json:"conflictBytes"`
	Missing        int   `json:"missing"`
	// CleanableBytes é sempre zero: esta função não autoriza apagar nada.
	CleanableBytes int64 `json:"cleanableBytes"`
}

// MsiAuditResult é o resultado completo da auditoria.
type MsiAuditResult struct {
	ScanID     string            `json:"scanId"`
	Dir        string            `json:"dir"`
	Entries    []MsiEntry        `json:"entries"`
	Totals     MsiTotals         `json:"totals"`
	ByClass    []MsiStat         `json:"byClass"`
	ByExt      []MsiStat         `json:"byExt"`
	TopFiles   []MsiEntry        `json:"topFiles"`
	Products   []MsiProductUse   `json:"products"`
	Sources    []MsiSourceStatus `json:"sources"`
	Coverage   MsiCoverage       `json:"coverage"`
	Limits     []string          `json:"limits"`
	Elevated   bool              `json:"elevated"`
	Partial    bool              `json:"partial"`
	Cancelled  bool              `json:"cancelled"`
	Error      string            `json:"error"`
	Unread     int               `json:"unread"`
	Records    int               `json:"records"`
	DurationMs int64             `json:"durationMs"`
	FinishedAt int64             `json:"finishedAt"`
}

// MsiProgress é o andamento mostrado na tela.
type MsiProgress struct {
	ScanID    string `json:"scanId"`
	Phase     string `json:"phase"` // inventory | scan | classify | done
	Current   string `json:"current"`
	Records   int64  `json:"records"`
	Files     int64  `json:"files"`
	Bytes     int64  `json:"bytes"`
	Running   bool   `json:"running"`
	Cancelled bool   `json:"cancelled"`
}

// MsiAudit é uma auditoria em andamento ou concluída.
type MsiAudit struct {
	ID      string
	dir     string
	sources []MsiSource
	prot    *Protection

	phase     atomic.Value
	current   atomic.Value
	records   atomic.Int64
	files     atomic.Int64
	bytes     atomic.Int64
	running   atomic.Bool
	cancelled atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}

	mu     sync.Mutex
	result MsiAuditResult
}

// MsiInstallerDir devolve a pasta do cache do Windows Installer deste
// computador (sem supor a unidade C:).
func MsiInstallerDir() string {
	win, err := windows.GetWindowsDirectory()
	if err != nil || win == "" {
		win = os.Getenv("WINDIR")
	}
	return filepath.Join(filepath.Clean(win), "Installer")
}

// NewMsiAudit prepara a auditoria da pasta com as fontes informadas.
func NewMsiAudit(dir string, sources []MsiSource, prot *Protection) *MsiAudit {
	if prot == nil {
		prot = SystemProtection()
	}
	a := &MsiAudit{ID: newID(), dir: filepath.Clean(dir), sources: sources, prot: prot, done: make(chan struct{})}
	a.phase.Store("inventory")
	a.current.Store("")
	return a
}

// NewSystemMsiAudit prepara a auditoria do cache deste computador, com a API
// do Windows Installer e o Registro.
func NewSystemMsiAudit() *MsiAudit {
	return NewMsiAudit(MsiInstallerDir(), []MsiSource{NewMsiAPISource(), NewMsiRegistrySource()}, nil)
}

// Start começa a auditoria em segundo plano.
func (a *MsiAudit) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	a.cancel = cancel
	a.running.Store(true)
	go func() {
		defer close(a.done)
		defer cancel()
		res := a.run(ctx)
		a.mu.Lock()
		a.result = res
		a.mu.Unlock()
		a.phase.Store("done")
		a.running.Store(false)
	}()
}

// Cancel interrompe a auditoria.
func (a *MsiAudit) Cancel() {
	a.cancelled.Store(true)
	if a.cancel != nil {
		a.cancel()
	}
}

// Wait espera a auditoria terminar.
func (a *MsiAudit) Wait() { <-a.done }

// Progress devolve o andamento.
func (a *MsiAudit) Progress() MsiProgress {
	return MsiProgress{ScanID: a.ID, Phase: a.phase.Load().(string), Current: a.current.Load().(string), Records: a.records.Load(),
		Files: a.files.Load(), Bytes: a.bytes.Load(), Running: a.running.Load(), Cancelled: a.cancelled.Load()}
}

// Result devolve o resultado (depois de terminar).
func (a *MsiAudit) Result() MsiAuditResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.result
}

var (
	reMsiGUIDName   = regexp.MustCompile(`(?i)^\{[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\}$`)
	reMsiSourceHash = regexp.MustCompile(`(?i)^SourceHash(\{[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\})$`)
)

// msiKey é a chave de comparação de um caminho.
func msiKey(p string) string { return strings.ToLower(filepath.Clean(p)) }

func (a *MsiAudit) run(ctx context.Context) MsiAuditResult {
	start := time.Now()
	res := MsiAuditResult{ScanID: a.ID, Dir: a.dir}
	if tok := windows.GetCurrentProcessToken(); tok != 0 {
		res.Elevated = tok.IsElevated()
	}
	finish := func() MsiAuditResult {
		res.Cancelled = a.cancelled.Load() || ctx.Err() != nil
		res.Partial = res.Partial || res.Cancelled
		res.DurationMs = time.Since(start).Milliseconds()
		res.FinishedAt = time.Now().UnixMilli()
		return res
	}

	// 1. inventário
	var records []MsiRecord
	for _, src := range a.sources {
		recs, sts := src.Collect(ctx, func(cur string) {
			a.current.Store(cur)
			a.records.Add(1)
		})
		records = append(records, recs...)
		res.Sources = append(res.Sources, sts...)
	}
	res.Records = len(records)
	res.Coverage = msiCoverage(res.Sources)
	if ctx.Err() != nil {
		res.Coverage.Conclusive = false
		return finish()
	}

	// 2. leitura da pasta (sem seguir links nem junctions)
	a.phase.Store("scan")
	entries, unread, err := a.scanDir(ctx)
	if err != nil {
		res.Error = err.Error()
		res.Partial = true
		res.Coverage.Conclusive = false
		res.Coverage.Notes = append(res.Coverage.Notes, "A pasta do cache não pôde ser lida: "+err.Error())
	}
	res.Unread = unread
	if ctx.Err() != nil {
		res.Partial = true
		res.Coverage.Conclusive = false
	}

	// 3. classificação
	a.phase.Store("classify")
	a.current.Store("")
	res.Entries = classifyMsi(a.dir, entries, records, msiOptsFrom(res.Sources, res.Coverage.Conclusive && !res.Partial))
	summarizeMsi(&res)
	res.Limits = msiLimits(&res)
	return finish()
}

// msiCoverage resume as fontes: a análise só é conclusiva quando todas
// responderam por inteiro.
func msiCoverage(sources []MsiSourceStatus) MsiCoverage {
	c := MsiCoverage{Total: len(sources)}
	for _, s := range sources {
		if s.complete() {
			c.OK++
		} else {
			msg := s.Name + ": coleta incompleta"
			if !s.OK {
				msg = s.Name + ": a fonte não respondeu"
			}
			if s.Error != "" {
				msg += " (" + s.Error + ")"
			}
			c.Notes = append(c.Notes, msg+".")
		}
		c.Notes = append(c.Notes, s.Notes...)
	}
	switch {
	case c.Total > 0 && c.OK == c.Total:
		c.Level, c.Conclusive = "complete", true
	case c.OK > 0:
		c.Level = "partial"
	default:
		c.Level = "none"
	}
	return c
}

// rawEntry é um item lido da pasta, antes da classificação.
type rawEntry struct {
	name   string
	path   string
	isDir  bool
	link   bool
	size   int64
	files  int64
	mod    int64
	unread bool
	note   string
}

// scanDir lê o primeiro nível da pasta e soma o conteúdo das subpastas.
func (a *MsiAudit) scanDir(ctx context.Context) ([]rawEntry, int, error) {
	list, err := os.ReadDir(a.dir)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return nil, 0, fmt.Errorf("o Windows negou a leitura de \"%s\" para o seu usuário", a.dir)
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil, 0, fmt.Errorf("a pasta \"%s\" não existe neste computador", a.dir)
		}
		return nil, 0, fmt.Errorf("não foi possível ler \"%s\": %v", a.dir, err)
	}
	var out []rawEntry
	unread := 0
	for _, de := range list {
		if ctx.Err() != nil {
			break
		}
		p := filepath.Join(a.dir, de.Name())
		a.current.Store(p)
		e := rawEntry{name: de.Name(), path: p}
		fi, err := os.Lstat(p)
		if err != nil {
			e.unread, e.note = true, "Não foi possível ler os dados do item: "+shortErr(err)
			unread++
			out = append(out, e)
			continue
		}
		e.mod = fi.ModTime().UnixMilli()
		switch {
		case isLinkLike(fi):
			e.link = true // links e junctions não são seguidos
		case fi.IsDir():
			e.isDir = true
			var bad int
			e.size, e.files, bad = a.dirSize(ctx, p)
			if bad > 0 {
				e.unread = true
				e.note = fmt.Sprintf("%d item(ns) dentro da pasta não puderam ser lidos; o tamanho mostrado é parcial.", bad)
				unread += bad
			}
		default:
			e.size, e.files = fi.Size(), 1
			a.files.Add(1)
			a.bytes.Add(e.size)
		}
		out = append(out, e)
	}
	return out, unread, nil
}

// dirSize soma os arquivos de uma pasta, sem seguir links nem junctions.
func (a *MsiAudit) dirSize(ctx context.Context, dir string) (size, files int64, bad int) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return filepath.SkipAll
		}
		if err != nil {
			bad++
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			bad++
			return nil
		}
		if isLinkLike(fi) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if fi.IsDir() {
			return nil
		}
		size += fi.Size()
		files++
		a.files.Add(1)
		a.bytes.Add(fi.Size())
		if files%256 == 0 {
			a.current.Store(p)
		}
		return nil
	})
	return
}

func shortErr(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// ---------- classificação ----------

func msiKind(e rawEntry) (kind, ext string) {
	if e.link {
		return "link", "(link)"
	}
	if e.isDir {
		switch {
		case strings.EqualFold(e.name, "$PatchCache$"):
			return "patchcache", "(pasta)"
		case reMsiGUIDName.MatchString(e.name):
			return "guiddir", "(pasta)"
		}
		return "dir", "(pasta)"
	}
	ext = strings.ToLower(filepath.Ext(e.name))
	switch ext {
	case ".msi":
		return "msi", ext
	case ".msp":
		return "msp", ext
	case ".mst":
		return "mst", ext
	}
	if ext == "" || reMsiSourceHash.MatchString(e.name) {
		ext = "(sem extensão)"
	}
	return "file", ext
}

func msiContextLabel(r MsiRecord) string {
	switch r.Context {
	case "machine":
		return "por computador"
	case "user-managed":
		return "do usuário " + r.UserSID + ", gerenciada"
	case "user-unmanaged":
		return "do usuário " + r.UserSID + ", não gerenciada"
	}
	return "do usuário " + r.UserSID
}

func msiSourceLabel(src string) string {
	if src == "api" {
		return "API do Windows Installer"
	}
	return "Registro"
}

func msiPatchStateLabel(s string) string {
	switch s {
	case "applied":
		return "aplicado"
	case "superseded":
		return "substituído"
	case "obsoleted":
		return "obsoleto"
	case "registered":
		return "registrado"
	}
	return "estado não informado"
}

// msiScopeKey identifica o mesmo produto (ou patch) nas duas fontes. O
// Registro não separa "gerenciada" de "não gerenciada", então a chave usa só
// computador ou usuário. Um patch vale pelo código dele: o mesmo arquivo
// serve a todos os produtos a que o patch se aplica.
func msiScopeKey(r MsiRecord) string {
	scope := "U:" + strings.ToUpper(r.UserSID)
	if r.Context == "machine" {
		scope = "M"
	}
	return r.Kind + "|" + strings.ToUpper(r.Code) + "|" + scope
}

// msiClassifyOpts diz o quanto cada fonte conseguiu ler.
type msiClassifyOpts struct {
	conclusive  bool   // todas as fontes completas e a pasta lida por inteiro
	apiProducts bool   // a API listou todos os produtos ao alcance dela
	apiPatches  bool   // a API listou todos os patches ao alcance dela
	apiAllUsers bool   // a API leu também as instalações de outros usuários
	regComplete bool   // o Registro foi lido por inteiro
	currentSid  string // usuário atual
}

func msiOptsFrom(sources []MsiSourceStatus, conclusive bool) msiClassifyOpts {
	o := msiClassifyOpts{conclusive: conclusive, currentSid: currentUserSID()}
	for _, s := range sources {
		switch s.ID {
		case "api-products":
			o.apiProducts, o.apiAllUsers = s.complete(), s.AllUsers
		case "api-patches":
			o.apiPatches = s.complete()
		case "registry":
			o.regComplete = s.complete()
		}
	}
	return o
}

// classifyMsi cruza os itens da pasta com o inventário. Só com a coleta
// completa (o.conclusive) um item sem referência pode ser "possível órfão";
// caso contrário ele fica "indeterminado".
func classifyMsi(dir string, entries []rawEntry, records []MsiRecord, o msiClassifyOpts) []MsiEntry {
	conclusive := o.conclusive
	// nomes dos produtos (para rotular patches e pastas {GUID})
	type prodInfo struct{ name, publisher, version string }
	prods := map[string]prodInfo{}
	for _, r := range records {
		if r.Kind != "product" {
			continue
		}
		k := strings.ToUpper(r.Code)
		if p, ok := prods[k]; !ok || (p.name == "" && r.Name != "") {
			prods[k] = prodInfo{r.Name, r.Publisher, r.Version}
		}
	}
	patchCodes := map[string]string{} // código do patch -> produto
	for _, r := range records {
		if r.Kind == "patch" {
			patchCodes[strings.ToUpper(r.Code)] = strings.ToUpper(r.ProductCode)
		}
	}
	// referências por arquivo
	type ref struct {
		rec  MsiRecord
		what string // package | transform
	}
	refs := map[string][]ref{}
	for _, r := range records {
		if r.LocalPackage != "" {
			refs[msiKey(r.LocalPackage)] = append(refs[msiKey(r.LocalPackage)], ref{r, "package"})
		}
		for _, t := range r.Transforms {
			k := msiKey(msiTransformPath(dir, r.Code, t))
			refs[k] = append(refs[k], ref{r, "transform"})
		}
	}
	// Conflitos: cada referência de uma fonte é procurada na outra. Se a
	// outra fonte podia ver aquele produto ou patch (coleta completa e escopo
	// ao alcance dela) e não aponta o mesmo arquivo, as fontes discordam.
	files := map[string]map[string]map[string]bool{"api": {}, "registry": {}} // fonte -> chave -> arquivos
	for _, r := range records {
		if r.LocalPackage == "" {
			continue
		}
		k := msiScopeKey(r)
		if files[r.Source][k] == nil {
			files[r.Source][k] = map[string]bool{}
		}
		files[r.Source][k][msiKey(r.LocalPackage)] = true
	}
	canSee := func(source string, r MsiRecord) bool {
		if source == "registry" {
			return o.regComplete
		}
		if (r.Kind == "product" && !o.apiProducts) || (r.Kind == "patch" && !o.apiPatches) {
			return false
		}
		return r.Context == "machine" || o.apiAllUsers || strings.EqualFold(r.UserSID, o.currentSid)
	}
	conflict := map[string]string{} // arquivo -> explicação
	for _, r := range records {
		if r.LocalPackage == "" || (r.Source != "api" && r.Source != "registry") {
			continue
		}
		other := "registry"
		if r.Source == "registry" {
			other = "api"
		}
		if !canSee(other, r) {
			continue
		}
		k, f := msiScopeKey(r), msiKey(r.LocalPackage)
		theirs := files[other][k]
		if theirs[f] {
			continue
		}
		what := map[string]string{"product": "o produto", "patch": "o patch"}[r.Kind]
		if len(theirs) == 0 {
			conflict[f] = fmt.Sprintf("%s liga este arquivo a %s %s, mas %s não tem essa referência.", msiSourceLabel(r.Source), what, r.Code, msiSourceLabel(other))
			continue
		}
		var list []string
		for t := range theirs {
			list = append(list, t)
		}
		sort.Strings(list)
		msg := fmt.Sprintf("As fontes discordam sobre o arquivo d%s %s: %s aponta \"%s\" e %s aponta \"%s\".", what, r.Code, msiSourceLabel(r.Source), r.LocalPackage, msiSourceLabel(other), strings.Join(list, "\", \""))
		conflict[f] = msg
		for _, t := range list {
			if conflict[t] == "" {
				conflict[t] = msg
			}
		}
	}

	refOf := func(r MsiRecord) MsiRef {
		out := MsiRef{Code: r.Code, Name: r.Name, Publisher: r.Publisher, Version: r.Version, Context: r.Context, UserSID: r.UserSID}
		if r.Kind == "patch" {
			out.Patch, out.State, out.Code = r.Code, r.State, r.ProductCode
			p := prods[strings.ToUpper(r.ProductCode)]
			out.Name, out.Publisher, out.Version = p.name, p.publisher, p.version
			if out.Name == "" {
				out.Name = r.Name
			}
		}
		return out
	}
	evidenceOf := func(rf ref) string {
		r := rf.rec
		switch {
		case rf.what == "transform":
			return fmt.Sprintf("Transformação (Transforms) do produto %s, instalação %s. Fonte: %s.", r.Code, msiContextLabel(r), msiSourceLabel(r.Source))
		case r.Kind == "patch":
			target := r.ProductCode
			if target == "" {
				target = "nenhum produto"
			}
			return fmt.Sprintf("LocalPackage do patch %s (%s), aplicado a %s, instalação %s. Fonte: %s.", r.Code, msiPatchStateLabel(r.State), target, msiContextLabel(r), msiSourceLabel(r.Source))
		}
		return fmt.Sprintf("LocalPackage do produto %s, instalação %s. Fonte: %s.", r.Code, msiContextLabel(r), msiSourceLabel(r.Source))
	}
	// preenche produtos e evidências sem repetir
	fill := func(e *MsiEntry, list []ref) {
		seenP, seenE := map[string]bool{}, map[string]bool{}
		for _, rf := range list {
			ev := evidenceOf(rf)
			if !seenE[ev] {
				seenE[ev] = true
				e.Evidence = append(e.Evidence, ev)
			}
			p := refOf(rf.rec)
			k := strings.ToUpper(p.Code) + "|" + strings.ToUpper(p.Patch) + "|" + strings.ToUpper(p.UserSID)
			if seenP[k] || (p.Code == "" && p.Name == "") {
				continue
			}
			seenP[k] = true
			e.Products = append(e.Products, p)
		}
		sort.SliceStable(e.Products, func(i, j int) bool { return e.Products[i].Name < e.Products[j].Name })
		for _, p := range e.Products {
			if p.Name != "" {
				e.Product, e.Publisher, e.Version = p.Name, p.Publisher, p.Version
				break
			}
		}
		if e.Product == "" && len(e.Products) > 0 {
			e.Product = e.Products[0].Code
		}
	}
	noRef := func(e *MsiEntry, what string) {
		if conclusive {
			e.Class = MsiOrphan
			e.Reason = "Nenhuma referência a " + what + " foi encontrada no inventário, e a coleta foi completa. Isso não quer dizer que possa ser apagado: o Raio-X não apaga nada desta pasta."
			return
		}
		e.Class = MsiUnknown
		e.Reason = "Nenhuma referência a " + what + " foi encontrada, mas a coleta do inventário não foi completa. Não dá para concluir nada."
	}

	list2recs := func(list []ref) []MsiRecord {
		out := make([]MsiRecord, 0, len(list))
		for _, rf := range list {
			out = append(out, rf.rec)
		}
		return out
	}

	seen := map[string]bool{}
	var out []MsiEntry
	for _, re := range entries {
		kind, ext := msiKind(re)
		e := MsiEntry{ID: newID(), Name: re.name, Ext: ext, Kind: kind, Path: re.path, IsDir: re.isDir, Size: re.size, Files: re.files, ModTime: re.mod, Unread: re.unread}
		seen[msiKey(re.path)] = true
		list := refs[msiKey(re.path)]
		switch {
		case kind == "patchcache":
			e.Class = MsiProtected
			e.Reason = "Pasta reservada do Windows Installer: guarda as versões originais dos arquivos trocados por atualizações, para poder desinstalá-las."
			e.Evidence = []string{"Nome reservado pelo Windows Installer ($PatchCache$)."}
		case kind == "link":
			e.Class = MsiUnknown
			e.Reason = "É um link ou uma junction. O Raio-X não segue links nesta pasta, então o conteúdo não foi analisado."
		case re.unread && !re.isDir:
			e.Class = MsiUnknown
			e.Reason = "O arquivo não pôde ser analisado. " + re.note
		case conflict[msiKey(re.path)] != "":
			e.Class = MsiConflict
			e.Reason = conflict[msiKey(re.path)]
			fill(&e, list)
		case len(list) > 0:
			e.Class = MsiLinked
			fill(&e, list)
			e.Reason = "O Windows Installer registra este arquivo como o pacote em cache de " + msiProductsText(e.Products) + "."
		case kind == "guiddir" || reMsiSourceHash.MatchString(re.name):
			code := strings.ToUpper(re.name)
			if m := reMsiSourceHash.FindStringSubmatch(re.name); m != nil {
				code = strings.ToUpper(m[1])
			}
			if p, ok := prods[code]; ok {
				e.Class = MsiLinked
				e.Product, e.Publisher, e.Version = p.name, p.publisher, p.version
				e.Products = []MsiRef{{Code: code, Name: p.name, Publisher: p.publisher, Version: p.version}}
				if e.Product == "" {
					e.Product = code
				}
				e.Evidence = []string{"O nome traz o código do produto " + code + ", que está no inventário do Windows Installer."}
				e.Reason = "Dados (ícones, transformações ou conferência de origem) do produto instalado " + code + "."
			} else if target, ok := patchCodes[code]; ok {
				p := prods[target]
				e.Class = MsiLinked
				e.Product, e.Publisher, e.Version = p.name, p.publisher, p.version
				e.Products = []MsiRef{{Code: target, Name: p.name, Publisher: p.publisher, Version: p.version, Patch: code}}
				if e.Product == "" {
					e.Product = target
				}
				e.Evidence = []string{"O nome traz o código do patch " + code + ", que está no inventário do Windows Installer."}
				e.Reason = "Dados do patch registrado " + code + "."
			} else {
				noRef(&e, "um produto ou patch com o código "+code)
			}
		case kind == "msi" || kind == "msp" || kind == "mst":
			noRef(&e, "este arquivo")
		default:
			e.Class = MsiUnknown
			e.Reason = "Este tipo de item não é registrado no inventário de produtos e patches. Não há como ligá-lo a um produto, nem como dizer que está sobrando."
		}
		if re.isDir && re.unread && re.note != "" {
			e.Reason += " " + re.note
		}
		e.Label = msiClassLabel(e.Class)
		out = append(out, e)
	}

	// referências ausentes: registradas, mas o arquivo não existe
	var keys []string
	for k := range refs {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		list := refs[k]
		path := list[0].rec.LocalPackage
		if list[0].what == "transform" {
			continue // transformações relativas podem estar embutidas no pacote
		}
		if _, err := os.Lstat(path); err == nil || !errors.Is(err, fs.ErrNotExist) {
			continue // existe (fora da pasta analisada) ou não deu para conferir
		}
		e := MsiEntry{ID: newID(), Class: MsiMissing, Name: filepath.Base(path), Ext: strings.ToLower(filepath.Ext(path)), Kind: strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."), Path: path}
		fill(&e, list)
		e.Reason = "O Windows Installer registra este arquivo para " + msiProductsText(e.Products) + ", mas ele não existe no disco. Reparar, atualizar ou desinstalar esse programa pode falhar."
		if msiAllReplaced(list2recs(list)) {
			e.Reason = "O Windows Installer registra este arquivo para " + msiProductsText(e.Products) + ", mas ele não existe no disco. O patch já foi substituído por um mais novo; é comum o arquivo antigo ser removido, e isso normalmente não causa problema."
		}
		e.Label = msiClassLabel(e.Class)
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out
}

// msiAllReplaced diz se todas as referências são de patches já substituídos
// ou obsoletos (a falta do arquivo deles costuma ser normal).
func msiAllReplaced(recs []MsiRecord) bool {
	if len(recs) == 0 {
		return false
	}
	for _, r := range recs {
		if r.Kind != "patch" || (r.State != "superseded" && r.State != "obsoleted") {
			return false
		}
	}
	return true
}

// msiProductsText descreve os produtos de um item ("X" ou "X e mais 2").
func msiProductsText(list []MsiRef) string {
	if len(list) == 0 {
		return "um produto sem nome registrado"
	}
	name := list[0].Name
	if name == "" {
		name = list[0].Code
	}
	if list[0].Patch != "" {
		name = "uma atualização de " + name
	}
	if len(list) > 1 {
		return fmt.Sprintf("%s e mais %d", name, len(list)-1)
	}
	return name
}

// summarizeMsi calcula indicadores e gráficos. Cada item entra uma vez só nos
// totais, mesmo quando serve a vários produtos.
func summarizeMsi(res *MsiAuditResult) {
	t := MsiTotals{}
	classes := map[string]*MsiStat{}
	exts := map[string]*MsiStat{}
	type use struct {
		MsiProductUse
		share float64
	}
	uses := map[string]*use{}
	for _, e := range res.Entries {
		c := classes[e.Class]
		if c == nil {
			c = &MsiStat{Key: e.Class, Label: msiClassLabel(e.Class)}
			classes[e.Class] = c
		}
		c.Count++
		if e.Class == MsiMissing {
			t.Missing++
			continue // não ocupa espaço
		}
		c.Bytes += e.Size
		t.Bytes += e.Size
		t.Files += e.Files
		t.Items++
		switch e.Class {
		case MsiLinked:
			t.LinkedBytes += e.Size
		case MsiOrphan:
			t.OrphanBytes += e.Size
		case MsiUnknown:
			t.UnknownBytes += e.Size
		case MsiProtected:
			t.ProtectedBytes += e.Size
		case MsiConflict:
			t.ConflictBytes += e.Size
		}
		x := exts[e.Ext]
		if x == nil {
			x = &MsiStat{Key: e.Ext, Label: e.Ext}
			exts[e.Ext] = x
		}
		x.Bytes += e.Size
		x.Count++
		// espaço por produto: o arquivo é dividido entre os produtos que o usam
		names := map[string]MsiRef{}
		for _, p := range e.Products {
			n := p.Name
			if n == "" {
				n = p.Code
			}
			if n != "" {
				if _, ok := names[n]; !ok {
					names[n] = p
				}
			}
		}
		for n, p := range names {
			u := uses[n]
			if u == nil {
				u = &use{MsiProductUse: MsiProductUse{Name: n, Publisher: p.Publisher}}
				uses[n] = u
			}
			u.share += float64(e.Size) / float64(len(names))
			u.Files++
		}
	}
	res.Totals = t
	for _, c := range MsiClassLabels {
		if s := classes[c.Key]; s != nil {
			res.ByClass = append(res.ByClass, *s)
		}
	}
	for _, x := range exts {
		res.ByExt = append(res.ByExt, *x)
	}
	sort.Slice(res.ByExt, func(i, j int) bool {
		if res.ByExt[i].Bytes != res.ByExt[j].Bytes {
			return res.ByExt[i].Bytes > res.ByExt[j].Bytes
		}
		return res.ByExt[i].Key < res.ByExt[j].Key
	})
	for _, u := range uses {
		u.Bytes = int64(u.share + 0.5)
		res.Products = append(res.Products, u.MsiProductUse)
	}
	sort.Slice(res.Products, func(i, j int) bool {
		if res.Products[i].Bytes != res.Products[j].Bytes {
			return res.Products[i].Bytes > res.Products[j].Bytes
		}
		return res.Products[i].Name < res.Products[j].Name
	})
	for _, e := range res.Entries {
		if e.Class != MsiMissing && !e.IsDir && len(res.TopFiles) < 10 {
			res.TopFiles = append(res.TopFiles, e) // Entries já vem do maior para o menor
		}
	}
}

// msiLimits lista, em linguagem simples, o que esta análise não conseguiu ver.
func msiLimits(res *MsiAuditResult) []string {
	var out []string
	if !res.Elevated {
		out = append(out, "O Raio-X roda sem administrador. A pasta do cache e o Registro do Windows Installer podem ser lidos assim; o que o Windows negar aparece como \"não pôde ser analisado\".")
	}
	if res.Unread > 0 {
		out = append(out, fmt.Sprintf("%d item(ns) não puderam ser lidos; os tamanhos podem estar menores que o real.", res.Unread))
	}
	if !res.Coverage.Conclusive {
		out = append(out, "A coleta do inventário não foi completa: nenhum arquivo foi classificado como \"possível órfão\", e os itens sem referência aparecem como \"indeterminado\".")
	}
	out = append(out, "Uma referência não encontrada não prova que o arquivo sobra: instaladores podem guardar dados que estas fontes não mostram.")
	return out
}
