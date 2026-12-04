package core

// Reparo do Windows Update: os passos que resolvem os erros mais comuns de
// download (0x80240034, 0x8024200D…) e de componentes (0x800F081F…), numa
// janela de administrador que fica aberta para você acompanhar:
//
//  1. para os serviços do Windows Update;
//  2. guarda o cache (SoftwareDistribution e catroot2) renomeando as pastas,
//     sem apagar nada; o Windows cria pastas novas;
//  3. liga os serviços de novo;
//  4. DISM /RestoreHealth (conserta o repositório de componentes);
//  5. SFC /scannow (troca arquivos do sistema corrompidos).
//
// O script é fixo (nada vem da interface) e roda pelo carregador que confere a
// impressão digital antes (elevated.go). Ele grava o andamento em
// resultado.json depois de cada etapa, e a tela lê esse arquivo.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// wuRepairSuffix marca as pastas de cada reparo dentro da pasta "sistema".
const wuRepairSuffix = "-windows-update"

// WURepairStep é uma etapa do reparo.
type WURepairStep struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"` // wait | run | ok | warn | fail
	Note  string `json:"note"`
}

// WURepairStatus é o andamento (ou o resultado) do último reparo.
type WURepairStatus struct {
	Dir      string         `json:"dir"`
	Started  int64          `json:"started"`  // ms
	Finished int64          `json:"finished"` // ms; 0 enquanto roda
	Done     bool           `json:"done"`
	Steps    []WURepairStep `json:"steps"`
	Renamed  []string       `json:"renamed"` // pastas antigas guardadas
	// Stale: não terminou e o arquivo não muda há muito tempo (a janela foi
	// fechada no meio, ou o computador foi desligado).
	Stale bool `json:"stale"`
}

var wuRepairSteps = []WURepairStep{
	{Key: "stop", Title: "Parar os serviços do Windows Update"},
	{Key: "cache", Title: "Guardar o cache antigo do Windows Update"},
	{Key: "start", Title: "Ligar os serviços de novo"},
	{Key: "dism", Title: "Reparar a imagem do Windows (DISM)"},
	{Key: "sfc", Title: "Verificar os arquivos do sistema (SFC)"},
}

// buildWURepairScript monta o script (PowerShell 5.1, UTF-8 com BOM).
func buildWURepairScript(resultFile string) string {
	var steps []string
	for _, s := range wuRepairSteps {
		steps = append(steps, fmt.Sprintf("[ordered]@{ key = %s; title = %s; state = 'wait'; note = '' }", psq(s.Key), psq(s.Title)))
	}
	return `$ErrorActionPreference = 'Continue'
$Host.UI.RawUI.WindowTitle = 'Raio-X: Reparo do Windows Update'
$out = ` + psq(resultFile) + `
function Now-Ms { [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds() }
$res = [ordered]@{ started = (Now-Ms); finished = 0; done = $false; renamed = @(); steps = @(` + strings.Join(steps, ", ") + `) }
function Save-Res { [IO.File]::WriteAllText($out, ($res | ConvertTo-Json -Depth 5), [Text.UTF8Encoding]::new($false)) }
function Set-Step([int]$i, [string]$state, [string]$note) {
  $res.steps[$i].state = $state; $res.steps[$i].note = $note; Save-Res
  $color = @{ run = 'Cyan'; ok = 'Green'; warn = 'Yellow'; fail = 'Red' }[$state]
  if ($state -eq 'run') {
    Write-Host ''; Write-Host ('[{0}/5] {1}' -f ($i + 1), $res.steps[$i].title) -ForegroundColor $color
    if ($note) { Write-Host ('      ' + $note) -ForegroundColor Gray }
  } elseif ($note) { Write-Host ('      ' + $note) -ForegroundColor $color }
}
Save-Res
Write-Host 'Reparo do Windows Update (Raio-X do Disco)' -ForegroundColor White
Write-Host 'Seus arquivos pessoais e programas não são alterados. Leva de 20 a 60 minutos.'
Write-Host 'Não feche esta janela até o fim.'

$svc = 'wuauserv', 'bits', 'cryptsvc', 'msiserver'

# 1. Parar os serviços (o Windows Update às vezes religa sozinho: tenta de novo)
Set-Step 0 'run' ''
$left = @()
for ($try = 0; $try -lt 15; $try++) {
  foreach ($s in $svc) { Stop-Service -Name $s -Force -ErrorAction SilentlyContinue }
  $left = @($svc | Where-Object { (Get-Service -Name $_ -ErrorAction SilentlyContinue).Status -eq 'Running' })
  if (-not $left.Count) { break }
  Start-Sleep -Seconds 2
}
if ($left.Count) { Set-Step 0 'warn' ('Ainda rodando: ' + ($left -join ', ') + '. O reparo continua mesmo assim.') } else { Set-Step 0 'ok' 'Serviços parados.' }

# 2. Guardar o cache renomeando as pastas (nada é apagado)
Set-Step 1 'run' ''
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$notes = @(); $failed = $false
foreach ($p in (Join-Path $env:SystemRoot 'SoftwareDistribution'), (Join-Path $env:SystemRoot 'System32\catroot2')) {
  if (-not (Test-Path -LiteralPath $p)) { $notes += ((Split-Path $p -Leaf) + ' não existia'); continue }
  $new = (Split-Path $p -Leaf) + '.raiox-' + $stamp
  try {
    Rename-Item -LiteralPath $p -NewName $new -ErrorAction Stop
    $res.renamed += (Join-Path (Split-Path $p -Parent) $new)
    $notes += ((Split-Path $p -Leaf) + ' → ' + $new)
  } catch { $failed = $true; $notes += ((Split-Path $p -Leaf) + ': ' + $_.Exception.Message) }
}
if ($failed) { Set-Step 1 'warn' ($notes -join ' · ') } else { Set-Step 1 'ok' ($notes -join ' · ') }

# 3. Ligar os serviços de novo
Set-Step 2 'run' ''
foreach ($s in 'cryptsvc', 'bits', 'wuauserv') { Start-Service -Name $s -ErrorAction SilentlyContinue }
$down = @('cryptsvc', 'bits', 'wuauserv' | Where-Object { (Get-Service -Name $_ -ErrorAction SilentlyContinue).Status -ne 'Running' })
if ($down.Count) { Set-Step 2 'warn' ('Não ligaram agora: ' + ($down -join ', ') + '. O Windows liga sozinho quando precisar.') } else { Set-Step 2 'ok' 'Serviços ligados.' }

# 4. DISM
Set-Step 3 'run' 'Pode levar de 10 a 30 minutos e parecer parado em alguns por cento.'
& (Join-Path $env:SystemRoot 'System32\dism.exe') /Online /Cleanup-Image /RestoreHealth
$code = $LASTEXITCODE
if ($code -eq 0) { Set-Step 3 'ok' 'A imagem do Windows foi verificada e reparada.' }
else { Set-Step 3 'fail' ('O DISM terminou com o código ' + $code + '. Veja a mensagem acima; sem internet ele não consegue baixar as peças boas.') }

# 5. SFC
Set-Step 4 'run' 'Pode levar de 5 a 20 minutos.'
& (Join-Path $env:SystemRoot 'System32\sfc.exe') /scannow
$code = $LASTEXITCODE
if ($code -eq 0) { Set-Step 4 'ok' 'Os arquivos do sistema foram verificados.' }
else { Set-Step 4 'warn' ('O SFC terminou com o código ' + $code + '. Veja a mensagem acima (às vezes ele só pede para reiniciar).') }

$res.finished = (Now-Ms); $res.done = $true; Save-Res
Write-Host ''
Write-Host 'Pronto. Agora reinicie o computador e, em Configurações › Windows Update, clique em Tentar novamente.' -ForegroundColor Green
Write-Host 'O resultado também aparece no Raio-X, em Ferramentas do Windows.'
Write-Host ''
Read-Host 'Pressione Enter para fechar esta janela' | Out-Null
`
}

// visibleElevatedParams roda o carregador numa janela visível, que espera o
// Enter no fim para você ler o resultado.
func visibleElevatedParams(loader string) string {
	return `-NoProfile -ExecutionPolicy Bypass -Command "` + loader + `"`
}

// StartWindowsUpdateRepair grava o script numa pasta nova dentro de logRoot e
// abre a janela de administrador (o próprio Windows pede a permissão). Não
// espera terminar: o andamento vem por WindowsUpdateRepairStatus.
func StartWindowsUpdateRepair(logRoot string) (WURepairStatus, error) {
	if cur, err := WindowsUpdateRepairStatus(logRoot); err == nil && cur != nil && !cur.Done && !cur.Stale {
		return *cur, errors.New("já há um reparo do Windows Update rodando; acompanhe na janela dele")
	}
	dir := filepath.Join(logRoot, time.Now().Format("20060102-150405")+wuRepairSuffix)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return WURepairStatus{}, fmt.Errorf("não foi possível criar a pasta do reparo: %v", err)
	}
	script := filepath.Join(dir, "reparo.ps1")
	result := filepath.Join(dir, "resultado.json")
	if err := writeScript(script, buildWURepairScript(result)); err != nil {
		return WURepairStatus{}, err
	}
	loader, err := elevatedLoader(script, scriptHash(script))
	if err != nil {
		return WURepairStatus{}, err
	}
	h, err := shellExecuteProc("runas", powershellExe(), visibleElevatedParams(loader), windows.SW_SHOWNORMAL)
	if err != nil {
		os.RemoveAll(dir) // pasta criada agora, sem nada rodado
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return WURepairStatus{}, errors.New("o reparo foi cancelado no aviso de administrador do Windows; nada foi alterado")
		}
		return WURepairStatus{}, fmt.Errorf("não foi possível pedir permissão de administrador: %v", err)
	}
	if h != 0 {
		windows.CloseHandle(h)
	}
	st := WURepairStatus{Dir: dir, Started: time.Now().UnixMilli(), Steps: append([]WURepairStep(nil), wuRepairSteps...)}
	for i := range st.Steps {
		st.Steps[i].State = "wait"
	}
	return st, nil
}

// wuRepairStale: sem mudança no arquivo por esse tempo, o reparo não está
// mais rodando (o DISM mais lento grava a cada etapa, não a cada minuto, por
// isso o limite é folgado).
const wuRepairStale = 3 * time.Hour

// WindowsUpdateRepairStatus lê o reparo mais recente (nil se nunca rodou).
func WindowsUpdateRepairStatus(logRoot string) (*WURepairStatus, error) {
	entries, err := os.ReadDir(logRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), wuRepairSuffix) {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dirs))) // nome começa pela data
	for _, d := range dirs {
		dir := filepath.Join(logRoot, d)
		p := filepath.Join(dir, "resultado.json")
		b, err := os.ReadFile(p)
		if err != nil {
			continue // aviso de administrador recusado ou ainda não começou
		}
		var st WURepairStatus
		if err := json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\xef\xbb\xbf")), &st); err != nil {
			continue
		}
		st.Dir = dir
		if !st.Done {
			if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > wuRepairStale {
				st.Stale = true
			}
		}
		return &st, nil
	}
	return nil, nil
}

// ---------- pastas antigas do cache ----------

// WUOldCache é uma pasta do cache guardada por um reparo
// (SoftwareDistribution.raiox-<data> ou catroot2.raiox-<data>).
type WUOldCache struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"` // SoftwareDistribution | catroot2
	Size  int64  `json:"size"`
	Files int    `json:"files"`
	Saved int64  `json:"saved"` // ms: quando o reparo guardou a pasta
	// Live: a pasta nova que o Windows usa existe (sem ela, a antiga não é apagada).
	Live bool `json:"live"`
}

// reOldCache só aceita o nome exato que o reparo dá às pastas.
var reOldCache = regexp.MustCompile(`(?i)^(SoftwareDistribution|catroot2)\.raiox-(\d{8}-\d{6})$`)

// wuWindowsDir é a pasta do Windows (os testes trocam por uma temporária).
var wuWindowsDir = func() string {
	d, err := windows.GetWindowsDirectory()
	if err != nil {
		return `C:\Windows`
	}
	return d
}

// wuCacheParent diz onde fica cada tipo de pasta.
func wuCacheParent(kind string) string {
	if strings.EqualFold(kind, "catroot2") {
		return filepath.Join(wuWindowsDir(), "System32")
	}
	return wuWindowsDir()
}

// ListWUOldCaches procura as pastas antigas que os reparos deixaram (só lê).
func ListWUOldCaches() []WUOldCache {
	var out []WUOldCache
	for _, kind := range []string{"SoftwareDistribution", "catroot2"} {
		parent := wuCacheParent(kind)
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		live := !pathMissing(filepath.Join(parent, kind))
		for _, e := range entries {
			m := reOldCache.FindStringSubmatch(e.Name())
			if m == nil || !strings.EqualFold(m[1], kind) || !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
				continue
			}
			p := filepath.Join(parent, e.Name())
			if isReparse(p) {
				continue
			}
			c := WUOldCache{Path: p, Kind: kind, Live: live}
			if t, err := time.ParseInLocation("20060102-150405", m[2], time.Local); err == nil {
				c.Saved = t.UnixMilli()
			}
			_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil // sem permissão para ler uma parte: conta o resto
				}
				if d.Type()&os.ModeSymlink != 0 {
					return filepath.SkipDir
				}
				if !d.IsDir() {
					if fi, err := d.Info(); err == nil {
						c.Size += fi.Size()
						c.Files++
					}
				}
				return nil
			})
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Saved > out[j].Saved })
	return out
}

func isReparse(p string) bool {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return true
	}
	a, err := windows.GetFileAttributes(u)
	return err != nil || a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// WUOldCacheOutcome é o resultado de cada pasta.
type WUOldCacheOutcome struct {
	Path string `json:"path"`
	OK   bool   `json:"ok"`
	Note string `json:"note"`
	Size int64  `json:"size"`
}

// WUOldCacheResult resume a remoção.
type WUOldCacheResult struct {
	Removed int                 `json:"removed"`
	Failed  int                 `json:"failed"`
	Freed   int64               `json:"freed"`
	Items   []WUOldCacheOutcome `json:"items"`
	LogDir  string              `json:"logDir"`
}

// buildWUOldCacheScript apaga só as pastas da lista, conferindo de novo, já
// como administrador, o nome e que não são links. Usa o rd do Windows, que
// não entra em junções.
func buildWUOldCacheScript(paths []string, resultFile string) string {
	var b strings.Builder
	b.WriteString(psResultHelpers)
	b.WriteString("$ErrorActionPreference = 'Continue'\n$out = " + psq(resultFile) + "\n")
	b.WriteString("$cmd = Join-Path $env:SystemRoot 'System32\\cmd.exe'\n")
	for i, p := range paths {
		id := psq(strconv.Itoa(i))
		fmt.Fprintf(&b, `$p = %s
if (-not (Test-Path -LiteralPath $p)) { Add-Res %s $true 'Já não existia.' '' }
elseif ((Split-Path -Leaf $p) -notmatch '^(SoftwareDistribution|catroot2)\.raiox-\d{8}-\d{6}$') { Add-Res %s $false 'Nome inesperado; a pasta foi preservada.' '' }
elseif ((Get-Item -LiteralPath $p -Force).Attributes -band [IO.FileAttributes]::ReparsePoint) { Add-Res %s $false 'A pasta é um link; foi preservada.' '' }
else {
  & $cmd /d /c rd /s /q "$p" 2>&1 | Out-Null
  if (Test-Path -LiteralPath $p) { Add-Res %s $false 'O Windows não deixou apagar tudo (algum arquivo em uso); tente depois de reiniciar.' '' } else { Add-Res %s $true '' '' }
}
`, psq(p), id, id, id, id, id)
	}
	b.WriteString("Save-Res $out\n")
	return b.String()
}

// DeleteWUOldCaches apaga de vez as pastas antigas escolhidas (precisa de
// administrador). Só aceita pastas que ListWUOldCaches encontrou agora e cuja
// pasta nova o Windows já recriou.
func DeleteWUOldCaches(paths []string, logRoot string) (WUOldCacheResult, error) {
	found := map[string]WUOldCache{}
	for _, c := range ListWUOldCaches() {
		found[strings.ToLower(c.Path)] = c
	}
	var list []WUOldCache
	seen := map[string]bool{}
	for _, p := range paths {
		k := strings.ToLower(filepath.Clean(p))
		c, ok := found[k]
		if !ok {
			return WUOldCacheResult{}, fmt.Errorf("%s não é uma pasta antiga do cache do Windows Update; nada foi apagado", p)
		}
		if !c.Live {
			return WUOldCacheResult{}, fmt.Errorf("a pasta %s nova ainda não existe; mantenha a antiga até o Windows Update rodar de novo", c.Kind)
		}
		if !seen[k] {
			seen[k] = true
			list = append(list, c)
		}
	}
	if len(list) == 0 {
		return WUOldCacheResult{}, errors.New("nenhuma pasta escolhida")
	}
	dir, err := makeLogDir(logRoot, "cache-windows-update")
	if err != nil {
		return WUOldCacheResult{}, err
	}
	res := WUOldCacheResult{LogDir: dir}
	out := filepath.Join(dir, "resultado.json")
	script := filepath.Join(dir, "apagar.ps1")
	ps := make([]string, len(list))
	for i, c := range list {
		ps[i] = c.Path
	}
	if err := writeScript(script, buildWUOldCacheScript(ps, out)); err != nil {
		return res, err
	}
	if err := runPowerShellFileFor(script, true, 10*time.Minute, "a remoção das pastas antigas"); err != nil {
		return res, err
	}
	r, err := readScriptResults(out)
	if err != nil {
		return res, err
	}
	for i, c := range list {
		o := WUOldCacheOutcome{Path: c.Path, Size: c.Size}
		v, ok := r[strconv.Itoa(i)]
		switch {
		case !ok:
			o.Note = "A pasta não foi processada."
		case !pathMissing(c.Path): // confere de verdade, sem confiar só no script
			o.Note = cleanPSError(v.Msg)
			if o.Note == "" {
				o.Note = "A pasta continua existindo."
			}
		default:
			o.OK, o.Note = true, v.Msg
		}
		if o.OK {
			res.Removed++
			res.Freed += c.Size
		} else {
			res.Failed++
		}
		res.Items = append(res.Items, o)
	}
	return res, nil
}

// wuSettingsPages são as páginas de Configurações que a tela pode abrir.
var wuSettingsPages = map[string]string{
	"windowsupdate": "ms-settings:windowsupdate",
	"history":       "ms-settings:windowsupdate-history",
	"recovery":      "ms-settings:recovery",
}

// OpenWindowsUpdateSettings abre uma página fixa de Configurações.
func OpenWindowsUpdateSettings(page string) error {
	uri, ok := wuSettingsPages[page]
	if !ok {
		return errors.New("página de Configurações desconhecida")
	}
	return openURI(uri)
}
