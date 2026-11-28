package core

// Espaço dos pontos de restauração: quanto as cópias de sombra (Volume Shadow
// Copy) ocupam em cada unidade, o limite configurado e a lista de pontos de
// restauração. O Windows só mostra isso para administradores, então a medição
// roda um script de leitura com o aviso do próprio Windows. Nada é apagado:
// para diminuir o limite, o usuário usa a Proteção do Sistema.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ShadowVolume é o espaço das cópias de sombra numa unidade.
type ShadowVolume struct {
	Volume    string `json:"volume"` // "C:"
	Label     string `json:"label"`
	Used      int64  `json:"used"`      // ocupado pelas cópias
	Allocated int64  `json:"allocated"` // reservado pelo Windows
	Max       int64  `json:"max"`       // limite (-1 = sem limite)
	Capacity  int64  `json:"capacity"`  // tamanho da unidade
	Copies    int    `json:"copies"`
}

// RestorePoint é um ponto de restauração do sistema.
type RestorePoint struct {
	Seq         int    `json:"seq"`
	Description string `json:"description"`
	Created     int64  `json:"created"` // ms
	Kind        string `json:"kind"`
}

// RestoreSpace é o resultado da última medição.
type RestoreSpace struct {
	Measured int64          `json:"measured"` // ms; 0 = nunca medido
	Volumes  []ShadowVolume `json:"volumes"`
	Points   []RestorePoint `json:"points"`
	Used     int64          `json:"used"` // soma das unidades
	Note     string         `json:"note"`
}

// restoreKinds traduz RestorePointType.
var restoreKinds = map[int]string{
	0:  "Instalação de programa",
	1:  "Desinstalação de programa",
	6:  "Restauração",
	7:  "Ponto de verificação",
	10: "Instalação de driver",
	12: "Alteração de configuração",
	13: "Cancelamento",
}

// LoadRestoreSpace lê a última medição guardada (nil se nunca mediu).
func LoadRestoreSpace(file string) *RestoreSpace {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var rs RestoreSpace
	if json.Unmarshal(b, &rs) != nil || rs.Measured == 0 {
		return nil
	}
	return &rs
}

// MeasureRestoreSpace mede com permissão de administrador (aviso do Windows)
// e guarda o resultado em file.
func MeasureRestoreSpace(logRoot, file string) (RestoreSpace, error) {
	dir := filepath.Join(logRoot, time.Now().Format("20060102-150405")+"-pontos-de-restauracao")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return RestoreSpace{}, fmt.Errorf("não foi possível criar a pasta do registro: %v", err)
	}
	script := filepath.Join(dir, "medir.ps1")
	out := filepath.Join(dir, "resultado.json")
	if err := writeScript(script, buildRestoreSpaceScript(out)); err != nil {
		return RestoreSpace{}, err
	}
	if err := runPowerShellFileFor(script, true, 2*time.Minute, "a medição dos pontos de restauração"); err != nil {
		return RestoreSpace{}, err
	}
	b, err := os.ReadFile(out)
	if err != nil {
		return RestoreSpace{}, errors.New("a medição não devolveu o resultado (a janela de administrador pode ter sido fechada antes do fim)")
	}
	rs, err := parseRestoreJSON(b, time.Now())
	if err != nil {
		return RestoreSpace{}, err
	}
	if b, err := json.MarshalIndent(rs, "", "  "); err == nil {
		_ = os.MkdirAll(filepath.Dir(file), 0o700)
		_ = os.WriteFile(file, b, 0o600)
	}
	return rs, nil
}

// buildRestoreScript gera o script de leitura (não altera nada).
func buildRestoreSpaceScript(out string) string {
	return "# Raio-X do Disco: medir o espaço dos pontos de restauração (somente leitura)\n" +
		"$out = " + psq(out) + "\n" + `$ErrorActionPreference = 'Stop'
$r = [ordered]@{ volumes = @(); points = @(); error = '' }
function To-Long($v) { $d = [decimal]$v; if ($d -gt [decimal][int64]::MaxValue) { return [int64]-1 }; return [int64]$d }
try {
  $vols = @{}
  foreach ($v in Get-CimInstance Win32_Volume) { $vols[[string]$v.DeviceID] = $v }
  $copies = @(Get-CimInstance Win32_ShadowCopy)
  foreach ($s in @(Get-CimInstance Win32_ShadowStorage)) {
    $id = [string]$s.Volume.DeviceID
    $v = $vols[$id]
    $r.volumes += [pscustomobject]@{
      volume = [string]$v.DriveLetter; label = [string]$v.Label; capacity = (To-Long $v.Capacity)
      used = (To-Long $s.UsedSpace); allocated = (To-Long $s.AllocatedSpace); max = (To-Long $s.MaxSpace)
      copies = @($copies | Where-Object { [string]$_.VolumeName -eq $id }).Count
    }
  }
} catch { $r.error = $_.Exception.Message }
try {
  foreach ($p in @(Get-ComputerRestorePoint)) {
    $r.points += [pscustomobject]@{ seq = [int]$p.SequenceNumber; description = [string]$p.Description; created = [string]$p.CreationTime; type = [int]$p.RestorePointType }
  }
} catch { if (-not $r.error) { $r.error = $_.Exception.Message } }
[IO.File]::WriteAllText($out, (ConvertTo-Json -InputObject $r -Depth 4), (New-Object System.Text.UTF8Encoding $false))
`
}

type restoreRaw struct {
	Volumes []struct {
		Volume    string `json:"volume"`
		Label     string `json:"label"`
		Capacity  int64  `json:"capacity"`
		Used      int64  `json:"used"`
		Allocated int64  `json:"allocated"`
		Max       int64  `json:"max"`
		Copies    int    `json:"copies"`
	} `json:"volumes"`
	Points []struct {
		Seq         int    `json:"seq"`
		Description string `json:"description"`
		Created     string `json:"created"`
		Type        int    `json:"type"`
	} `json:"points"`
	Error string `json:"error"`
}

// parseRestoreJSON converte a saída do script.
func parseRestoreJSON(b []byte, now time.Time) (RestoreSpace, error) {
	b = []byte(strings.TrimPrefix(string(b), "\xef\xbb\xbf"))
	var raw restoreRaw
	if err := json.Unmarshal(b, &raw); err != nil {
		return RestoreSpace{}, fmt.Errorf("resultado da medição ilegível: %v", err)
	}
	rs := RestoreSpace{Measured: now.UnixMilli(), Volumes: []ShadowVolume{}, Points: []RestorePoint{}}
	for _, v := range raw.Volumes {
		vol := strings.TrimSpace(v.Volume)
		if vol == "" {
			vol = "Unidade sem letra"
		}
		rs.Volumes = append(rs.Volumes, ShadowVolume{Volume: vol, Label: v.Label, Used: v.Used, Allocated: v.Allocated, Max: v.Max, Capacity: v.Capacity, Copies: v.Copies})
		rs.Used += v.Used
	}
	sort.SliceStable(rs.Volumes, func(a, b int) bool { return rs.Volumes[a].Volume < rs.Volumes[b].Volume })
	for _, p := range raw.Points {
		kind := restoreKinds[p.Type]
		if kind == "" {
			kind = "Outro"
		}
		rs.Points = append(rs.Points, RestorePoint{Seq: p.Seq, Description: p.Description, Created: parseWMIDate(p.Created), Kind: kind})
	}
	sort.SliceStable(rs.Points, func(a, b int) bool { return rs.Points[a].Created > rs.Points[b].Created })
	if raw.Error != "" {
		rs.Note = "O Windows não respondeu tudo: " + raw.Error
	}
	return rs, nil
}

// parseWMIDate lê datas no formato do WMI: "20261127093012.000000-180"
// (o fim é a diferença do UTC em minutos). Devolve ms, ou 0.
func parseWMIDate(s string) int64 {
	s = strings.TrimSpace(s)
	if len(s) < 14 {
		return 0
	}
	t, err := time.Parse("20060102150405", s[:14])
	if err != nil {
		return 0
	}
	if len(s) >= 25 && (s[21] == '+' || s[21] == '-') {
		if m, err := strconv.Atoi(s[22:25]); err == nil {
			if s[21] == '-' {
				m = -m
			}
			t = t.Add(-time.Duration(m) * time.Minute) // volta para UTC
		}
	}
	return t.UnixMilli()
}
