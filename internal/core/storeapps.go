package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// ---------- Apps da Microsoft Store ----------

// Nome completo de pacote: Nome_Versão_Arquitetura_Recurso_Editor.
var reAppxFull = regexp.MustCompile(`^[A-Za-z0-9.\-~]+_[0-9.]+_[A-Za-z0-9]*_[A-Za-z0-9.\-~]*_[a-z0-9]+$`)

// StoreActionResult resume uma ação sobre um app da Store.
type StoreActionResult struct {
	Action  string `json:"action"`  // uninstall | reset | terminate
	OK      bool   `json:"ok"`      // a ação foi concluída
	Message string `json:"message"` // explicação para o usuário
	Count   int    `json:"count"`   // processos encerrados (terminate)
}

// StoreAppAction desinstala, redefine ou encerra um app da Store do usuário
// atual. Usa os comandos oficiais do Windows (Appx) sem administrador: um app
// instalado para o seu usuário pode ser removido por você mesmo.
// O nome do pacote e a pasta vêm da lista lida do Windows, nunca da interface.
func StoreAppAction(full, location, action string) (StoreActionResult, error) {
	res := StoreActionResult{Action: action}
	script, err := buildStoreScript(full, location, action)
	if err != nil {
		return res, err
	}
	r, err := runHiddenScript(script, 3*time.Minute, map[string]string{"uninstall": "a desinstalação", "reset": "a redefinição", "terminate": "o encerramento"}[action])
	if err != nil {
		return res, err
	}
	x, ok := r["x"]
	if !ok {
		return res, errors.New("o Windows não devolveu o resultado")
	}
	res.OK = x.OK
	switch action {
	case "uninstall":
		if x.OK {
			res.Message = "App desinstalado pelo Windows."
		}
	case "reset":
		if x.OK {
			res.Message = "App redefinido: os dados e as configurações dele voltaram ao estado de recém-instalado."
		}
	case "terminate":
		fmt.Sscan(x.Backup, &res.Count)
		switch {
		case x.OK && res.Count == 0:
			res.Message = "O app não estava aberto."
		case x.OK && res.Count == 1:
			res.Message = "1 processo do app foi encerrado."
		case x.OK:
			res.Message = fmt.Sprintf("%d processos do app foram encerrados.", res.Count)
		}
	}
	if !x.OK {
		res.Message = cleanPSError(x.Msg)
	}
	return res, nil
}

// buildStoreScript gera o script de uma ação da Store (valores sempre entre aspas simples).
func buildStoreScript(full, location, action string) (string, error) {
	if !reAppxFull.MatchString(full) {
		return "", errors.New("pacote da Store inválido")
	}
	var body string
	switch action {
	case "uninstall":
		body = `try { Remove-AppxPackage -Package $full -ErrorAction Stop } catch { Add-Res 'x' $false $_.Exception.Message ''; Save-Res $out; exit 1 }
if (Get-AppxPackage | Where-Object { $_.PackageFullName -eq $full }) { Add-Res 'x' $false 'O Windows terminou sem erro, mas o app continua instalado.' '' } else { Add-Res 'x' $true '' '' }
`
	case "reset":
		body = `try { Reset-AppxPackage -Package $full -ErrorAction Stop; Add-Res 'x' $true '' '' } catch { Add-Res 'x' $false $_.Exception.Message '' }
`
	case "terminate":
		if location == "" || !filepath.IsAbs(location) {
			return "", errors.New("o Windows não informou a pasta deste app; não há como saber quais processos são dele")
		}
		body = `$pre = $loc.TrimEnd('\') + '\'
$n = 0; $err = ''
foreach ($p in Get-Process) {
  $path = $null; try { $path = $p.Path } catch {}
  if ($path -and $path.StartsWith($pre, [StringComparison]::OrdinalIgnoreCase)) {
    try { Stop-Process -Id $p.Id -Force -ErrorAction Stop; $n++ } catch { $err = $_.Exception.Message }
  }
}
if ($err -and $n -eq 0) { Add-Res 'x' $false $err '' } else { Add-Res 'x' $true $err ([string]$n) }
`
	default:
		return "", errors.New("ação desconhecida")
	}
	return psResultHelpers + "$ErrorActionPreference = 'Continue'\n" +
		"$full = " + psq(full) + "\n$loc = " + psq(location) + "\n" + body + "Save-Res $out\n", nil
}

// cleanPSError tira o ruído das mensagens do Windows (códigos e linhas repetidas).
func cleanPSError(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "O Windows recusou a ação sem dar detalhes."
	}
	lines := strings.Split(s, "\n")
	seen := map[string]bool{}
	var keep []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || seen[l] {
			continue
		}
		seen[l] = true
		keep = append(keep, l)
		if len(keep) == 3 {
			break
		}
	}
	return strings.Join(keep, " ")
}

// runHiddenScript roda um script PowerShell oculto (sem administrador) que
// grava o resultado em $out com Add-Res/Save-Res. A pasta temporária é apagada
// ao final (contém só o script e o resultado gerados aqui).
func runHiddenScript(script string, timeout time.Duration, what string) (map[string]scriptResult, error) {
	dir, err := os.MkdirTemp("", "raiox-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "resultado.json")
	file := filepath.Join(dir, "script.ps1")
	if err := writeScript(file, "$out = "+psq(out)+"\n"+script); err != nil {
		return nil, err
	}
	if err := runPowerShellFileFor(file, false, timeout, what); err != nil {
		return nil, err
	}
	return readScriptResults(out)
}

// ---------- Ponto de restauração ----------

// RestoreStatus diz se a Proteção do Sistema está ligada (lido sem administrador).
type RestoreStatus struct {
	Enabled bool `json:"enabled"`
	// FrequencyMin: intervalo mínimo entre pontos criados por programas.
	FrequencyMin int `json:"frequencyMin"`
}

// GetRestoreStatus lê a configuração da Restauração do Sistema.
func GetRestoreStatus() RestoreStatus {
	st := RestoreStatus{FrequencyMin: 24 * 60}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\SystemRestore`, registry.READ); err == nil {
		if v, ok := regInt(k, "RPSessionInterval"); ok && v != 0 {
			st.Enabled = true
		}
		if v, ok := regInt(k, "SystemRestorePointCreationFrequency"); ok {
			st.FrequencyMin = int(v)
		}
		k.Close()
	}
	// a lista de volumes protegidos fica aqui (vazia ou ausente = desligada)
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\SPP\Clients`, registry.READ); err == nil {
		if v, _, err := k.GetStringsValue("{09F7EDC5-294E-4180-AF6A-FB0E6A0E9513}"); err == nil {
			for _, s := range v {
				if strings.TrimSpace(s) != "" {
					st.Enabled = true
				}
			}
		}
		k.Close()
	}
	return st
}

// RestorePointResult é o resultado de pedir um ponto de restauração.
type RestorePointResult struct {
	// created | recent (o Windows não cria outro em menos de 24 h) | disabled | failed
	Status  string `json:"status"`
	Message string `json:"message"`
	When    int64  `json:"when"` // ms do ponto criado ou do mais recente
	Name    string `json:"name"` // descrição do ponto
}

// CreateRestorePoint pede ao Windows um ponto de restauração (precisa de
// administrador: o aviso do UAC aparece só aqui). Se já houver um ponto
// recente, o próprio Windows não cria outro, e isso é informado.
func CreateRestorePoint(description, logRoot string) (RestorePointResult, error) {
	description = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' {
			return ' '
		}
		return r
	}, description))
	if description == "" {
		description = "Raio-X do Disco"
	}
	if r := []rune(description); len(r) > 60 {
		description = string(r[:60])
	}
	dir, err := makeLogDir(logRoot, "ponto-de-restauracao")
	if err != nil {
		return RestorePointResult{}, err
	}
	out := filepath.Join(dir, "resultado.json")
	script := filepath.Join(dir, "ponto.ps1")
	body := buildRestoreScript(description, out)
	if err := writeScript(script, body); err != nil {
		return RestorePointResult{}, err
	}
	if err := runPowerShellFileFor(script, true, 10*time.Minute, "a criação do ponto de restauração"); err != nil {
		return RestorePointResult{}, err
	}
	b, err := os.ReadFile(out)
	if err != nil {
		return RestorePointResult{}, errors.New("o Windows não devolveu o resultado do ponto de restauração (a janela de administrador pode ter sido fechada antes do fim)")
	}
	var r RestorePointResult
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\xef\xbb\xbf")), &r); err != nil {
		return RestorePointResult{}, fmt.Errorf("resultado ilegível: %v", err)
	}
	if r.Status == "recent" && r.When == 0 {
		// nada foi criado e não há ponto anterior: a proteção está desligada
		r.Status = "disabled"
		if GetRestoreStatus().Enabled {
			r.Status = "failed"
		}
	}
	switch r.Status {
	case "created":
		r.Message = "Ponto de restauração criado: " + r.Name + "."
	case "recent":
		r.Message = "O Windows não cria um ponto novo quando já existe um feito " + freqText(GetRestoreStatus().FrequencyMin) + "; o mais recente continua disponível para voltar atrás."
	case "disabled":
		r.Message = "A Proteção do Sistema está desligada neste computador, então não há pontos de restauração. Ela pode ser ligada em Ferramentas do Windows › Proteção do Sistema."
	default:
		r.Status = "failed"
		r.Message = "O Windows não criou o ponto de restauração: " + cleanPSError(r.Message)
	}
	return r, nil
}

func buildRestoreScript(description, out string) string {
	return `$ErrorActionPreference = 'Continue'
$out = ` + psq(out) + `
$desc = ` + psq(description) + `
function Last-Point { Get-ComputerRestorePoint -ErrorAction SilentlyContinue | Sort-Object SequenceNumber | Select-Object -Last 1 }
function Ms($p) { if (-not $p) { return 0 }; try { return [DateTimeOffset]::new([Management.ManagementDateTimeConverter]::ToDateTime($p.CreationTime)).ToUnixTimeMilliseconds() } catch { return 0 } }
function Save($status, $msg, $p) {
  $o = [ordered]@{ status = $status; message = [string]$msg; when = (Ms $p); name = '' }
  if ($p) { $o.name = [string]$p.Description }
  [IO.File]::WriteAllText($out, (ConvertTo-Json -InputObject $o), (New-Object System.Text.UTF8Encoding $false))
}
$before = Last-Point
$err = ''
try { Checkpoint-Computer -Description $desc -RestorePointType 'APPLICATION_UNINSTALL' -ErrorAction Stop -WarningAction SilentlyContinue -WarningVariable w } catch { $err = $_.Exception.Message }
$after = Last-Point
if ($after -and (-not $before -or $after.SequenceNumber -gt $before.SequenceNumber)) { Save 'created' '' $after; exit 0 }
if ($err) {
  $on = (Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\SystemRestore' -ErrorAction SilentlyContinue).RPSessionInterval
  if ($on -eq 0) { Save 'disabled' $err $null } else { Save 'failed' $err $after }
  exit 1
}
Save 'recent' (($w | Out-String).Trim()) $after
`
}

// freqText descreve o intervalo mínimo entre pontos ("nas últimas 24 horas").
func freqText(min int) string {
	switch {
	case min <= 0:
		return "há instantes"
	case min == 1:
		return "no último minuto"
	case min < 60 || min%60 != 0:
		return fmt.Sprintf("nos últimos %d minutos", min)
	case min == 60:
		return "na última hora"
	default:
		return fmt.Sprintf("nas últimas %d horas", min/60)
	}
}
