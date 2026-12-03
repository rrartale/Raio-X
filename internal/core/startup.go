package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// ---------- Inicialização (programas que abrem com o Windows) ----------

// StartupItem é uma entrada que abre algo quando o Windows inicia ou quando
// você entra na sua conta.
type StartupItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Command     string `json:"command"`     // como está registrada
	Path        string `json:"path"`        // arquivo que ela abre (resolvido)
	Source      string `json:"source"`      // run | folder | task | service
	Location    string `json:"location"`    // onde está registrada (para mostrar)
	Scope       string `json:"scope"`       // user | machine
	Enabled     bool   `json:"enabled"`     // ativa
	DisabledAt  int64  `json:"disabledAt"`  // ms, quando o Windows registra
	CanToggle   bool   `json:"canToggle"`   // dá para ativar/desativar aqui
	NeedsAdmin  bool   `json:"needsAdmin"`  // mudar pede administrador
	Publisher   string `json:"publisher"`   // empresa (do próprio arquivo)
	Description string `json:"description"` // descrição do arquivo
	FileState   string `json:"fileState"`   // ok | missing | unknown
	Running     bool   `json:"running"`     // há um processo desse arquivo aberto
	CanRemove   bool   `json:"canRemove"`   // inválida (arquivo não existe) e removível
	Trigger     string `json:"trigger"`     // tarefas: "ao entrar" / "ao ligar"
	Note        string `json:"note"`
	Microsoft   bool   `json:"microsoft"`

	regRoot   registry.Key
	regAccess uint32
	regSub    string
	approved  string // subchave em StartupApproved (Run, Run32, StartupFolder)
	value     string // nome do valor (run) ou do arquivo (folder)
	file      string // arquivo na pasta Inicializar
	taskPath  string
	taskName  string
}

// StartupResult é a lista completa.
type StartupResult struct {
	Items      []StartupItem `json:"items"`
	DurationMs int64         `json:"durationMs"`
	Warning    string        `json:"warning"`
}

const approvedBase = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\`
const runSub = `Software\Microsoft\Windows\CurrentVersion\Run`

type runKey struct {
	root     registry.Key
	access   uint32
	sub      string
	approved string
	display  string
	scope    string
}

var runKeys = []runKey{
	{registry.CURRENT_USER, 0, runSub, "Run", `HKCU\` + runSub, "user"},
	{registry.LOCAL_MACHINE, registry.WOW64_64KEY, `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "Run", `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "machine"},
	{registry.LOCAL_MACHINE, registry.WOW64_32KEY, `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "Run32", `HKLM\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, "machine"},
}

// Tarefas agendadas (fora de \Microsoft\) que disparam ao entrar ou ao ligar,
// serviços automáticos e alvos dos atalhos. Somente leitura.
const startupScript = `$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$tasks = New-Object System.Collections.ArrayList
foreach ($t in Get-ScheduledTask) {
  if ($t.TaskPath -like '\Microsoft\*') { continue }
  $trig = @()
  foreach ($tr in @($t.Triggers)) {
    if (-not $tr) { continue }
    $c = $tr.CimClass.CimClassName
    if ($c -eq 'MSFT_TaskLogonTrigger') { $trig += 'logon' } elseif ($c -eq 'MSFT_TaskBootTrigger') { $trig += 'boot' }
  }
  if ($trig.Count -eq 0) { continue }
  $acts = @()
  foreach ($a in @($t.Actions)) { if ($a.Execute) { $acts += [ordered]@{ exe = [string]$a.Execute; args = [string]$a.Arguments } } }
  [void]$tasks.Add([ordered]@{ path = [string]$t.TaskPath; name = [string]$t.TaskName; state = [string]$t.State; author = [string]$t.Author
    desc = [string]$t.Description; user = [string]$t.Principal.UserId; level = [string]$t.Principal.RunLevel; triggers = @($trig); actions = @($acts) })
}
$svcs = New-Object System.Collections.ArrayList
foreach ($s in Get-CimInstance -ClassName Win32_Service -Filter "StartMode='Auto'") {
  [void]$svcs.Add([ordered]@{ name = [string]$s.Name; display = [string]$s.DisplayName; path = [string]$s.PathName; state = [string]$s.State; delayed = [bool]$s.DelayedAutoStart; desc = [string]$s.Description })
}
$links = New-Object System.Collections.ArrayList
$sh = New-Object -ComObject WScript.Shell
foreach ($f in $linkFiles) {
  try { $l = $sh.CreateShortcut($f); [void]$links.Add([ordered]@{ file = $f; target = [string]$l.TargetPath; args = [string]$l.Arguments }) } catch {}
}
ConvertTo-Json -InputObject ([ordered]@{ tasks = @($tasks); services = @($svcs); links = @($links) }) -Depth 5 -Compress
`

type psTask struct {
	Path     string   `json:"path"`
	Name     string   `json:"name"`
	State    string   `json:"state"`
	Author   string   `json:"author"`
	Desc     string   `json:"desc"`
	User     string   `json:"user"`
	Level    string   `json:"level"`
	Triggers []string `json:"triggers"`
	Actions  []struct {
		Exe  string `json:"exe"`
		Args string `json:"args"`
	} `json:"actions"`
}

type psService struct {
	Name    string `json:"name"`
	Display string `json:"display"`
	Path    string `json:"path"`
	State   string `json:"state"`
	Delayed bool   `json:"delayed"`
	Desc    string `json:"desc"`
}

type psLink struct {
	File   string `json:"file"`
	Target string `json:"target"`
	Args   string `json:"args"`
}

type psStartup struct {
	Tasks    []psTask    `json:"tasks"`
	Services []psService `json:"services"`
	Links    []psLink    `json:"links"`
}

// ListStartup reúne todas as entradas de inicialização. Somente leitura.
func ListStartup(ctx context.Context) StartupResult {
	start := time.Now()
	var res StartupResult
	var items []StartupItem

	for _, rk := range runKeys {
		k, err := registry.OpenKey(rk.root, rk.sub, registry.READ|rk.access)
		if err != nil {
			continue
		}
		names, _ := k.ReadValueNames(-1)
		for _, n := range names {
			if n == "" {
				continue
			}
			cmd, _, err := k.GetStringValue(n)
			if err != nil {
				continue
			}
			it := StartupItem{
				ID: "run|" + rk.display + "|" + n, Name: n, Command: cmd, Source: "run", Location: rk.display, Scope: rk.scope,
				CanToggle: true, NeedsAdmin: rk.scope == "machine",
				regRoot: rk.root, regAccess: rk.access, regSub: rk.sub, approved: rk.approved, value: n,
			}
			it.Path, it.FileState = resolveCommand(cmd)
			items = append(items, it)
		}
		k.Close()
	}

	type folder struct {
		id    *windows.KNOWNFOLDERID
		scope string
		label string
	}
	var linkFiles []string
	for _, f := range []folder{{windows.FOLDERID_Startup, "user", "Pasta Inicializar (sua conta)"}, {windows.FOLDERID_CommonStartup, "machine", "Pasta Inicializar (todos os usuários)"}} {
		dir, err := windows.KnownFolderPath(f.id, 0)
		if err != nil {
			continue
		}
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			if e.IsDir() || strings.EqualFold(e.Name(), "desktop.ini") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			it := StartupItem{
				ID: "folder|" + f.scope + "|" + e.Name(), Name: strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), Command: p, Path: p, FileState: "ok",
				Source: "folder", Location: f.label, Scope: f.scope, CanToggle: true, NeedsAdmin: f.scope == "machine",
				approved: "StartupFolder", value: e.Name(), file: p,
			}
			if f.scope == "machine" {
				it.regRoot = registry.LOCAL_MACHINE
			} else {
				it.regRoot = registry.CURRENT_USER
			}
			if strings.EqualFold(filepath.Ext(p), ".lnk") {
				linkFiles = append(linkFiles, p)
				it.Path, it.FileState = "", "unknown"
			}
			items = append(items, it)
		}
	}

	// Caminho rápido (COM + Gerenciador de Serviços); o PowerShell fica de reserva.
	ps, err := comStartup(linkFiles)
	if err == nil {
		ps.Services, err = readServices()
	}
	if err != nil {
		ps, err = runStartupScript(ctx, linkFiles)
	}
	if err != nil {
		res.Warning = "As tarefas agendadas e os serviços não puderam ser lidos: " + err.Error()
	}
	links := map[string]psLink{}
	for _, l := range ps.Links {
		links[strings.ToLower(l.File)] = l
	}
	for i := range items {
		it := &items[i]
		if it.Source != "folder" || it.file == "" || !strings.EqualFold(filepath.Ext(it.file), ".lnk") {
			continue
		}
		if l, ok := links[strings.ToLower(it.file)]; ok && strings.TrimSpace(l.Target) != "" {
			it.Command = strings.TrimSpace(l.Target + " " + l.Args)
			it.Path = l.Target
			if filepath.IsAbs(l.Target) && pathMissing(l.Target) {
				it.FileState = "missing"
			} else {
				it.FileState = "ok"
			}
		}
	}

	cur := strings.ToLower(os.Getenv("USERNAME"))
	for _, t := range ps.Tasks {
		it := StartupItem{
			ID: "task|" + t.Path + t.Name, Name: t.Name, Source: "task", Location: "Agendador de Tarefas · " + t.Path,
			Scope: "machine", Enabled: !strings.EqualFold(t.State, "Disabled"), Running: strings.EqualFold(t.State, "Running"),
			CanToggle: true, taskPath: t.Path, taskName: t.Name, Note: strings.TrimSpace(t.Desc),
		}
		u := strings.ToLower(t.User)
		mine := u == cur || strings.HasSuffix(u, `\`+cur)
		if mine {
			it.Scope = "user"
		}
		it.NeedsAdmin = !mine || strings.EqualFold(t.Level, "Highest")
		var trig []string
		for _, tr := range t.Triggers {
			if tr == "boot" {
				trig = append(trig, "ao ligar o computador")
			} else {
				trig = append(trig, "ao entrar na conta")
			}
		}
		it.Trigger = strings.Join(dedupe(trig), " e ")
		if len(t.Actions) > 0 {
			exe := strings.Trim(expandEnv(t.Actions[0].Exe), `"`)
			it.Command = strings.TrimSpace(t.Actions[0].Exe + " " + t.Actions[0].Args)
			it.Path, it.FileState = resolveExe(exe)
		} else {
			it.FileState = "unknown"
			it.Command = "(ação que não abre um programa)"
		}
		it.CanRemove = it.FileState == "missing"
		items = append(items, it)
	}

	for _, s := range ps.Services {
		path, state := resolveCommand(s.Path)
		if path == "" {
			continue
		}
		lp := strings.ToLower(path)
		if strings.HasSuffix(lp, `\svchost.exe`) {
			continue // serviços hospedados do próprio Windows
		}
		it := StartupItem{
			ID: "svc|" + s.Name, Name: firstNonEmpty(s.Display, s.Name), Command: s.Path, Path: path, FileState: state,
			Source: "service", Location: "Serviço · " + s.Name, Scope: "machine", Enabled: true, Running: strings.EqualFold(s.State, "Running"),
			Note: strings.TrimSpace(s.Desc), Trigger: "ao ligar o computador",
		}
		if s.Delayed {
			it.Trigger = "pouco depois de ligar (atraso automático)"
		}
		items = append(items, it)
	}

	running := runningExePaths()
	approvedCache := map[string]map[string][]byte{}
	for i := range items {
		it := &items[i]
		if it.Path != "" && it.FileState == "ok" {
			it.Publisher, it.Description = fileVersionStrings(it.Path)
		}
		it.Microsoft = strings.Contains(strings.ToLower(it.Publisher), "microsoft")
		if it.Source != "task" && it.Source != "service" && it.Path != "" {
			it.Running = running[strings.ToLower(it.Path)]
		}
		if it.Source == "run" || it.Source == "folder" {
			it.Enabled = true
			key := fmt.Sprint(it.regRoot) + "|" + it.approved
			m, ok := approvedCache[key]
			if !ok {
				m = readApproved(it.regRoot, it.approved)
				approvedCache[key] = m
			}
			if b, ok := m[strings.ToLower(it.value)]; ok && len(b) > 0 && b[0]&1 == 1 {
				it.Enabled = false
				if len(b) >= 12 {
					it.DisabledAt = approvedTime(b[4:12], time.Now())
				}
			}
			it.CanRemove = it.FileState == "missing"
		}
	}
	// serviços: só os de terceiros (os do Windows são essenciais e não entram aqui)
	out := items[:0]
	for _, it := range items {
		if it.Source == "service" && (it.Microsoft || (it.Publisher == "" && underWindows(it.Path))) {
			continue
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(a, b int) bool { return strings.ToLower(out[a].Name) < strings.ToLower(out[b].Name) })
	res.Items = out
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

func runStartupScript(ctx context.Context, linkFiles []string) (psStartup, error) {
	var ps psStartup
	q := make([]string, len(linkFiles))
	for i, f := range linkFiles {
		q[i] = psq(f)
	}
	dir, err := os.MkdirTemp("", "raiox-")
	if err != nil {
		return ps, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "inicializacao.ps1")
	if err := writeScript(file, "$linkFiles = @("+strings.Join(q, ", ")+")\n"+startupScript); err != nil {
		return ps, err
	}
	c, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, powershellExe(), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.Output()
	if err != nil && c.Err() != nil {
		return ps, errors.New("o Windows demorou demais para responder")
	}
	s := strings.TrimSpace(strings.TrimPrefix(string(out), "\xef\xbb\xbf"))
	if s == "" {
		return ps, errors.New("resposta vazia do Windows")
	}
	if err := json.Unmarshal([]byte(s), &ps); err != nil {
		return ps, fmt.Errorf("resposta inesperada: %v", err)
	}
	return ps, nil
}

func readApproved(root registry.Key, sub string) map[string][]byte {
	m := map[string][]byte{}
	k, err := registry.OpenKey(root, approvedBase+sub, registry.READ|registry.WOW64_64KEY)
	if err != nil {
		return m
	}
	defer k.Close()
	names, _ := k.ReadValueNames(-1)
	for _, n := range names {
		if b, _, err := k.GetBinaryValue(n); err == nil {
			m[strings.ToLower(n)] = b
		}
	}
	return m
}

// approvedTime lê a data de desativação gravada no StartupApproved (FILETIME).
// Alguns programas gravam lixo ali (já apareceu "desde 2185"): datas antes de
// 2000 ou depois de amanhã são ignoradas (0 = data desconhecida).
func approvedTime(b []byte, now time.Time) int64 {
	if len(b) < 8 {
		return 0
	}
	ft := windows.Filetime{LowDateTime: le32(b[0:4]), HighDateTime: le32(b[4:8])}
	t := time.Unix(0, ft.Nanoseconds())
	if t.Year() < 2000 || t.After(now.Add(24*time.Hour)) {
		return 0
	}
	return t.UnixMilli()
}

func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func expandEnv(s string) string {
	if e, err := registry.ExpandString(s); err == nil {
		return e
	}
	return s
}

func underWindows(p string) bool {
	wd, _ := windows.GetWindowsDirectory()
	return wd != "" && strings.HasPrefix(strings.ToLower(p), strings.ToLower(wd)+`\`)
}

// resolveExe localiza um executável; "missing" só quando o caminho é completo
// e com certeza não existe.
func resolveExe(exe string) (string, string) {
	exe = strings.TrimSpace(exe)
	if exe == "" {
		return "", "unknown"
	}
	if !filepath.IsAbs(exe) {
		if p, err := exec.LookPath(exe); err == nil {
			return p, "ok"
		}
		return exe, "unknown"
	}
	if pathMissing(exe) {
		return exe, "missing"
	}
	return exe, "ok"
}

// resolveCommand descobre o arquivo que uma linha de comando abre.
func resolveCommand(cmd string) (string, string) {
	s := strings.TrimSpace(expandEnv(cmd))
	if s == "" {
		return "", "unknown"
	}
	var exe, args string
	if e, a, err := splitCommandLine(s); err == nil {
		exe, args = e, a
	} else {
		// não achou: descobre o caminho pretendido para dizer se ele falta
		if s[0] == '"' {
			if end := strings.IndexByte(s[1:], '"'); end > 0 {
				return resolveExe(s[1 : end+1])
			}
			return "", "unknown"
		}
		lower := strings.ToLower(s)
		if i := strings.Index(lower, ".exe"); i > 0 {
			return resolveExe(s[:i+4])
		}
		if f := strings.Fields(s); len(f) > 0 {
			return resolveExe(f[0])
		}
		return "", "unknown"
	}
	path, state := resolveExe(exe)
	// rundll32 arquivo.dll,Função: o que importa é a DLL
	if b := strings.ToLower(filepath.Base(path)); b == "rundll32.exe" && args != "" {
		dll := strings.TrimSpace(args)
		if i := strings.IndexByte(dll, ','); i > 0 {
			dll = dll[:i]
		}
		dll = strings.Trim(strings.TrimSpace(dll), `"`)
		if filepath.IsAbs(dll) {
			return resolveExe(dll)
		}
	}
	return path, state
}

// runningExePaths lista os executáveis abertos (caminho completo, minúsculo).
func runningExePaths() map[string]bool {
	out := map[string]bool{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	buf := make([]uint16, windows.MAX_LONG_PATH)
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pe.ProcessID)
		if err != nil {
			continue
		}
		n := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
			out[strings.ToLower(windows.UTF16ToString(buf[:n]))] = true
		}
		windows.CloseHandle(h)
	}
	return out
}

// fileVersionStrings lê a empresa e a descrição gravadas no arquivo.
func fileVersionStrings(path string) (company, desc string) {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size == 0 {
		return
	}
	buf := make([]byte, size)
	if windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&buf[0])) != nil {
		return
	}
	var p unsafe.Pointer
	var l uint32
	var langs []string
	if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&p), &l) == nil && l >= 4 {
		tr := unsafe.Slice((*uint16)(p), l/2)
		for i := 0; i+1 < len(tr); i += 2 {
			langs = append(langs, fmt.Sprintf("%04x%04x", tr[i], tr[i+1]))
		}
	}
	langs = append(langs, "040904b0", "040904e4", "04090000", "041604b0")
	get := func(key string) string {
		for _, lang := range langs {
			var vp unsafe.Pointer
			var vl uint32
			if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\StringFileInfo\`+lang+`\`+key, unsafe.Pointer(&vp), &vl) == nil && vl > 0 {
				if v := strings.TrimSpace(windows.UTF16PtrToString((*uint16)(vp))); v != "" {
					return v
				}
			}
		}
		return ""
	}
	return get("CompanyName"), get("FileDescription")
}

// ---------- ativar / desativar ----------

func approvedData(enable bool) []byte {
	b := make([]byte, 12)
	if enable {
		b[0] = 2
		return b
	}
	b[0] = 3
	ft := windows.NsecToFiletime(time.Now().UnixNano())
	for i := 0; i < 4; i++ {
		b[4+i] = byte(ft.LowDateTime >> (8 * i))
		b[8+i] = byte(ft.HighDateTime >> (8 * i))
	}
	return b
}

func psBytes(b []byte) string {
	s := make([]string, len(b))
	for i, v := range b {
		s[i] = fmt.Sprint(v)
	}
	return "([byte[]](" + strings.Join(s, ",") + "))"
}

// SetStartupEnabled ativa ou desativa uma entrada do jeito do Gerenciador de
// Tarefas (StartupApproved) ou, para tarefas, pelo Agendador. Reversível.
func SetStartupEnabled(it StartupItem, enable bool, logRoot string) error {
	switch it.Source {
	case "run", "folder":
		if it.Source == "run" {
			k, err := registry.OpenKey(it.regRoot, it.regSub, registry.QUERY_VALUE|it.regAccess)
			if err != nil {
				return errors.New("a entrada não existe mais; atualize a lista")
			}
			_, _, err = k.GetStringValue(it.value)
			k.Close()
			if err != nil {
				return errors.New("a entrada não existe mais; atualize a lista")
			}
		} else if _, err := os.Lstat(it.file); err != nil {
			return errors.New("o atalho não existe mais; atualize a lista")
		}
		data := approvedData(enable)
		if it.regRoot == registry.CURRENT_USER {
			k, _, err := registry.CreateKey(registry.CURRENT_USER, approvedBase+it.approved, registry.SET_VALUE)
			if err != nil {
				return fmt.Errorf("não foi possível gravar no registro: %v", err)
			}
			defer k.Close()
			return k.SetBinaryValue(it.value, data)
		}
		script := fmt.Sprintf(`$k = %s
if (-not (Test-Path -LiteralPath $k)) { New-Item -Path $k -Force | Out-Null }
try { New-ItemProperty -LiteralPath $k -Name %s -PropertyType Binary -Value %s -Force | Out-Null; Add-Res 'x' $true '' '' } catch { Add-Res 'x' $false $_.Exception.Message '' }
`, psq(`HKLM:\`+approvedBase+it.approved), psq(it.value), psBytes(data))
		return runElevatedSteps(script, logRoot, "inicializacao", "a alteração da inicialização")
	case "task":
		verb := "Disable-ScheduledTask"
		if enable {
			verb = "Enable-ScheduledTask"
		}
		script := fmt.Sprintf("try { %s -TaskPath %s -TaskName %s -ErrorAction Stop | Out-Null; Add-Res 'x' $true '' '' } catch { Add-Res 'x' $false $_.Exception.Message '' }\n", verb, psq(it.taskPath), psq(it.taskName))
		// primeiro sem administrador (tarefas da sua conta); se o Windows recusar, pede
		if r, err := runHiddenScript(psResultHelpers+"$ErrorActionPreference = 'Continue'\n"+script+"Save-Res $out\n", time.Minute, "a alteração da tarefa"); err == nil && r["x"].OK {
			return nil
		}
		return runElevatedSteps(script, logRoot, "inicializacao", "a alteração da tarefa")
	}
	return errors.New("esta entrada não pode ser alterada por aqui")
}

// runElevatedSteps roda passos com Add-Res 'x' pedindo administrador.
func runElevatedSteps(body, logRoot, name, what string) error {
	dir, err := makeLogDir(logRoot, name)
	if err != nil {
		return err
	}
	out := filepath.Join(dir, "resultado.json")
	script := filepath.Join(dir, "script.ps1")
	if err := writeScript(script, psResultHelpers+"$ErrorActionPreference = 'Continue'\n$out = "+psq(out)+"\n"+body+"Save-Res $out\n"); err != nil {
		return err
	}
	if err := runPowerShellFileFor(script, true, 3*time.Minute, what); err != nil {
		return err
	}
	r, err := readScriptResults(out)
	if err != nil {
		return err
	}
	for _, v := range r {
		if !v.OK {
			return errors.New("o Windows recusou: " + cleanPSError(v.Msg))
		}
	}
	return nil
}

// ---------- remover entradas inválidas ----------

// StartupOutcome é o resultado de remover uma entrada.
type StartupOutcome struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Note   string `json:"note"`
	Backup string `json:"backup"`
}

// StartupRemoveResult resume a remoção.
type StartupRemoveResult struct {
	Removed   int              `json:"removed"`
	Failed    int              `json:"failed"`
	Items     []StartupOutcome `json:"items"`
	BackupDir string           `json:"backupDir"`
	OpID      string           `json:"opId"`
}

func (it StartupItem) keyDisplay() string {
	for _, rk := range runKeys {
		if rk.root == it.regRoot && rk.access == it.regAccess && rk.sub == it.regSub {
			return rk.display
		}
	}
	return ""
}

// regFileValue monta um .reg com um único valor (formato do Regedit).
func regFileValue(key, name, data string, expand bool) []byte {
	esc := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) }
	var b strings.Builder
	b.WriteString("Windows Registry Editor Version 5.00\r\n\r\n[" + key + "]\r\n\"" + esc(name) + "\"=")
	if expand {
		u := utf16.Encode([]rune(data + "\x00"))
		hex := make([]string, 0, len(u)*2)
		for _, c := range u {
			hex = append(hex, fmt.Sprintf("%02x", byte(c)), fmt.Sprintf("%02x", byte(c>>8)))
		}
		b.WriteString("hex(2):" + strings.Join(hex, ","))
	} else {
		b.WriteString("\"" + esc(data) + "\"")
	}
	b.WriteString("\r\n\r\n")
	u := utf16.Encode([]rune(b.String()))
	out := []byte{0xFF, 0xFE}
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

// regFileKey converte HKCU\... / HKLM\... no nome longo; HKCU vira
// HKEY_USERS\<SID>, que continua certo se o UAC for aprovado por outra conta.
func regFileKey(display, sid string) string {
	switch {
	case strings.HasPrefix(display, `HKCU\`) && sid != "":
		return `HKEY_USERS\` + sid + display[4:]
	case strings.HasPrefix(display, `HKCU\`):
		return `HKEY_CURRENT_USER` + display[4:]
	case strings.HasPrefix(display, `HKLM\`):
		return `HKEY_LOCAL_MACHINE` + display[4:]
	}
	return display
}

// deadTaskPS apaga uma tarefa agendada inválida: confere de novo que o
// programa dela não existe, grava a tarefa num .xml (para recriá-la pelo
// Histórico) e só então a apaga.
const deadTaskPS = `function Remove-DeadTask($id, $path, $name, $bak) {
  try {
    $t = Get-ScheduledTask -TaskPath $path -TaskName $name -ErrorAction Stop
    $a = @($t.Actions | Where-Object { $_.Execute }) | Select-Object -First 1
    if ($a) {
      $exe = [Environment]::ExpandEnvironmentVariables(([string]$a.Execute).Trim().Trim('"'))
      if ([IO.Path]::IsPathRooted($exe) -and (Test-Path -LiteralPath $exe)) { Add-Res $id $false 'O programa da tarefa voltou a existir; ela foi mantida.' ''; return }
    }
    $x = Export-ScheduledTask -TaskPath $path -TaskName $name -ErrorAction Stop
    [IO.File]::WriteAllText($bak, $x, [Text.Encoding]::Unicode)
    if (-not (Test-Path -LiteralPath $bak) -or (Get-Item -LiteralPath $bak).Length -lt 32) { Add-Res $id $false 'A cópia de segurança não foi gravada; a tarefa foi mantida.' ''; return }
    Unregister-ScheduledTask -TaskPath $path -TaskName $name -Confirm:$false -ErrorAction Stop
    if (Get-ScheduledTask -TaskPath $path -TaskName $name -ErrorAction SilentlyContinue) { Add-Res $id $false 'A tarefa continua existindo.' ''; return }
    Add-Res $id $true '' $bak
  } catch [Microsoft.Management.Infrastructure.CimException] {
    if (-not (Get-ScheduledTask -TaskPath $path -TaskName $name -ErrorAction SilentlyContinue)) { Add-Res $id $true 'A tarefa já não existia.' ''; return }
    Add-Res $id $false $_.Exception.Message ''
  } catch { Add-Res $id $false $_.Exception.Message '' }
}
`

// RemoveInvalidStartup remove entradas que apontam para arquivos que não
// existem mais. Valores do registro ganham uma cópia .reg antes; atalhos vão
// para a Lixeira. Tudo fica no Histórico.
func RemoveInvalidStartup(items []StartupItem, j *Journal, backupRoot, logRoot string) (StartupRemoveResult, error) {
	var res StartupRemoveResult
	if len(items) == 0 {
		return res, errors.New("nenhuma entrada escolhida")
	}
	backupDir := filepath.Join(backupRoot, time.Now().Format("20060102-150405")+"-inicializacao")
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return res, fmt.Errorf("não foi possível criar a pasta das cópias de segurança: %v", err)
	}
	res.BackupDir = backupDir
	sid := currentUserSID()

	type pending struct {
		it      StartupItem
		backup  string
		elevate bool
	}
	var todo []pending
	var elevated, plain strings.Builder // scripts com e sem administrador
	n := 0
	for _, it := range items {
		out := StartupOutcome{ID: it.ID, Name: it.Name}
		// confere de novo: só remove se o arquivo continua faltando
		switch it.Source {
		case "run":
			k, err := registry.OpenKey(it.regRoot, it.regSub, registry.QUERY_VALUE|it.regAccess)
			if err != nil {
				out.Note = "A entrada já não existia."
				out.OK = true
				res.Items = append(res.Items, out)
				continue
			}
			data, typ, err := k.GetStringValue(it.value)
			k.Close()
			if err != nil {
				out.OK, out.Note = true, "A entrada já não existia."
				res.Items = append(res.Items, out)
				continue
			}
			if _, st := resolveCommand(data); st != "missing" {
				out.Note = "O arquivo voltou a existir; a entrada foi mantida."
				res.Failed++
				res.Items = append(res.Items, out)
				continue
			}
			n++
			bak := filepath.Join(backupDir, fmt.Sprintf("%02d-%s.reg", n, safeName(it.value)))
			if err := os.WriteFile(bak, regFileValue(regFileKey(it.keyDisplay(), sid), it.value, data, typ == registry.EXPAND_SZ), 0o600); err != nil {
				out.Note = "A cópia de segurança falhou; a entrada foi mantida."
				res.Failed++
				res.Items = append(res.Items, out)
				continue
			}
			p := pending{it: it, backup: bak, elevate: it.regRoot != registry.CURRENT_USER}
			if p.elevate {
				fmt.Fprintf(&elevated, "$o = & $reg delete %s /v %s /f 2>&1\nif ($LASTEXITCODE -eq 0) { Add-Res %s $true '' '' } else { Add-Res %s $false (($o | Out-String).Trim()) '' }\n",
					psq(it.keyDisplay()), psq(it.value), psq(it.ID), psq(it.ID))
			}
			todo = append(todo, p)
		case "folder":
			if _, err := os.Lstat(it.file); err != nil {
				out.OK, out.Note = true, "O atalho já não existia."
				res.Items = append(res.Items, out)
				continue
			}
			if it.Path == "" || !pathMissing(it.Path) {
				out.Note = "O destino do atalho existe; ele foi mantido."
				res.Failed++
				res.Items = append(res.Items, out)
				continue
			}
			p := pending{it: it, elevate: it.Scope == "machine"}
			if p.elevate {
				fmt.Fprintf(&elevated, "try { Send-RxBin %s; Add-Res %s $true '' '' } catch { Add-Res %s $false $_.Exception.Message '' }\n",
					psq(it.file), psq(it.ID), psq(it.ID))
			}
			todo = append(todo, p)
		case "task":
			if it.Path == "" || !pathMissing(it.Path) {
				out.Note = "O programa da tarefa existe; ela foi mantida."
				res.Failed++
				res.Items = append(res.Items, out)
				continue
			}
			n++
			bak := filepath.Join(backupDir, fmt.Sprintf("%02d-%s.xml", n, safeName(it.taskName)))
			p := pending{it: it, backup: bak, elevate: it.NeedsAdmin}
			b := &plain
			if p.elevate {
				b = &elevated
			}
			fmt.Fprintf(b, "Remove-DeadTask %s %s %s %s\n", psq(it.ID), psq(it.taskPath), psq(it.taskName), psq(bak))
			todo = append(todo, p)
		default:
			out.Note = "Este tipo de entrada não é removido por aqui."
			res.Failed++
			res.Items = append(res.Items, out)
		}
	}

	results := map[string]scriptResult{}
	runScript := func(lines string, elevate bool) error {
		dir, err := makeLogDir(logRoot, "inicializacao")
		if err != nil {
			return err
		}
		suffix := ""
		if elevate {
			suffix = "-admin"
		}
		out := filepath.Join(dir, "resultado"+suffix+".json")
		script := filepath.Join(dir, "remover"+suffix+".ps1")
		body := psPrelude + "Add-Type -AssemblyName Microsoft.VisualBasic\n" + deadTaskPS + lines + "Save-Res " + psq(out) + "\n"
		if err := writeScript(script, body); err != nil {
			return err
		}
		if err := runPowerShellFileFor(script, elevate, 3*time.Minute, "a remoção"); err != nil {
			return err
		}
		r, err := readScriptResults(out)
		if err != nil {
			return err
		}
		for k, v := range r {
			results[k] = v
		}
		return nil
	}
	if plain.Len() > 0 {
		if err := runScript(plain.String(), false); err != nil {
			return res, err
		}
	}
	if elevated.Len() > 0 {
		if err := runScript(elevated.String(), true); err != nil {
			return res, err
		}
	}

	var w *OpWriter
	if j != nil {
		w, _ = j.Begin(OpHeader{Type: "startup", Folder: "Inicialização do Windows", Description: "Inicialização: entradas inválidas removidas"})
		if w != nil {
			defer w.Close()
			res.OpID = w.ID
		}
	}
	for _, p := range todo {
		out := StartupOutcome{ID: p.it.ID, Name: p.it.Name, Backup: p.backup}
		var err error
		if p.elevate || p.it.Source == "task" {
			if r, ok := results[p.it.ID]; !ok {
				err = errors.New("o item não foi processado")
			} else if !r.OK {
				err = errors.New(cleanPSError(r.Msg))
			} else if r.Msg != "" {
				out.Note = r.Msg
			}
		} else if p.it.Source == "run" {
			k, e := registry.OpenKey(registry.CURRENT_USER, p.it.regSub, registry.SET_VALUE)
			if e == nil {
				err = k.DeleteValue(p.it.value)
				k.Close()
			} else {
				err = e
			}
		} else {
			err = shellRecycle(p.it.file)
		}
		// confere de verdade (as tarefas são conferidas pelo próprio script)
		if err == nil && p.it.Source != "task" {
			if p.it.Source == "run" {
				if k, e := registry.OpenKey(p.it.regRoot, p.it.regSub, registry.QUERY_VALUE|p.it.regAccess); e == nil {
					if _, _, e := k.GetStringValue(p.it.value); e == nil {
						err = errors.New("a entrada continua existindo")
					}
					k.Close()
				}
			} else if _, e := os.Lstat(p.it.file); e == nil {
				err = errors.New("o atalho continua no lugar")
			}
		}
		if err != nil {
			out.Note = err.Error()
			res.Failed++
		} else {
			out.OK = true
			res.Removed++
			if w != nil {
				switch p.it.Source {
				case "run":
					_ = w.Append(OpEntry{Kind: "regdelete", From: p.it.keyDisplay(), Kept: p.it.value, To: p.backup, Note: "value"})
				case "task":
					who := "user"
					if p.elevate {
						who = "admin"
					}
					if !pathMissing(p.backup) { // sem cópia, a tarefa já não existia
						_ = w.Append(OpEntry{Kind: "taskdelete", From: p.it.taskPath, Kept: p.it.taskName, To: p.backup, Note: who})
					}
				default:
					_ = w.Append(OpEntry{Kind: "trash", From: p.it.file})
				}
			}
		}
		res.Items = append(res.Items, out)
	}
	return res, nil
}

// undoStartup reimporta os valores removidos e recria as tarefas agendadas
// apagadas (pedindo administrador se algum item for do sistema). Atalhos
// voltam pela Lixeira.
func (j *Journal) undoStartup(id string, h OpHeader, entries []OpEntry) (UndoResult, error) {
	sum := summarize(h, entries)
	res := UndoResult{Trashed: sum.Trashed}
	undone := map[int]bool{}
	for _, e := range entries {
		if e.Kind == "undo" {
			undone[e.Ref] = true
		}
	}
	valueExists := func(loc regLoc, name string) bool {
		k, err := registry.OpenKey(loc.root, loc.sub, registry.QUERY_VALUE|loc.access)
		if err != nil {
			return false
		}
		defer k.Close()
		_, _, err = k.GetValue(name, nil)
		return err == nil
	}
	type todo struct {
		e   OpEntry
		loc regLoc
	}
	var list []todo
	elevate := false
	for _, e := range entries {
		if (e.Kind != "regdelete" && e.Kind != "taskdelete") || undone[e.Seq] {
			continue
		}
		if e.Kind == "taskdelete" {
			if pathMissing(e.To) {
				res.Skipped++
				res.Items = append(res.Items, UndoOutcome{From: e.To, To: "Tarefa agendada " + e.From + e.Kept, Status: "skipped", Note: "A cópia de segurança não foi encontrada: " + e.To})
				continue
			}
			list = append(list, todo{e: e})
			elevate = elevate || e.Note == "admin"
			continue
		}
		out := UndoOutcome{From: e.To, To: e.From + ` › ` + e.Kept}
		loc, ok := regLocFromDisplay(e.From)
		switch {
		case !ok:
			out.Status, out.Note = "skipped", "Caminho inválido."
		case valueExists(loc, e.Kept):
			out.Status, out.Note = "skipped", "A entrada já existe de novo; ela não foi sobrescrita."
		case pathMissing(e.To):
			out.Status, out.Note = "skipped", "A cópia de segurança não foi encontrada: "+e.To
		default:
			list = append(list, todo{e, loc})
			elevate = elevate || loc.root != registry.CURRENT_USER
			continue
		}
		res.Skipped++
		res.Items = append(res.Items, out)
	}
	if len(list) == 0 {
		return res, nil
	}
	dir := filepath.Dir(list[0].e.To)
	resultFile := filepath.Join(dir, "restauracao-"+time.Now().Format("150405")+".json")
	var b strings.Builder
	b.WriteString(psPrelude)
	for i, t := range list {
		if t.e.Kind == "taskdelete" {
			fmt.Fprintf(&b, "if (Get-ScheduledTask -TaskPath %[2]s -TaskName %[3]s -ErrorAction SilentlyContinue) { Add-Res '%[4]d' $false 'A tarefa já existe de novo; ela não foi sobrescrita.' '' } else { try { Register-ScheduledTask -Xml ([IO.File]::ReadAllText(%[1]s)) -TaskPath %[2]s -TaskName %[3]s -ErrorAction Stop | Out-Null; Add-Res '%[4]d' $true '' '' } catch { Add-Res '%[4]d' $false $_.Exception.Message '' } }\n",
				psq(t.e.To), psq(t.e.From), psq(t.e.Kept), i)
			continue
		}
		fmt.Fprintf(&b, "$o = & $reg import %s 2>&1\nif ($LASTEXITCODE -eq 0) { Add-Res '%d' $true '' '' } else { Add-Res '%d' $false (($o | Out-String).Trim()) '' }\n", psq(t.e.To), i, i)
	}
	fmt.Fprintf(&b, "Save-Res %s\n", psq(resultFile))
	script := filepath.Join(dir, "restauracao.ps1")
	if err := writeScript(script, b.String()); err != nil {
		return res, err
	}
	if err := runPowerShellFile(script, elevate); err != nil {
		return res, err
	}
	results, err := readScriptResults(resultFile)
	if err != nil {
		return res, err
	}
	w, err := j.reopen(id, entries)
	if err != nil {
		return res, err
	}
	defer w.Close()
	for i, t := range list {
		task := t.e.Kind == "taskdelete"
		out := UndoOutcome{From: t.e.To, To: t.e.From + ` › ` + t.e.Kept}
		if task {
			out.To = "Tarefa agendada " + t.e.From + t.e.Kept
		}
		r := results[fmt.Sprint(i)]
		if r.OK && (task || valueExists(t.loc, t.e.Kept)) {
			out.Status = "restored"
			res.Restored++
			note := "Entrada reimportada da cópia de segurança."
			if task {
				note = "Tarefa recriada da cópia de segurança."
			}
			_ = w.Append(OpEntry{Kind: "undo", Ref: t.e.Seq, From: t.e.To, To: t.e.From, Note: note})
		} else {
			out.Status, out.Note = "skipped", firstNonEmpty(r.Msg, "A entrada não foi restaurada.")
			res.Skipped++
		}
		res.Items = append(res.Items, out)
	}
	return res, nil
}

// StartupIcon devolve o ícone do arquivo que a entrada abre ("" se não houver).
func StartupIcon(it StartupItem) string {
	if it.Path == "" || it.FileState != "ok" {
		return ""
	}
	if b, err := extractIconPNG(it.Path, 0); err == nil {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
	}
	return ""
}
