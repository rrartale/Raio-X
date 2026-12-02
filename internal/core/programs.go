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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// InstalledApp é um programa ou app instalado, como aparece em Configurações >
// Aplicativos (e em desinstaladores como o Revo).
type InstalledApp struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Version   string `json:"version"`
	// Kind: "win32" (programa tradicional) ou "store" (pacote da Microsoft Store/MSIX)
	Kind string `json:"kind"`
	// System indica componente do Windows (pacotes assinados pelo sistema)
	System bool   `json:"system"`
	Scope  string `json:"scope"`
	Arch   string `json:"arch"`
	// Installed: data de instalação (ms). InstalledNote explica a origem.
	Installed     int64  `json:"installed"`
	InstalledNote string `json:"installedNote"`
	// Updated: última alteração conhecida (ms), quando é posterior à instalação.
	Updated     int64  `json:"updated"`
	UpdatedNote string `json:"updatedNote"`
	Size        int64  `json:"size"`
	SizeSource  string `json:"sizeSource"`
	Location    string `json:"location"`
	// LocationMissing: a pasta de instalação registrada não existe mais.
	LocationMissing bool `json:"locationMissing"`
	// Orphan: o desinstalador e a pasta sumiram; só sobrou o registro.
	Orphan       bool `json:"orphan"`
	CanUninstall bool `json:"canUninstall"`
	// CanModify: o instalador oferece Modificar/Reparar.
	CanModify     bool   `json:"canModify"`
	UninstallNote string `json:"uninstallNote"`
	HelpLink      string `json:"helpLink"`
	Source        string `json:"source"`

	iconSrc    string // valor DisplayIcon do registro ("arquivo,índice")
	keyTime    int64  // última gravação da chave no registro
	family     string // família do pacote (apps da Store)
	uninstDir  string // pasta do desinstalador
	dateFolder string // pasta para estimar a data de instalação
	dayOnly    bool   // o instalador informou só o dia (sem hora)
}

const dayMs = 24 * 3600 * 1000

// fillRegistryDates completa as datas dos programas tradicionais.
//
// A data da última gravação da chave no registro costuma mudar quando o
// programa é atualizado, mas uma atualização grande do Windows (ou uma
// migração) regrava muitas chaves no mesmo dia. Quando muitos programas
// compartilham o mesmo dia, essa data é descartada por não ser confiável.
func fillRegistryDates(apps []InstalledApp) {
	perDay := map[string]int{}
	n := 0
	for _, a := range apps {
		if a.Kind == "win32" && a.keyTime > 0 {
			perDay[localDay(a.keyTime)]++
			n++
		}
	}
	limit := n / 10
	if limit < 6 {
		limit = 6
	}
	for i := range apps {
		a := &apps[i]
		if a.Kind != "win32" {
			continue
		}
		bulk := a.keyTime > 0 && perDay[localDay(a.keyTime)] >= limit
		// o instalador informa só o dia: a hora vem da criação da pasta ou da
		// gravação no registro, se forem do mesmo dia (ordena os de hoje)
		if a.dayOnly && a.Installed > 0 {
			day := localDay(a.Installed)
			if c := folderCreated(a.dateFolder); c > 0 && localDay(c) == day {
				a.Installed = c
				a.InstalledNote = "Data informada pelo instalador; o horário é o da criação da pasta do programa"
			} else if a.keyTime > 0 && !bulk && localDay(a.keyTime) == day {
				a.Installed = a.keyTime
				a.InstalledNote = "Data informada pelo instalador; o horário é o da gravação do programa no registro do Windows"
			}
		}
		if a.Installed == 0 {
			if c := folderCreated(a.dateFolder); c > 0 {
				a.Installed = c
				a.InstalledNote = "Estimada: o instalador não informou a data; é a data de criação da pasta do programa"
			} else if a.keyTime > 0 && !bulk {
				a.Installed = a.keyTime
				a.InstalledNote = "Estimada: o instalador não informou a data; é a última gravação do programa no registro do Windows"
			}
		}
		if a.Installed > 0 && a.keyTime > a.Installed+36*3600*1000 {
			if bulk {
				a.UpdatedNote = fmt.Sprintf("O registro deste programa foi regravado em %s junto com o de vários outros (provavelmente uma atualização do Windows); por isso essa data não é usada como atualização.", time.UnixMilli(a.keyTime).Format("02/01/2006"))
			} else {
				a.Updated = a.keyTime
				a.UpdatedNote = "Última gravação do programa no registro do Windows (costuma indicar atualização)"
			}
		}
	}
}

func localDay(ms int64) string { return time.UnixMilli(ms).Format("20060102") }

func folderCreated(p string) int64 {
	if p == "" {
		return 0
	}
	fi, err := os.Stat(p)
	if err != nil || !fi.IsDir() {
		return 0
	}
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return time.Unix(0, d.CreationTime.Nanoseconds()).UnixMilli()
	}
	return 0
}

// AppsResult é a lista de programas instalados.
type AppsResult struct {
	Apps       []InstalledApp `json:"apps"`
	StoreError string         `json:"storeError"`
	DurationMs int64          `json:"durationMs"`
}

type uninstallRoot struct {
	root   registry.Key
	access uint32
	tag    string
	scope  string
	arch   string
	label  string
}

const uninstallPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

var uninstallRoots = []uninstallRoot{
	{registry.LOCAL_MACHINE, registry.WOW64_64KEY, "HKLM64", "Todos os usuários", "64 bits", `HKLM\SOFTWARE\...\Uninstall`},
	{registry.LOCAL_MACHINE, registry.WOW64_32KEY, "HKLM32", "Todos os usuários", "32 bits", `HKLM\SOFTWARE\WOW6432Node\...\Uninstall`},
	{registry.CURRENT_USER, 0, "HKCU", "Somente este usuário", "", `HKCU\SOFTWARE\...\Uninstall`},
}

// ListInstalledApps lê os programas do registro (como o Painel de Controle) e
// os apps da Microsoft Store do usuário. Somente leitura.
func ListInstalledApps(ctx context.Context) AppsResult {
	start := time.Now()
	var res AppsResult
	var wg sync.WaitGroup
	var store []InstalledApp
	var storeErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		store, storeErr = listStoreApps(ctx)
	}()
	seen := map[string]bool{}
	for _, r := range uninstallRoots {
		for _, a := range listUninstallKey(r) {
			k := strings.ToLower(a.Name + "|" + a.Version + "|" + a.Scope)
			if seen[k] {
				continue // mesma entrada nas visões de 32 e 64 bits
			}
			seen[k] = true
			res.Apps = append(res.Apps, a)
		}
	}
	fillRegistryDates(res.Apps)
	wg.Wait()
	if storeErr != nil {
		res.StoreError = "Não foi possível listar os apps da Microsoft Store: " + storeErr.Error()
	}
	res.Apps = append(res.Apps, store...)
	sort.SliceStable(res.Apps, func(i, j int) bool { return strings.ToLower(res.Apps[i].Name) < strings.ToLower(res.Apps[j].Name) })
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

func listUninstallKey(r uninstallRoot) []InstalledApp {
	k, err := registry.OpenKey(r.root, uninstallPath, registry.READ|r.access)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}
	var out []InstalledApp
	for _, sub := range names {
		if a, ok := readUninstallEntry(r, sub); ok {
			out = append(out, a)
		}
	}
	return out
}

func regString(k registry.Key, name string) string {
	s, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	if strings.Contains(s, "%") {
		if e, err := registry.ExpandString(s); err == nil {
			s = e
		}
	}
	return strings.TrimSpace(s)
}

func regInt(k registry.Key, name string) (uint64, bool) {
	if v, _, err := k.GetIntegerValue(name); err == nil {
		return v, true
	}
	if s := regString(k, name); s != "" {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			return v, true
		}
	}
	return 0, false
}

func readUninstallEntry(r uninstallRoot, sub string) (InstalledApp, bool) {
	k, err := registry.OpenKey(r.root, uninstallPath+`\`+sub, registry.READ|r.access)
	if err != nil {
		return InstalledApp{}, false
	}
	defer k.Close()
	return entryFromKey(r, sub, k)
}

// entryFromKey monta o programa a partir de uma chave de desinstalação aberta.
func entryFromKey(r uninstallRoot, sub string, k registry.Key) (InstalledApp, bool) {
	name := regString(k, "DisplayName")
	if name == "" {
		return InstalledApp{}, false
	}
	// Mesmos filtros de Configurações > Aplicativos: componentes de sistema e
	// atualizações (filhas de outro produto) não aparecem como programas.
	if v, ok := regInt(k, "SystemComponent"); ok && v == 1 {
		return InstalledApp{}, false
	}
	if regString(k, "ParentKeyName") != "" {
		return InstalledApp{}, false
	}
	switch strings.ToLower(regString(k, "ReleaseType")) {
	case "update", "hotfix", "security update", "service pack":
		return InstalledApp{}, false
	}
	a := InstalledApp{
		ID:        r.tag + `|` + sub,
		Name:      name,
		Publisher: regString(k, "Publisher"),
		Version:   regString(k, "DisplayVersion"),
		Kind:      "win32",
		Scope:     r.scope,
		Arch:      r.arch,
		Location:  cleanLocation(regString(k, "InstallLocation")),
		HelpLink:  firstNonEmpty(regString(k, "URLInfoAbout"), regString(k, "HelpLink")),
		Source:    r.label + `\` + sub,
		iconSrc:   regString(k, "DisplayIcon"),
	}
	if st, err := k.Stat(); err == nil {
		a.keyTime = st.ModTime().UnixMilli()
	}
	if d, ok := parseInstallDate(regString(k, "InstallDate")); ok {
		a.Installed = d
		a.InstalledNote = "Data informada pelo instalador"
		a.dayOnly = true
	} else if v, ok := regInt(k, "InstallDate"); ok && v > 946684800 && v < 4102444800 {
		a.Installed = int64(v) * 1000
		a.InstalledNote = "Data informada pelo instalador"
	}
	a.LocationMissing = a.Location != "" && pathMissing(a.Location)
	// pasta do desinstalador (MsiExec e afins ficam no System32: ignorados)
	uninstExe, uninstMissing := "", false
	uninstCmd := regString(k, "UninstallString")
	if exe, _, err := splitCommandLine(uninstCmd); err == nil && strings.ContainsAny(exe, `\/`) {
		uninstExe, uninstMissing = exe, pathMissing(exe)
		if !strings.EqualFold(filepath.Base(filepath.Dir(exe)), "system32") && !strings.EqualFold(filepath.Base(filepath.Dir(exe)), "syswow64") {
			a.uninstDir = filepath.Dir(exe)
		}
	} else if err != nil && strings.Contains(uninstCmd, `:\`) {
		// caminho sem aspas que não foi encontrado: confirma pelo primeiro .exe
		if i := strings.Index(strings.ToLower(uninstCmd), ".exe"); i > 0 {
			uninstExe = strings.TrimSpace(uninstCmd[:i+4])
			uninstMissing = pathMissing(uninstExe)
		}
	}
	// pasta usada para estimar a data quando o instalador não informa
	a.dateFolder = a.Location
	if a.dateFolder == "" {
		if exe, _, err := splitCommandLine(strings.SplitN(regString(k, "DisplayIcon"), ",", 2)[0]); err == nil && strings.ContainsAny(exe, `\/`) {
			a.dateFolder = filepath.Dir(exe)
		} else {
			a.dateFolder = a.uninstDir
		}
	}
	if kb, ok := regInt(k, "EstimatedSize"); ok && kb > 0 {
		a.Size = int64(kb) * 1024
		a.SizeSource = "Tamanho informado pelo instalador"
	}
	if r.arch == "" {
		a.Arch = archFromLocation(a.Location)
	}
	noRemove, _ := regInt(k, "NoRemove")
	switch {
	case noRemove == 1:
		a.UninstallNote = "O próprio programa não permite desinstalação por aqui."
	case regString(k, "UninstallString") == "" && regString(k, "QuietUninstallString") == "":
		a.UninstallNote = "O programa não registrou um desinstalador."
	case uninstMissing:
		a.UninstallNote = "O desinstalador não existe mais (" + uninstExe + "). O programa parece ter sido apagado sem passar pelo desinstalador; só sobrou o registro no Windows."
	default:
		a.CanUninstall = true
	}
	a.Orphan = uninstMissing && (a.Location == "" || a.LocationMissing)
	_, _, a.CanModify = modifyCommand(k, sub)
	return a, true
}

// pathMissing indica que o caminho com certeza não existe. Sem permissão de
// leitura ou outro erro, considera que existe (não afirma o que não sabe).
func pathMissing(p string) bool {
	_, err := os.Stat(p)
	return errors.Is(err, fs.ErrNotExist)
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func cleanLocation(s string) string {
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), `"`))
	if s == "" {
		return ""
	}
	return filepath.Clean(s)
}

func archFromLocation(loc string) string {
	l := strings.ToLower(loc)
	if strings.Contains(l, `program files (x86)`) {
		return "32 bits"
	}
	return ""
}

var (
	reDateYMD   = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})$`)
	reDateISO   = regexp.MustCompile(`^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})`)
	reDateOther = regexp.MustCompile(`^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})`)
)

// parseInstallDate entende os formatos usados pelos instaladores (o padrão é
// AAAAMMDD; alguns gravam AAAA-MM-DD ou DD/MM/AAAA).
func parseInstallDate(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	var y, m, d int
	if g := reDateYMD.FindStringSubmatch(s); g != nil {
		y, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[2])
		d, _ = strconv.Atoi(g[3])
	} else if g := reDateISO.FindStringSubmatch(s); g != nil {
		y, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[2])
		d, _ = strconv.Atoi(g[3])
	} else if g := reDateOther.FindStringSubmatch(s); g != nil {
		a, _ := strconv.Atoi(g[1])
		b, _ := strconv.Atoi(g[2])
		y, _ = strconv.Atoi(g[3])
		// sem como saber a ordem: se o primeiro número passa de 12, é o dia
		if a > 12 {
			d, m = a, b
		} else {
			m, d = a, b
		}
	} else {
		return 0, false
	}
	if y < 1990 || y > 2100 || m < 1 || m > 12 || d < 1 || d > 31 {
		return 0, false
	}
	t := time.Date(y, time.Month(m), d, 12, 0, 0, 0, time.Local)
	if t.Month() != time.Month(m) {
		return 0, false
	}
	return t.UnixMilli(), true
}

// ---------- Microsoft Store ----------

// Script em Windows PowerShell 5.1: usa a API do Windows (PackageManager) para
// listar os pacotes do usuário com nome de exibição e data de instalação.
const appxScript = `$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$pm = [Windows.Management.Deployment.PackageManager, Windows.Management.Deployment, ContentType = WindowsRuntime]::new()
$out = New-Object System.Collections.ArrayList
foreach ($p in $pm.FindPackagesForUser('')) {
  if ($p.IsFramework -or $p.IsResourcePackage) { continue }
  $v = $p.Id.Version
  $o = [ordered]@{ full = $p.Id.FullName; family = $p.Id.FamilyName; name = $p.Id.Name; display = ''; publisher = ''
    version = "$($v.Major).$($v.Minor).$($v.Build).$($v.Revision)"; arch = "$($p.Id.Architecture)"
    installed = 0; location = ''; sig = "$($p.SignatureKind)" }
  try { $o.display = $p.DisplayName } catch {}
  try { $o.publisher = $p.PublisherDisplayName } catch {}
  try { $o.installed = $p.InstalledDate.ToUnixTimeMilliseconds() } catch {}
  try { $o.location = $p.InstalledLocation.Path } catch {}
  [void]$out.Add($o)
}
ConvertTo-Json -InputObject @($out) -Compress -Depth 3`

type appxEntry struct {
	Full      string `json:"full"`
	Family    string `json:"family"`
	Name      string `json:"name"`
	Display   string `json:"display"`
	Publisher string `json:"publisher"`
	Version   string `json:"version"`
	Arch      string `json:"arch"`
	Installed int64  `json:"installed"`
	Location  string `json:"location"`
	Sig       string `json:"sig"`
}

func powershellExe() string {
	wd, err := windows.GetWindowsDirectory()
	if err != nil {
		wd = os.Getenv("WINDIR")
	}
	return filepath.Join(wd, `System32\WindowsPowerShell\v1.0\powershell.exe`)
}

func listStoreApps(ctx context.Context) ([]InstalledApp, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	// o script vai num arquivo temporário, como na Inicialização: comando
	// codificado em base64 é tratado como suspeito por antivírus
	dir, err := os.MkdirTemp("", "raiox-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "apps-da-loja.ps1")
	script := append([]byte{0xEF, 0xBB, 0xBF}, strings.ReplaceAll(appxScript, "\n", "\r\n")...)
	if err := os.WriteFile(file, script, 0o600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, powershellExe(), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("o Windows demorou demais para responder")
		}
		return nil, err
	}
	return parseAppx(out)
}

func parseAppx(out []byte) ([]InstalledApp, error) {
	out = []byte(strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff")))
	if len(out) == 0 {
		return nil, nil
	}
	var entries []appxEntry
	if err := json.Unmarshal(out, &entries); err != nil {
		return nil, fmt.Errorf("resposta inesperada do Windows: %v", err)
	}
	apps := make([]InstalledApp, 0, len(entries))
	for _, e := range entries {
		name := e.Display
		if name == "" || strings.HasPrefix(name, "ms-resource:") || strings.HasPrefix(name, "@{") {
			name = e.Name
		}
		a := InstalledApp{
			ID:        "appx|" + e.Full,
			Name:      name,
			Publisher: e.Publisher,
			Version:   e.Version,
			Kind:      "store",
			System:    strings.EqualFold(e.Sig, "System"),
			Scope:     "Somente este usuário",
			Arch:      appxArch(e.Arch),
			Location:  e.Location,
			Source:    e.Full,
			family:    e.Family,
		}
		if e.Installed > 0 {
			a.Installed = e.Installed
			a.InstalledNote = "Data em que a versão atual foi instalada (o Windows conta as atualizações como nova instalação)"
		}
		switch {
		case a.System:
			a.UninstallNote = "Componente do Windows; não é desinstalado por aqui."
		default:
			a.CanUninstall = true
		}
		apps = append(apps, a)
	}
	return apps, nil
}

func appxArch(s string) string {
	switch strings.ToLower(s) {
	case "x64":
		return "64 bits"
	case "x86":
		return "32 bits"
	case "arm64":
		return "ARM64"
	case "neutral":
		return "Neutro"
	}
	return s
}

// ---------- tamanho em disco ----------

// AppSize é o tamanho medido de uma pasta de instalação.
type AppSize struct {
	ID    string `json:"id"`
	Size  int64  `json:"size"`
	Files int64  `json:"files"`
	Note  string `json:"note"`
}

// MeasureAppFolders mede (somente leitura) as pastas de instalação indicadas.
// Pastas genéricas demais (raiz, Windows, perfil, Arquivos de Programas) não
// são medidas, porque o número não representaria o programa.
func MeasureAppFolders(ctx context.Context, g *Guard, items map[string]string) []AppSize {
	type job struct{ id, path string }
	jobs := make(chan job)
	var mu sync.Mutex
	var out []AppSize
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				r := AppSize{ID: j.id}
				if reason := g.genericFolder(j.path); reason != "" {
					r.Note = reason
				} else {
					r.Size, r.Files, r.Note = folderSize(ctx, j.path)
				}
				mu.Lock()
				out = append(out, r)
				mu.Unlock()
			}
		}()
	}
	for id, p := range items {
		if ctx.Err() != nil {
			break
		}
		jobs <- job{id, p}
	}
	close(jobs)
	wg.Wait()
	return out
}

// genericPath diz se o caminho é genérico demais para representar um só
// programa (raiz, Windows, perfil, Arquivos de Programas...).
func (g *Guard) genericPath(p string) string {
	n, err := NormalizePath(p)
	if err != nil {
		return "Pasta de instalação inválida."
	}
	if IsDriveRoot(n) {
		return "A pasta informada é a raiz da unidade."
	}
	generic := []string{g.windowsDir, g.profile, filepath.Join(g.windowsDir, "System32"), filepath.Join(g.windowsDir, "SysWOW64")}
	generic = append(generic, g.forbiddenSub...)
	for _, s := range generic {
		if s != "" && (samePath(s, n) || IsWithin(n, s, false)) {
			return "A pasta informada é genérica demais (" + n + ") para medir só este programa."
		}
	}
	return ""
}

func (g *Guard) genericFolder(p string) string {
	if r := g.genericPath(p); r != "" {
		return r
	}
	n, _ := NormalizePath(p)
	if fi, err := os.Stat(n); err != nil || !fi.IsDir() {
		return "A pasta de instalação não existe mais."
	}
	return ""
}

func folderSize(ctx context.Context, root string) (int64, int64, string) {
	var size, files int64
	denied := false
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			denied = true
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
		if !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				size += fi.Size()
				files++
			}
		}
		return nil
	})
	note := "Medido na pasta de instalação"
	if denied {
		note += " (algumas subpastas sem permissão de leitura ficaram de fora)"
	}
	if ctx.Err() != nil {
		note = "Medição interrompida; valor parcial"
	}
	return size, files, note
}

// ---------- ações ----------

// ErrNotRegistered: o programa saiu do registro (já foi desinstalado).
var ErrNotRegistered = errors.New("o programa não está mais registrado; atualize a lista")

// Uninstaller é o desinstalador aberto pelo Raio-X (para saber quando fechou).
type Uninstaller struct{ proc windows.Handle }

// Running diz se o processo do desinstalador ainda está aberto. Sem o processo
// (o Windows não o informou), responde que não.
func (u *Uninstaller) Running() bool {
	if u == nil || u.proc == 0 {
		return false
	}
	ev, err := windows.WaitForSingleObject(u.proc, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

// Close libera o processo.
func (u *Uninstaller) Close() {
	if u != nil && u.proc != 0 {
		windows.CloseHandle(u.proc)
		u.proc = 0
	}
}

// UninstallApp abre o desinstalador oficial do programa (o mesmo que o
// Windows usa). O comando é relido do registro aqui, nunca vem da interface.
// Apps da Store abrem a página de Aplicativos das Configurações do Windows.
func UninstallApp(id string) (string, *Uninstaller, error) {
	if strings.HasPrefix(id, "appx|") {
		return "settings", nil, openURI("ms-settings:appsfeatures")
	}
	tag, sub, ok := strings.Cut(id, "|")
	if !ok || sub == "" || strings.ContainsAny(sub, `\/`) {
		return "", nil, errors.New("programa inválido")
	}
	var r *uninstallRoot
	for i := range uninstallRoots {
		if uninstallRoots[i].tag == tag {
			r = &uninstallRoots[i]
		}
	}
	if r == nil {
		return "", nil, errors.New("programa inválido")
	}
	k, err := registry.OpenKey(r.root, uninstallPath+`\`+sub, registry.READ|r.access)
	if err != nil {
		return "", nil, ErrNotRegistered
	}
	defer k.Close()
	if v, ok := regInt(k, "NoRemove"); ok && v == 1 {
		return "", nil, errors.New("o próprio programa não permite desinstalação por aqui")
	}
	cmdline := regString(k, "UninstallString")
	if cmdline == "" {
		return "", nil, errors.New("o programa não registrou um desinstalador")
	}
	exe, args, err := splitCommandLine(cmdline)
	if err != nil {
		return "", nil, err
	}
	if strings.ContainsAny(exe, `\/`) && pathMissing(exe) {
		return "", nil, fmt.Errorf("o desinstalador não existe mais (%s); o programa foi apagado sem desinstalar e só sobrou o registro no Windows", exe)
	}
	// ShellExecuteEx respeita o manifesto do desinstalador: se ele precisar de
	// administrador, o próprio Windows mostra o aviso do UAC ao usuário.
	proc, err := shellExecuteProc("open", exe, args, windows.SW_SHOWNORMAL)
	if err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return "", nil, errors.New("a desinstalação foi cancelada no aviso do Windows")
		}
		return "", nil, fmt.Errorf("não foi possível abrir o desinstalador: %v", err)
	}
	return "uninstaller", &Uninstaller{proc: proc}, nil
}

// OpenAppsSettings abre Configurações > Aplicativos > Aplicativos instalados.
func OpenAppsSettings() error { return openURI("ms-settings:appsfeatures") }

func openURI(uri string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, _ := windows.UTF16PtrFromString(uri)
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

// splitCommandLine separa executável e argumentos de um UninstallString.
// Aceita caminho entre aspas, caminho sem aspas com espaços (testando qual
// prefixo existe) e comandos do sistema como MsiExec.exe.
func splitCommandLine(s string) (string, string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", errors.New("comando vazio")
	}
	if s[0] == '"' {
		end := strings.IndexByte(s[1:], '"')
		if end < 0 {
			return "", "", errors.New("comando de desinstalação malformado")
		}
		return s[1 : end+1], strings.TrimSpace(s[end+2:]), nil
	}
	lower := strings.ToLower(s)
	for _, ext := range []string{".exe", ".cmd", ".bat"} {
		from := 0
		for {
			i := strings.Index(lower[from:], ext)
			if i < 0 {
				break
			}
			end := from + i + len(ext)
			if end == len(s) || s[end] == ' ' || s[end] == '\t' {
				cand := s[:end]
				if !strings.ContainsAny(cand, `\/`) {
					if p, err := exec.LookPath(cand); err == nil {
						return p, strings.TrimSpace(s[end:]), nil
					}
				} else if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
					return cand, strings.TrimSpace(s[end:]), nil
				}
			}
			from = end
		}
	}
	if fi, err := os.Stat(s); err == nil && !fi.IsDir() {
		return s, "", nil
	}
	return "", "", fmt.Errorf("o desinstalador registrado não foi encontrado (%s)", s)
}
