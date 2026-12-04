package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Lê de verdade, neste computador, tudo o que o Check-up consulta, e mostra
// os números de cada etapa (somente leitura: nada é alterado). Demora alguns
// segundos, por isso só roda com RAIOX_LIVE=1:
//
//	$env:RAIOX_LIVE=1; go test ./internal/core -run TestCheckupAqui -v
func TestCheckupAqui(t *testing.T) {
	if os.Getenv("RAIOX_LIVE") != "1" {
		t.Skip("só com RAIOX_LIVE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cfg, _ := os.UserConfigDir()
	data := filepath.Join(cfg, "RaioXDoDisco")
	step := func(name string, f func()) {
		t0 := time.Now()
		f()
		t.Logf("   (%s: %d ms)", name, time.Since(t0).Milliseconds())
	}

	step("1 unidades", func() {
		ds, err := ListDrives()
		if err != nil {
			t.Fatalf("unidades: %v", err)
		}
		for _, d := range ds {
			if d.Ready && d.Total > 0 {
				t.Logf("[unidades] %s %-18s %-12s barramento=%q virtual=%v %q livre %5.1f%% (%d GB de %d GB)", d.Letter, d.Kind, d.Media, d.Bus, d.Virtual, d.FileSys+" "+d.Label, float64(d.Free)*100/float64(d.Total), d.Free>>30, d.Total>>30)
			}
		}
	})
	step("2 proteção", func() {
		r := GetRestoreStatus()
		t.Logf("[proteção] ligada=%v", r.Enabled)
		if s := LoadRestoreSpace(filepath.Join(data, "pontos-de-restauracao.json")); s != nil {
			t.Logf("[proteção] medição guardada de %s: %d ponto(s)", time.UnixMilli(s.Measured).Format("02/01/2006"), len(s.Points))
		} else {
			t.Logf("[proteção] pontos nunca medidos")
		}
	})
	step("3 computador", func() {
		s := ReadSystemInfo()
		t.Logf("[computador] administrador=%v ligado desde %s (%.1f dias)", s.Elevated, time.UnixMilli(s.BootTime).Format("02/01/2006 15:04"), time.Since(time.UnixMilli(s.BootTime)).Hours()/24)
	})
	step("4 saúde", func() {
		h := ReadWinHealth(ctx)
		t.Logf("[saúde] reiniciar=%v %v", h.RebootPending, h.RebootReasons)
		for _, d := range h.Disks {
			t.Logf("[saúde] disco %s (%s) %s", d.Name, d.Media, d.Health)
		}
		for _, a := range h.Antivirus {
			t.Logf("[saúde] antivírus %s ligado=%v em dia=%v", a.Name, a.Enabled, a.UpToDate)
		}
		if h.LastUpdate > 0 {
			t.Logf("[saúde] última atualização %s — %s", time.UnixMilli(h.LastUpdate).Format("02/01/2006"), h.UpdateTitle)
		}
		for _, f := range h.FailedUpdates {
			t.Logf("[saúde] falhou em %s: %s erro=%s prévia=%v", time.UnixMilli(f.At).Format("02/01/2006"), f.Title, f.Code, f.Preview)
		}
	})
	step("5 inicialização", func() {
		r := ListStartup(ctx)
		invalid, active := 0, 0
		for _, it := range r.Items {
			if it.FileState == "missing" {
				invalid++
				t.Logf("[inicialização] inválida: %s (%s)", it.Name, it.Source)
			}
			if it.CanToggle && it.Enabled && !it.Microsoft && it.Source != "service" {
				active++
			}
		}
		t.Logf("[inicialização] %d itens, %d inválidos, %d abrem com o Windows (sem Microsoft)", len(r.Items), invalid, active)
	})
	step("6 limpeza do sistema", func() {
		s := ScanSystemCleanup(ctx)
		var sum int64
		for _, c := range s.Categories {
			if c.Recommended && c.SizeKnown {
				sum += c.Size
				if c.Size > 0 {
					t.Logf("[limpeza] %-40s %d MB", c.Name, c.Size>>20)
				}
			}
		}
		t.Logf("[limpeza] total recomendado: %d MB", sum>>20)
	})
	var apps []InstalledApp
	step("7 programas e sobras", func() {
		r := ListInstalledApps(ctx)
		apps = r.Apps
		orph := 0
		for _, a := range apps {
			if a.Orphan && !a.System {
				orph++
				t.Logf("[programas] só o registro: %s", a.Name)
			}
		}
		t.Logf("[programas] %d programas, %d só no registro", len(apps), orph)
		recs := NewUninstallLog(filepath.Join(data, "desinstalacoes.json")).List()
		g := NewGuard()
		for _, rec := range recs {
			v := ScanLeftovers(ctx, g, rec, apps).Snapshot()
			n, b := 0, int64(0)
			for _, it := range v.Items {
				if it.Removable && !it.Sent {
					n++
					if it.Kind != "regkey" {
						b += it.Size
					}
				}
			}
			t.Logf("[sobras] %-35s ainda instalado=%v sobras=%d (%d KB) em %d ms", rec.Name, v.StillInstalled, n, b>>10, v.DurationMs)
		}
	})
	step("8 lixeira", func() {
		ds, _ := ListDrives()
		for _, d := range ds {
			if d.Ready && d.Kind == "Disco local" {
				b := RecycleBinStatus(d.Letter + `\`)
				t.Logf("[lixeira] %s disponível=%v itens=%d tamanho=%d MB", b.Volume, b.Available, b.Items, b.Used>>20)
			}
		}
	})
	step("9 versão", func() {
		u, err := CheckUpdate(ctx, "3.0.4")
		t.Logf("[versão] atual=%s última=%s nova=%v (%s) erro=%v", u.Current, u.Latest, u.Newer, u.Source, err)
	})
	step("10 análise", func() {
		s, err := LoadLastScan(filepath.Join(data, "analises"))
		if err != nil {
			t.Logf("[análise] nenhuma guardada (%v)", err)
			return
		}
		sum := s.Summary()
		t.Logf("[análise] %s em %s (%.0f dias)", sum.Root, time.UnixMilli(sum.FinishedAt).Format("02/01/2006"), time.Since(time.UnixMilli(sum.FinishedAt)).Hours()/24)
	})
}
