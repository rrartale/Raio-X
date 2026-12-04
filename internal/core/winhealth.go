package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Saúde do Windows para o Check-up: reinicialização pendente, saúde dos discos
// físicos, antivírus e última atualização instalada. Tudo é lido sem
// administrador e nada é alterado.

// DiskHealth é a saúde de um disco físico, como o Windows informa.
type DiskHealth struct {
	Name   string `json:"name"`
	Media  string `json:"media"`  // SSD, HDD ou vazio
	Health string `json:"health"` // Healthy, Warning, Unhealthy, Unknown
	Status string `json:"status"` // OperationalStatus (OK, Degraded…)
	Size   int64  `json:"size"`
}

// AVProduct é um antivírus registrado na Central de Segurança do Windows.
type AVProduct struct {
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	UpToDate bool   `json:"upToDate"`
}

// WinHealth reúne as verificações. Cada parte tem sua nota de erro: uma que
// falha não esconde as outras.
type WinHealth struct {
	RebootPending bool           `json:"rebootPending"`
	RebootReasons []string       `json:"rebootReasons"`
	Disks         []DiskHealth   `json:"disks"`
	DiskNote      string         `json:"diskNote"`
	Antivirus     []AVProduct    `json:"antivirus"`
	AVNote        string         `json:"avNote"`
	LastUpdate    int64          `json:"lastUpdate"` // ms; 0 = desconhecida
	UpdateTitle   string         `json:"updateTitle"`
	FailedUpdates []FailedUpdate `json:"failedUpdates"`
	UpdateNote    string         `json:"updateNote"`
	DurationMs    int64          `json:"durationMs"`
}

// rebootKeys: chaves que o Windows cria quando uma atualização espera reiniciar.
var rebootKeys = []struct{ path, why string }{
	{`SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`, "atualizações do Windows instaladas"},
	{`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`, "componentes do Windows em instalação"},
}

const winHealthScript = `$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$r = [ordered]@{}
try {
  $r.disks = @(Get-PhysicalDisk | ForEach-Object {
    [ordered]@{ name = [string]$_.FriendlyName; media = [string]$_.MediaType; health = [string]$_.HealthStatus; status = (@($_.OperationalStatus) -join ', '); size = [int64]$_.Size }
  })
} catch { $r.diskErr = $_.Exception.Message }
try {
  $r.av = @(Get-CimInstance -Namespace root/SecurityCenter2 -ClassName AntiVirusProduct | ForEach-Object {
    [ordered]@{ name = [string]$_.displayName; state = [int64]$_.productState }
  })
} catch { $r.avErr = $_.Exception.Message }
try {
  $s = New-Object -ComObject Microsoft.Update.Session
  $q = $s.CreateUpdateSearcher()
  $n = $q.GetTotalHistoryCount()
  if ($n -gt 0) {
    $ms = { param($d) ([DateTimeOffset][DateTime]::SpecifyKind($d, 'Utc')).ToUnixTimeMilliseconds() }
    # definições e plataforma do antivírus chegam quase todo dia pelo Windows
    # Update, mas não são atualizações do Windows: ficam de fora
    $av = 'Security Intelligence|Inteligência de Segurança|Windows Security platform|Plataforma de Segurança|Antimalware|Defender|Malicious Software Removal|Remoção de Software Mal-Intencionado'
    # e drivers também não: só contam as atualizações do Windows (as que têm número KB)
    $hist = @($q.QueryHistory(0, [Math]::Min($n, 200)) | Where-Object { $_.Operation -eq 1 -and [string]$_.Title -match 'KB\d{6,}' -and [string]$_.Title -notmatch $av } | Sort-Object Date -Descending)
    $ok = $hist | Where-Object { $_.ResultCode -eq 2 } | Select-Object -First 1
    if ($ok) { $r.lastUpdate = [int64](& $ms $ok.Date); $r.updateTitle = [string]$ok.Title }
    # a última tentativa de cada atualização: se falhou (4) e não houve sucesso depois
    $seen = @{}
    $r.failed = @(foreach ($u in $hist) {
      $t = [string]$u.Title
      if ($seen.ContainsKey($t)) { continue }
      $seen[$t] = $true
      if ($u.ResultCode -eq 4) { [ordered]@{ title = $t; at = [int64](& $ms $u.Date); hr = [int64]$u.HResult } }
    })
  }
} catch { $r.updErr = $_.Exception.Message }
ConvertTo-Json -InputObject $r -Compress -Depth 4`

type winHealthRaw struct {
	Disks   []DiskHealth `json:"disks"`
	DiskErr string       `json:"diskErr"`
	AV      []struct {
		Name  string `json:"name"`
		State int64  `json:"state"`
	} `json:"av"`
	AVErr       string      `json:"avErr"`
	LastUpdate  int64       `json:"lastUpdate"`
	UpdateTitle string      `json:"updateTitle"`
	Failed      []failedRaw `json:"failed"`
	UpdErr      string      `json:"updErr"`
}

// FailedUpdate é uma atualização do Windows cuja última tentativa falhou.
type FailedUpdate struct {
	Title string `json:"title"`
	At    int64  `json:"at"` // ms
	// Code: o código de erro do Windows Update, como "0x80240034".
	Code string `json:"code"`
	// Preview: atualização prévia (opcional), que o Windows não exige.
	Preview bool `json:"preview"`
}

// failedRaw é como o script devolve cada falha (HRESULT em número).
type failedRaw struct {
	Title string `json:"title"`
	At    int64  `json:"at"`
	HR    int64  `json:"hr"`
}

var previewTitle = regexp.MustCompile(`(?i)(prévia|previa|preview)`)

// fillFailed põe o código de erro em hexadecimal e marca as prévias.
func fillFailed(list []failedRaw) []FailedUpdate {
	out := make([]FailedUpdate, 0, len(list))
	for _, r := range list {
		f := FailedUpdate{Title: r.Title, At: r.At, Preview: previewTitle.MatchString(r.Title)}
		if r.HR != 0 {
			f.Code = fmt.Sprintf("0x%08X", uint32(r.HR))
		}
		out = append(out, f)
	}
	return out
}

// avState decodifica o productState da Central de Segurança: o 2º byte diz se
// a proteção em tempo real está ligada (0x10 ou 0x11) e o 3º se as
// definições estão em dia (0x00).
func avState(state int64) (enabled, upToDate bool) {
	rt := (state >> 8) & 0xFF
	defs := state & 0xFF
	return rt == 0x10 || rt == 0x11, defs == 0x00
}

// parseWinHealth interpreta a saída do script (separado para os testes).
func parseWinHealth(out []byte, h *WinHealth) error {
	out = []byte(strings.TrimSpace(strings.TrimPrefix(string(out), "\xef\xbb\xbf")))
	var raw winHealthRaw
	if err := json.Unmarshal(out, &raw); err != nil {
		return fmt.Errorf("resposta inesperada do Windows: %v", err)
	}
	h.Disks = raw.Disks
	if raw.DiskErr != "" {
		h.DiskNote = "O Windows não informou a saúde dos discos."
	}
	// o mesmo antivírus pode aparecer várias vezes (um registro por módulo):
	// fica um por nome, ligado e em dia se algum dos registros estiver
	idx := map[string]int{}
	for _, a := range raw.AV {
		en, ok := avState(a.State)
		if i, dup := idx[a.Name]; dup {
			h.Antivirus[i].Enabled = h.Antivirus[i].Enabled || en
			h.Antivirus[i].UpToDate = h.Antivirus[i].UpToDate || (en && ok)
			continue
		}
		idx[a.Name] = len(h.Antivirus)
		h.Antivirus = append(h.Antivirus, AVProduct{Name: a.Name, Enabled: en, UpToDate: ok})
	}
	h.FailedUpdates = fillFailed(raw.Failed)
	if raw.AVErr != "" {
		h.AVNote = "A Central de Segurança do Windows não respondeu."
	}
	h.LastUpdate, h.UpdateTitle = raw.LastUpdate, raw.UpdateTitle
	if raw.UpdErr != "" {
		h.UpdateNote = "O histórico do Windows Update não pôde ser lido."
	}
	return nil
}

// ReadWinHealth faz as verificações (somente leitura, sem administrador).
func ReadWinHealth(ctx context.Context) WinHealth {
	start := time.Now()
	var h WinHealth
	for _, k := range rebootKeys {
		if key, err := registry.OpenKey(registry.LOCAL_MACHINE, k.path, registry.READ|registry.WOW64_64KEY); err == nil {
			key.Close()
			h.RebootPending = true
			h.RebootReasons = append(h.RebootReasons, k.why)
		}
	}
	if err := runWinHealthScript(ctx, &h); err != nil {
		msg := "A consulta ao Windows falhou: " + err.Error()
		h.DiskNote, h.AVNote, h.UpdateNote = msg, msg, msg
	}
	h.DurationMs = time.Since(start).Milliseconds()
	return h
}

func runWinHealthScript(ctx context.Context, h *WinHealth) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	// o script vai num arquivo temporário: comando codificado em base64 é
	// tratado como suspeito por antivírus
	dir, err := os.MkdirTemp("", "raiox-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "saude-do-windows.ps1")
	script := append([]byte{0xEF, 0xBB, 0xBF}, strings.ReplaceAll(winHealthScript, "\n", "\r\n")...)
	if err := os.WriteFile(file, script, 0o600); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, powershellExe(), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return errors.New("o Windows demorou demais para responder")
		}
		return err
	}
	return parseWinHealth(out, h)
}
