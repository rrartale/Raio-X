package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/text/unicode/norm"
)

// ---------- registro das desinstalações ----------

// UninstallRecord guarda o que se sabia do programa antes de abrir o
// desinstalador; é a base da busca por sobras depois.
type UninstallRecord struct {
	ID        string `json:"id"`
	AppID     string `json:"appId"`
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Version   string `json:"version"`
	Kind      string `json:"kind"`
	Location  string `json:"location"`
	UninstDir string `json:"uninstDir"`
	Family    string `json:"family"`
	At        int64  `json:"at"`
	// preenchidos na consulta
	StillInstalled bool `json:"stillInstalled"`
}

// UninstallLog persiste as desinstalações recentes em um arquivo JSON.
type UninstallLog struct {
	path string
	mu   sync.Mutex
}

// NewUninstallLog abre o registro de desinstalações.
func NewUninstallLog(path string) *UninstallLog { return &UninstallLog{path: path} }

const maxUninstallRecords = 30

func (l *UninstallLog) load() []UninstallRecord {
	b, err := os.ReadFile(l.path)
	if err != nil {
		return nil
	}
	var recs []UninstallRecord
	_ = json.Unmarshal(b, &recs)
	return recs
}

func (l *UninstallLog) save(recs []UninstallRecord) error {
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(recs, "", "  ")
	tmp := l.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, l.path)
}

// Add grava uma desinstalação iniciada.
func (l *UninstallLog) Add(a InstalledApp) (UninstallRecord, error) {
	r := UninstallRecord{ID: newID(), AppID: a.ID, Name: a.Name, Publisher: a.Publisher, Version: a.Version, Kind: a.Kind,
		Location: a.Location, UninstDir: a.uninstDir, Family: a.family, At: time.Now().UnixMilli()}
	return r, l.AddRecord(r)
}

// AddRecord grava um registro pronto (busca manual de sobras).
func (l *UninstallLog) AddRecord(r UninstallRecord) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	recs := l.load()
	same := func(o UninstallRecord) bool {
		if r.Kind == "manual" {
			return o.Kind == "manual" && strings.EqualFold(o.Name, r.Name) && strings.EqualFold(o.Location, r.Location)
		}
		return o.AppID == r.AppID
	}
	// a mesma desinstalação (ou busca) repetida substitui a anterior
	out := []UninstallRecord{r}
	for _, o := range recs {
		if !same(o) && len(out) < maxUninstallRecords {
			out = append(out, o)
		}
	}
	return l.save(out)
}

// ManualRecord monta a busca de sobras de um programa que já não está na lista
// (removido antes do Raio-X, ou cuja entrada sumiu), pelo nome e/ou pela pasta
// dele. Recusa nomes genéricos demais e programas que ainda estão instalados.
func (g *Guard) ManualRecord(name, folder string, installed []InstalledApp) (UninstallRecord, error) {
	name, folder = strings.TrimSpace(name), strings.TrimSpace(folder)
	if folder != "" {
		n, err := NormalizePath(folder)
		if err != nil || !filepath.IsAbs(n) {
			return UninstallRecord{}, errors.New("a pasta informada não é válida")
		}
		if g.genericPath(n) != "" || g.checkForbidden(n) != nil {
			return UninstallRecord{}, errors.New("essa pasta é genérica demais para ser de um só programa (" + n + "); escolha a pasta do próprio programa")
		}
		for _, r := range leftoverRootsFn() {
			if r.path != "" && samePath(r.path, n) {
				return UninstallRecord{}, errors.New("essa é uma pasta de dados geral (" + n + "), não a de um programa; escolha a subpasta do programa")
			}
		}
		folder = n
		if name == "" {
			name = filepath.Base(n)
		}
	}
	if name == "" {
		return UninstallRecord{}, errors.New("informe o nome do programa ou escolha a pasta dele")
	}
	keys := productKeys(name, "", folder, "", "")
	if len(keys) == 0 {
		return UninstallRecord{}, errors.New("“" + name + "” é curto ou comum demais para identificar um programa; use pelo menos 4 letras, de preferência o nome da pasta dele")
	}
	for _, a := range installed {
		if !appPresent(a) {
			continue
		}
		own := map[string]bool{}
		for _, k := range productKeys(a.Name, a.Publisher, "", "", a.family) {
			own[k] = true
		}
		hit := false
		for _, k := range keys {
			hit = hit || own[k]
		}
		if folder != "" && a.Location != "" && !IsDriveRoot(a.Location) && (IsWithin(folder, a.Location, true) || IsWithin(a.Location, folder, true)) {
			hit = true
		}
		if hit {
			return UninstallRecord{}, errors.New(a.Name + " ainda está instalado; desinstale-o pela lista de programas e depois procure as sobras na lista de desinstalações")
		}
	}
	id := newID()
	return UninstallRecord{ID: id, AppID: "manual|" + id, Name: name, Kind: "manual", Location: folder}, nil
}

// Reset regrava a lista como estava (desfaz um Add que não deu certo, sem
// perder o registro anterior do mesmo programa).
func (l *UninstallLog) Reset(recs []UninstallRecord) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.save(recs)
}

// ByApp devolve o registro mais recente de um programa.
func (l *UninstallLog) ByApp(appID string) (UninstallRecord, bool) {
	for _, r := range l.List() {
		if r.AppID == appID {
			return r, true
		}
	}
	return UninstallRecord{}, false
}

// List devolve as desinstalações, da mais recente para a mais antiga.
func (l *UninstallLog) List() []UninstallRecord {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.load()
}

// Get devolve uma desinstalação.
func (l *UninstallLog) Get(id string) (UninstallRecord, bool) {
	for _, r := range l.List() {
		if r.ID == id {
			return r, true
		}
	}
	return UninstallRecord{}, false
}

// appPresent diz se o programa listado ainda está de fato no disco: uma
// entrada cujo desinstalador sumiu é só uma sobra no registro.
func appPresent(a InstalledApp) bool {
	if a.Kind != "win32" || a.uninstDir == "" {
		return true
	}
	fi, err := os.Stat(a.uninstDir)
	return err == nil && fi.IsDir()
}

// StillRegistered diz se o programa ainda aparece no registro (programas
// tradicionais). Para apps da Store, use a lista atual de programas.
func (r UninstallRecord) StillRegistered() (bool, bool) {
	tag, sub, ok := strings.Cut(r.AppID, "|")
	if !ok || tag == "appx" {
		return false, false
	}
	for _, ur := range uninstallRoots {
		if ur.tag == tag {
			k, err := registry.OpenKey(ur.root, uninstallPath+`\`+sub, registry.READ|ur.access)
			if err != nil {
				return false, true
			}
			defer k.Close()
			// chave que sobrou sem nome não conta como programa instalado
			if regString(k, "DisplayName") == "" || regString(k, "UninstallString") == "" {
				return false, true
			}
			if _, _, err := splitCommandLine(regString(k, "UninstallString")); err != nil {
				return false, true
			}
			return true, true
		}
	}
	return false, true
}

// Remove apaga uma desinstalação da lista.
func (l *UninstallLog) Remove(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	recs := l.load()
	out := recs[:0]
	for _, r := range recs {
		if r.ID != id {
			out = append(out, r)
		}
	}
	return l.save(out)
}

// ---------- busca de sobras ----------

// Leftover é um item que ficou para trás depois da desinstalação.
type Leftover struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // folder | file | regkey
	Path string `json:"path"`
	Size int64  `json:"size"`
	// Files: arquivos da pasta; para chaves, quantidade de valores e subchaves
	Files      int64  `json:"files"`
	Confidence string `json:"confidence"` // alta | media
	Reason     string `json:"reason"`
	Removable  bool   `json:"removable"`
	Note       string `json:"note"`
	Sent       bool   `json:"sent"`

	fid     FileID
	modDir  int64
	lastMod int64
	root    registry.Key
	sub     string
}

// LeftoverScan é o resultado guardado de uma busca (os itens só podem ser
// removidos a partir dele, nunca por caminhos vindos da interface).
type LeftoverScan struct {
	LeftoverView

	mu   sync.Mutex
	byID map[string]*Leftover
	g    *Guard
}

// pastas onde os programas deixam dados por usuário (removíveis) e
// pastas do sistema (só com administrador: apenas listadas)
type leftoverRoot struct {
	path      string
	user      bool // dentro do perfil: pode ir para a Lixeira
	shortcuts bool // procura atalhos (.lnk) em vez de pastas
}

// leftoverRootsFn pode ser trocada nos testes.
var leftoverRootsFn = leftoverRoots

func leftoverRoots() []leftoverRoot {
	kf := func(id *windows.KNOWNFOLDERID) string {
		p, err := windows.KnownFolderPath(id, 0)
		if err != nil {
			return ""
		}
		return filepath.Clean(p)
	}
	return []leftoverRoot{
		{kf(windows.FOLDERID_RoamingAppData), true, false},
		{kf(windows.FOLDERID_LocalAppData), true, false},
		{kf(windows.FOLDERID_LocalAppDataLow), true, false},
		{kf(windows.FOLDERID_UserProgramFiles), true, false},
		{kf(windows.FOLDERID_Programs), true, false},
		{kf(windows.FOLDERID_Programs), true, true},
		{kf(windows.FOLDERID_Desktop), true, true},
		{kf(windows.FOLDERID_ProgramFiles), false, false},
		{kf(windows.FOLDERID_ProgramFilesX86), false, false},
		{kf(windows.FOLDERID_ProgramData), false, false},
		{kf(windows.FOLDERID_CommonPrograms), false, false},
		{kf(windows.FOLDERID_CommonPrograms), false, true},
		{kf(windows.FOLDERID_PublicDesktop), false, true},
	}
}

// nomes genéricos demais para identificar um programa
var genericNames = map[string]bool{}

func init() {
	for _, s := range []string{"microsoft", "windows", "update", "updater", "updates", "common", "commonfiles", "data", "cache", "caches", "app", "apps",
		"application", "applications", "program", "programs", "programfiles", "software", "tools", "tool", "setup", "install", "installer",
		"uninstall", "launcher", "helper", "service", "services", "runtime", "driver", "drivers", "system", "user", "users", "config",
		"settings", "temp", "tmp", "logs", "log", "default", "packages", "package", "plugins", "plugin", "bin", "lib", "shared", "public",
		"documents", "desktop", "startup", "accessories", "administrativetools", "maintenance", "systemtools", "crashdumps", "connecteddevicesplatform",
		"comms", "credentials", "crypto", "vault", "virtualstore", "microsoftedge", "onedrive", "windowsapps", "google", "mozilla", "intel", "nvidia",
		"nvidiacorporation", "amd", "realtek", "dell", "hp", "lenovo", "asus", "apple", "adobe", "oracle", "java", "python", "node", "nodejs", "git",
		"client", "server", "desktopapp", "free", "pro", "professional", "home", "edition", "x64", "x86", "64bit", "32bit", "beta", "preview",
		"code", "studio", "editor", "office", "player", "viewer", "manager", "browser", "chat", "mail", "music", "video", "photos", "camera", "notes",
		"terminal", "console", "sync", "drive", "cloud", "backup", "vpn", "remote", "agent", "assistant", "monitor", "center", "centre", "hub", "suite",
		"store", "web", "online", "local", "roaming", "locallow", "appdata", "profile", "news", "games", "game", "media", "reader", "scanner", "share"} {
		genericNames[s] = true
	}
}

var (
	reParens  = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
	reVersion = regexp.MustCompile(`(?i)\bv?\d+(\.\d+)+[a-z0-9.-]*\b`)
	reArch    = regexp.MustCompile(`(?i)\b(x64|x86|amd64|arm64|64[- ]?bits?|32[- ]?bits?|win64|win32)\b`)
	reCorp    = regexp.MustCompile(`(?i)[,.]?\s*\b(inc|ltd|ltda|llc|corp|corporation|co|company|gmbh|ag|s\.?a|s\.?a\.?s|limited|plc|pty|bv|oy|ab|srl|eireli|me)\b\.?`)
)

// nameKey normaliza um nome: sem acentos, minúsculas, só letras e números.
func nameKey(s string) string {
	s = norm.NFD.String(s)
	var b strings.Builder
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func cleanProductName(s string) string {
	s = reParens.ReplaceAllString(s, " ")
	s = reVersion.ReplaceAllString(s, " ")
	s = reArch.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

// publisherKeys devolve o nome do editor normalizado e a primeira palavra dele
// ("Citrix Systems, Inc." → citrixsystems e citrix), que costuma nomear pastas.
func publisherKeys(p string) map[string]bool {
	out := map[string]bool{}
	if k := publisherKey(p); usableKey(k) {
		out[k] = true
	}
	if w := strings.Fields(reCorp.ReplaceAllString(p, " ")); len(w) > 1 {
		if k := nameKey(w[0]); usableKey(k) {
			out[k] = true
		}
	}
	return out
}

func publisherKey(p string) string {
	return nameKey(reCorp.ReplaceAllString(p, " "))
}

func usableKey(k string) bool { return len(k) >= 4 && !genericNames[k] }

// productKeys devolve os nomes (normalizados) que identificam o programa.
func productKeys(name, publisher, location, uninstDir, family string) []string {
	set := map[string]bool{}
	add := func(s string) {
		if k := nameKey(s); usableKey(k) {
			set[k] = true
		}
	}
	clean := cleanProductName(name)
	add(clean)
	pub := strings.Fields(reCorp.ReplaceAllString(publisher, " "))
	words := strings.Fields(clean)
	// "Mozilla Firefox" → "Firefox" quando o nome começa pelo editor
	if len(pub) > 0 && len(words) > 1 && strings.EqualFold(words[0], pub[0]) {
		// nome derivado só vale se for distintivo o bastante
		if k := nameKey(strings.Join(words[1:], " ")); len(k) >= 6 && usableKey(k) {
			set[k] = true
		}
	}
	for _, p := range []string{location, uninstDir} {
		if p != "" && !IsDriveRoot(p) {
			add(filepath.Base(p))
		}
	}
	if family != "" {
		set[strings.ToLower(family)] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ScanLeftovers procura sobras de um programa desinstalado. Somente leitura.
// installed é a lista atual de programas (para não apontar como sobra algo
// que pertence a outro programa ainda instalado).
func ScanLeftovers(ctx context.Context, g *Guard, rec UninstallRecord, installed []InstalledApp) *LeftoverScan {
	start := time.Now()
	s := &LeftoverScan{LeftoverView: LeftoverView{ID: newID(), Record: rec}, byID: map[string]*Leftover{}, g: g}
	pubKeys := publisherKeys(rec.Publisher)

	// o que ainda está instalado
	var otherLocs []string
	otherKeys := map[string]bool{}
	for _, a := range installed {
		if (a.ID == rec.AppID && appPresent(a)) || (a.Kind == "store" && rec.Family != "" && a.family == rec.Family) {
			s.StillInstalled = true
			continue
		}
		if a.ID == rec.AppID {
			continue // entrada órfã do próprio programa: é uma sobra, não outro programa
		}
		for _, p := range []string{a.Location, a.uninstDir} {
			if p != "" && !IsDriveRoot(p) {
				otherLocs = append(otherLocs, p)
			}
		}
		for _, k := range productKeys(a.Name, a.Publisher, "", "", a.family) {
			otherKeys[k] = true
		}
		// a pasta/chave do editor continua em uso por outro programa dele
		for pk := range publisherKeys(a.Publisher) {
			otherKeys[pk] = true
		}
	}
	belongsToOther := func(p string) bool {
		for _, o := range otherLocs {
			if IsWithin(p, o, true) || IsWithin(o, p, true) {
				return true
			}
		}
		return false
	}
	// Pastas de instalação compartilhadas (vários produtos do mesmo editor, apps
	// web do Chrome) ou que são a pasta do próprio editor não identificam o
	// programa: não entram na busca.
	usableDir := func(p string) string {
		if p == "" || IsDriveRoot(p) || belongsToOther(p) || g.genericPath(p) != "" {
			return ""
		}
		if b := nameKey(filepath.Base(p)); pubKeys[b] || otherKeys[b] || !usableKey(b) {
			return ""
		}
		return p
	}
	rec.Location, rec.UninstDir = usableDir(rec.Location), usableDir(rec.UninstDir)
	var keys []string
	for _, k := range productKeys(rec.Name, rec.Publisher, rec.Location, rec.UninstDir, rec.Family) {
		if !pubKeys[k] {
			keys = append(keys, k)
		}
	}
	s.Keys = keys
	matches := func(dirName string) (string, bool) {
		k := nameKey(dirName)
		for _, key := range keys {
			if k == key {
				if otherKeys[k] {
					return "", false // outro programa instalado usa o mesmo nome
				}
				return "O nome da pasta corresponde ao programa (" + dirName + ")", true
			}
		}
		return "", false
	}
	seen := map[string]bool{}
	add := func(it Leftover) {
		lk := strings.ToLower(it.Kind + "|" + it.Path)
		if seen[lk] {
			return
		}
		seen[lk] = true
		it.ID = newID()
		s.Items = append(s.Items, it)
	}
	addFolder := func(p, reason, conf string, user bool) {
		if ctx.Err() != nil || belongsToOther(p) {
			return
		}
		fi, err := os.Lstat(p)
		if err != nil || isLinkLike(fi) {
			return
		}
		it := Leftover{Kind: "folder", Path: p, Confidence: conf, Reason: reason}
		if !fi.IsDir() {
			it.Kind = "file"
			it.Size, it.Files = fi.Size(), 1
			it.lastMod = fi.ModTime().UnixMilli()
		} else {
			var last int64
			it.Size, it.Files, last = folderStats(ctx, p)
			if fi.ModTime().UnixMilli() > last {
				last = fi.ModTime().UnixMilli()
			}
			it.lastMod = last
		}
		it.modDir = fi.ModTime().UnixNano()
		if fid, err := fileIdentity(p); err == nil {
			it.fid = fid
		}
		it.Removable, it.Note = s.removableFile(p, user)
		// alterado depois da desinstalação: provavelmente em uso por outro programa
		if it.Removable && rec.At > 0 && it.lastMod > rec.At+60_000 {
			it.Removable = false
			it.Note = "Tem arquivos alterados depois da desinstalação (" + time.UnixMilli(it.lastMod).Format("02/01/2006 15:04") + "); provavelmente outro programa usa esta pasta. Preservada por segurança."
		}
		add(it)
	}

	// 1) a pasta de instalação e a do desinstalador, se ainda existirem
	for _, p := range []string{rec.Location, rec.UninstDir} {
		if p == "" || IsDriveRoot(p) || g.genericFolder(p) != "" {
			continue
		}
		reason := "Pasta de instalação do programa, que continua no disco"
		if rec.Kind == "manual" {
			reason = "Pasta indicada por você na busca"
		}
		addFolder(p, reason, "alta", IsWithin(g.profile, p, false))
	}

	// 2) pastas com o nome do programa (ou Editor\Programa) nas pastas de dados
	for _, r := range leftoverRootsFn() {
		if r.path == "" || ctx.Err() != nil {
			continue
		}
		entries, err := os.ReadDir(r.path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			full := filepath.Join(r.path, name)
			if r.shortcuts {
				if e.IsDir() || !strings.EqualFold(filepath.Ext(name), ".lnk") {
					continue
				}
				if reason, conf, ok := shortcutMatches(full, keys, otherKeys, rec); ok {
					addFolder(full, reason, conf, r.user)
				}
				continue
			}
			if !e.IsDir() {
				continue
			}
			if reason, ok := matches(name); ok {
				addFolder(full, reason, "media", r.user)
				continue
			}
			// pasta do editor: procura o programa um nível abaixo
			if pubKeys[nameKey(name)] {
				subs, err := os.ReadDir(full)
				if err != nil {
					continue
				}
				for _, se := range subs {
					if !se.IsDir() {
						continue
					}
					if reason, ok := matches(se.Name()); ok {
						addFolder(filepath.Join(full, se.Name()), reason+", dentro da pasta do editor", "media", r.user)
					}
				}
			}
		}
	}
	// pacote da Store: dados do app ficam em %LOCALAPPDATA%\Packages\<família>
	if rec.Family != "" {
		if la, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0); err == nil {
			addFolder(filepath.Join(la, "Packages", rec.Family), "Dados do app da Store (pasta do pacote)", "alta", true)
		}
	}

	// 3) registro
	s.scanRegistry(rec, keys, pubKeys, otherKeys)

	sort.SliceStable(s.Items, func(i, j int) bool {
		if s.Items[i].Removable != s.Items[j].Removable {
			return s.Items[i].Removable
		}
		if s.Items[i].Confidence != s.Items[j].Confidence {
			return s.Items[i].Confidence == "alta"
		}
		return s.Items[i].Size > s.Items[j].Size
	})
	for i := range s.Items {
		if s.StillInstalled {
			s.Items[i].Removable = false
			s.Items[i].Note = "O programa ainda está instalado; termine a desinstalação antes de remover as sobras."
		}
		s.byID[s.Items[i].ID] = &s.Items[i]
	}
	s.DurationMs = time.Since(start).Milliseconds()
	return s
}

// folderStats soma a pasta e acha a alteração mais recente (somente leitura).
func folderStats(ctx context.Context, root string) (size, files, last int64) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 || d.Type()&fs.ModeIrregular != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if fi, err := d.Info(); err == nil {
			if m := fi.ModTime().UnixMilli(); m > last {
				last = m
			}
			if !d.IsDir() {
				size += fi.Size()
				files++
			}
		}
		return nil
	})
	return
}

// removableFile diz se o item pode ir para a Lixeira pelo aplicativo.
func (s *LeftoverScan) removableFile(p string, user bool) (bool, string) {
	if !user || s.g.profile == "" || !IsWithin(s.g.profile, p, false) {
		return false, "Fica em uma pasta do sistema; remover exige administrador. Use \"Abrir no Explorador\" se quiser apagar manualmente."
	}
	if err := s.g.checkForbidden(p); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// shortcutMatches confere se um atalho aponta para o programa removido.
func shortcutMatches(lnk string, keys []string, otherKeys map[string]bool, rec UninstallRecord) (string, string, bool) {
	b, err := os.ReadFile(lnk)
	if err != nil || len(b) > 1<<20 {
		return "", "", false
	}
	content := strings.ToLower(string(b) + utf16ToString(b))
	for _, loc := range []string{rec.Location, rec.UninstDir} {
		if loc != "" && !IsDriveRoot(loc) && strings.Contains(content, strings.ToLower(loc)) {
			return "Atalho que aponta para a pasta do programa removido", "alta", true
		}
	}
	k := nameKey(strings.TrimSuffix(filepath.Base(lnk), filepath.Ext(lnk)))
	for _, key := range keys {
		if k == key && !otherKeys[k] {
			return "Atalho com o nome do programa", "media", true
		}
	}
	return "", "", false
}

func utf16ToString(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return windows.UTF16ToString(u)
}

type regRoot struct {
	key    registry.Key
	access uint32
	label  string
	user   bool
}

func (s *LeftoverScan) scanRegistry(rec UninstallRecord, keys []string, pubKeys, otherKeys map[string]bool) {
	roots := []regRoot{
		{registry.CURRENT_USER, 0, `HKCU`, true},
		{registry.LOCAL_MACHINE, registry.WOW64_64KEY, `HKLM`, false},
		{registry.LOCAL_MACHINE, registry.WOW64_32KEY, `HKLM (32 bits)`, false},
	}
	// a entrada do desinstalador que ficou para trás
	if tag, sub, ok := strings.Cut(rec.AppID, "|"); ok && tag != "appx" && !s.StillInstalled {
		for _, r := range uninstallRoots {
			if r.tag != tag {
				continue
			}
			if k, err := registry.OpenKey(r.root, uninstallPath+`\`+sub, registry.READ|r.access); err == nil {
				k.Close()
				s.addRegKey(regRoot{r.root, r.access, rootLabel(r), r.root == registry.CURRENT_USER}, uninstallPath+`\`+sub,
					"Entrada do programa na lista de desinstalação, que ficou para trás", "alta")
			}
		}
	}
	matchKey := func(name string) bool {
		k := nameKey(name)
		if otherKeys[k] {
			return false
		}
		for _, key := range keys {
			if k == key {
				return true
			}
		}
		return false
	}
	for _, r := range roots {
		k, err := registry.OpenKey(r.key, `SOFTWARE`, registry.READ|r.access)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			if strings.EqualFold(n, "Microsoft") || strings.EqualFold(n, "Classes") || strings.EqualFold(n, "Policies") || strings.EqualFold(n, "WOW6432Node") {
				continue
			}
			if matchKey(n) {
				s.addRegKey(r, `SOFTWARE\`+n, "Chave com o nome do programa", "media")
				continue
			}
			if pubKeys[nameKey(n)] {
				pk, err := registry.OpenKey(r.key, `SOFTWARE\`+n, registry.READ|r.access)
				if err != nil {
					continue
				}
				subs, _ := pk.ReadSubKeyNames(-1)
				pk.Close()
				for _, sn := range subs {
					if matchKey(sn) {
						s.addRegKey(r, `SOFTWARE\`+n+`\`+sn, "Chave com o nome do programa, dentro da chave do editor", "media")
					}
				}
			}
		}
	}
}

func rootLabel(r uninstallRoot) string {
	switch r.tag {
	case "HKLM32":
		return "HKLM (32 bits)"
	case "HKCU":
		return "HKCU"
	}
	return "HKLM"
}

func (s *LeftoverScan) addRegKey(r regRoot, sub, reason, conf string) {
	for _, it := range s.Items {
		if it.Kind == "regkey" && it.root == r.key && strings.EqualFold(it.sub, sub) {
			return
		}
	}
	k, err := registry.OpenKey(r.key, sub, registry.READ|r.access)
	if err != nil {
		return
	}
	var count int64
	if st, err := k.Stat(); err == nil {
		count = int64(st.ValueCount + st.SubKeyCount)
	}
	k.Close()
	label := r.label
	if strings.HasPrefix(label, "HKLM (32") {
		sub32 := strings.Replace(sub, `SOFTWARE\`, `SOFTWARE\WOW6432Node\`, 1)
		label = "HKLM"
		sub = sub32
	}
	it := Leftover{ID: newID(), Kind: "regkey", Path: label + `\` + sub, Files: count, Confidence: conf, Reason: reason, root: r.key, sub: sub}
	if r.user {
		it.Removable = true
	} else {
		it.Note = "Fica no registro do computador (HKLM); remover exige administrador. O aplicativo apenas informa."
	}
	s.Items = append(s.Items, it)
}

// ---------- remoção ----------

// LeftoverOutcome é o resultado de um item.
type LeftoverOutcome struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Size   int64  `json:"size"`
	Reason string `json:"reason"`
	Backup string `json:"backup"`
}

// LeftoverResult resume a remoção.
type LeftoverResult struct {
	OpID      string            `json:"opId"`
	Removed   []LeftoverOutcome `json:"removed"`
	Preserved []LeftoverOutcome `json:"preserved"`
	SentBytes int64             `json:"sentBytes"`
}

// Remove envia as pastas à Lixeira e apaga as chaves do registro do usuário
// depois de exportá-las para um arquivo .reg (que o "Desfazer" reimporta).
// Cada item é revalidado; installed é a lista de programas atual.
func (s *LeftoverScan) Remove(ids []string, installed []InstalledApp, j *Journal, backupDir string) (LeftoverResult, error) {
	var res LeftoverResult
	for _, a := range installed {
		if (a.ID == s.Record.AppID && appPresent(a)) || (a.Kind == "store" && s.Record.Family != "" && a.family == s.Record.Family) {
			return res, errors.New("o programa ainda está (ou voltou a estar) instalado; termine a desinstalação antes de remover as sobras")
		}
	}
	s.mu.Lock()
	var items []*Leftover
	for _, id := range ids {
		if it, ok := s.byID[id]; ok && !it.Sent {
			items = append(items, it)
		}
	}
	s.mu.Unlock()
	if len(items) == 0 {
		return res, errors.New("nenhuma sobra selecionada")
	}
	w, err := j.Begin(OpHeader{Type: "leftovers", Folder: s.Record.Name, Description: fmt.Sprintf("Sobras de \"%s\": %d item(ns)", s.Record.Name, len(items))})
	if err != nil {
		return res, fmt.Errorf("não foi possível criar o registro da operação: %v", err)
	}
	defer w.Close()
	res.OpID = w.ID
	var otherLocs []string
	for _, a := range installed {
		if a.ID == s.Record.AppID {
			continue
		}
		for _, p := range []string{a.Location, a.uninstDir} {
			if p != "" && !IsDriveRoot(p) {
				otherLocs = append(otherLocs, p)
			}
		}
	}
	// Chaves do registro saem na hora; arquivos e pastas são conferidos aqui e
	// vão juntos para a Lixeira no fim (bem mais rápido que um por vez).
	vols := newRecycleVols()
	type readyFile struct {
		it  *Leftover
		out LeftoverOutcome
	}
	var ready []readyFile
	var paths []string
	for n, it := range items {
		out := LeftoverOutcome{Path: it.Path, Kind: it.Kind, Size: it.Size}
		keep := func(reason string) {
			out.Reason = reason
			res.Preserved = append(res.Preserved, out)
		}
		if !it.Removable {
			keep(it.Note)
			continue
		}
		if it.Kind == "regkey" {
			backup, err := removeUserKey(it, backupDir, fmt.Sprintf("%s-%02d", w.ID, n+1))
			if err != nil {
				keep(err.Error())
				continue
			}
			out.Backup = backup
			_ = w.Append(OpEntry{Kind: "regdelete", From: it.Path, To: backup, Note: it.Reason})
		} else {
			if reason := s.revalidateFile(it, otherLocs); reason != "" {
				keep(reason)
				continue
			}
			if ok, reason := vols.check(it.Path, it.Size); !ok {
				keep(reason)
				continue
			}
			ready = append(ready, readyFile{it, out})
			paths = append(paths, it.Path)
			continue
		}
		res.Removed = append(res.Removed, out)
		s.mu.Lock()
		it.Sent = true
		s.mu.Unlock()
	}
	for i, err := range recycleBatch(paths) {
		it, out := ready[i].it, ready[i].out
		if err != nil {
			out.Reason = err.Error()
			res.Preserved = append(res.Preserved, out)
			continue
		}
		_ = w.Append(OpEntry{Kind: "trash", From: it.Path, Size: it.Size, Note: "sobra de " + s.Record.Name})
		res.SentBytes += it.Size
		res.Removed = append(res.Removed, out)
		s.mu.Lock()
		it.Sent = true
		s.mu.Unlock()
	}
	return res, nil
}

func (s *LeftoverScan) revalidateFile(it *Leftover, otherLocs []string) string {
	fi, err := os.Lstat(it.Path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "O item não existe mais."
		}
		return "Não foi possível verificar o item: " + err.Error()
	}
	if isLinkLike(fi) {
		return "O item foi substituído por um link após a busca."
	}
	if (it.Kind == "folder") != fi.IsDir() {
		return "O item mudou de tipo após a busca."
	}
	if fid, err := fileIdentity(it.Path); err != nil || fid != it.fid {
		return "O item foi substituído por outro após a busca."
	}
	if fi.ModTime().UnixNano() != it.modDir {
		return "O item foi alterado após a busca (pode estar em uso por outro programa). Refaça a busca."
	}
	if ok, note := s.removableFile(it.Path, true); !ok {
		return note
	}

	for _, o := range otherLocs {
		if IsWithin(it.Path, o, true) || IsWithin(o, it.Path, true) {
			return "O item pertence a um programa que está instalado agora."
		}
	}
	return ""
}

func regExe() string {
	wd, err := windows.GetWindowsDirectory()
	if err != nil {
		wd = os.Getenv("WINDIR")
	}
	return filepath.Join(wd, `System32\reg.exe`)
}

func runReg(args ...string) (string, error) {
	cmd := exec.Command(regExe(), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// removeUserKey exporta a chave (HKCU) para um .reg e só então a apaga.
func removeUserKey(it *Leftover, backupDir, name string) (string, error) {
	if it.root != registry.CURRENT_USER {
		return "", errors.New("só chaves do usuário (HKCU) podem ser removidas pelo aplicativo")
	}
	sub := it.sub
	if sub == "" || strings.Count(sub, `\`) < 1 || !strings.HasPrefix(strings.ToUpper(sub), `SOFTWARE\`) || strings.EqualFold(sub, `SOFTWARE\Microsoft`) {
		return "", errors.New("chave fora da área permitida")
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, sub, registry.READ)
	if err != nil {
		return "", errors.New("a chave não existe mais")
	}
	k.Close()
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return "", fmt.Errorf("não foi possível criar a pasta de cópias do registro: %v", err)
	}
	backup := filepath.Join(backupDir, name+".reg")
	full := `HKCU\` + sub
	if out, err := runReg("export", full, backup, "/y"); err != nil {
		return "", fmt.Errorf("a cópia de segurança da chave falhou, por isso ela foi preservada: %s", out)
	}
	if fi, err := os.Stat(backup); err != nil || fi.Size() < 20 {
		return "", errors.New("a cópia de segurança da chave ficou vazia, por isso ela foi preservada")
	}
	if out, err := runReg("delete", full, "/f"); err != nil {
		return "", fmt.Errorf("não foi possível apagar a chave: %s", out)
	}
	return backup, nil
}

// restoreUserKey reimporta uma chave apagada (desfazer).
func restoreUserKey(key, backup string) error {
	if !strings.HasPrefix(strings.ToUpper(key), `HKCU\`) {
		return errors.New("só chaves do usuário podem ser restauradas")
	}
	sub := key[len(`HKCU\`):]
	if k, err := registry.OpenKey(registry.CURRENT_USER, sub, registry.READ); err == nil {
		k.Close()
		return fmt.Errorf("a chave foi recriada depois da remoção; a cópia continua em %s", backup)
	}
	if _, err := os.Stat(backup); err != nil {
		return fmt.Errorf("a cópia de segurança não foi encontrada (%s)", backup)
	}
	if out, err := runReg("import", backup); err != nil {
		return fmt.Errorf("não foi possível reimportar: %s", out)
	}
	return nil
}

// LeftoverView é o que a interface recebe de uma busca de sobras.
type LeftoverView struct {
	ID             string          `json:"id"`
	Record         UninstallRecord `json:"record"`
	StillInstalled bool            `json:"stillInstalled"`
	Items          []Leftover      `json:"items"`
	Keys           []string        `json:"keys"`
	DurationMs     int64           `json:"durationMs"`
}

// Snapshot devolve uma cópia para a interface.
func (s *LeftoverScan) Snapshot() LeftoverView {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := s.LeftoverView
	cp.Items = append([]Leftover(nil), s.Items...)
	return cp
}
