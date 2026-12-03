package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"raiox/internal/core"
)

func testApp(dataDir string) *App {
	a := NewApp()
	a.guard = core.NewGuard()
	a.dataDir = dataDir
	return a
}

// runScan analisa a pasta e espera a análise ficar guardada em disco.
func runScan(t *testing.T, a *App, root string) core.ScanSummary {
	t.Helper()
	id, err := a.StartScan(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.scan(id)
	if err != nil {
		t.Fatal(err)
	}
	s.Wait()
	sum := s.Summary()
	dir := filepath.Join(a.dataDir, "analises")
	for end := time.Now().Add(15 * time.Second); ; {
		if got, err := core.LoadLastScan(dir); err == nil && got.Summary().FinishedAt == sum.FinishedAt {
			return sum
		}
		if time.Now().After(end) {
			t.Fatal("a análise não foi guardada em disco")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A última análise completa é guardada ao terminar e reaberta por um
// aplicativo "novo" (outra abertura do programa), sem ler a pasta de novo.
func TestOpenLastScan(t *testing.T) {
	data, root := t.TempDir(), t.TempDir()
	for rel, size := range map[string]int{`a.txt`: 100, `Fotos\b.jpg`: 4000, `Fotos\2024\c.jpg`: 6000} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, bytes.Repeat([]byte{'x'}, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := testApp(data)
	if a.OpenLastScan() != nil {
		t.Fatal("sem análise guardada, não há o que abrir")
	}
	sum := runScan(t, a, root)
	if sum.Files != 3 || sum.Bytes != 10100 {
		t.Fatalf("análise inesperada: %+v", sum)
	}
	// no mesmo aplicativo, vale a análise que já está na memória
	if got := a.OpenLastScan(); got == nil || got.ScanID != sum.ScanID {
		t.Fatalf("deveria devolver a análise da memória: %+v", got)
	}

	// a pasta muda depois da análise: a guardada continua com os números de antes
	if err := os.WriteFile(filepath.Join(root, "novo.bin"), make([]byte, 50000), 0o644); err != nil {
		t.Fatal(err)
	}
	b := testApp(data)
	got := b.OpenLastScan()
	if got == nil {
		t.Fatal("a análise guardada deveria abrir")
	}
	if got.ScanID == sum.ScanID || got.Files != 3 || got.Bytes != 10100 || got.FinishedAt != sum.FinishedAt || got.DurationMs != sum.DurationMs || got.Root != sum.Root {
		t.Fatalf("análise guardada diferente da original:\n%+v\n%+v", got, sum)
	}
	lv, err := b.GetLevel(got.ScanID, got.Root)
	if err != nil || len(lv.Children) != 1 || lv.Children[0].Name != "Fotos" || lv.Children[0].Size != 10000 {
		t.Fatalf("nível da análise guardada: %+v, %v", lv, err)
	}
	if files, err := b.GetTopFiles(got.ScanID, got.Root); err != nil || len(files) != 3 || files[0].Size != 6000 {
		t.Fatalf("maiores arquivos da análise guardada: %+v, %v", files, err)
	}
	if tm, err := b.GetTreemap(got.ScanID, got.Root); err != nil || tm.Size != 10100 {
		t.Fatalf("mapa da análise guardada: %+v, %v", tm, err)
	}
	if b.GetScanGrowth(got.ScanID) != nil {
		t.Fatal("a análise guardada não traz comparação com a anterior")
	}

	// "Atualizar agora": uma análise nova lê a pasta e substitui a guardada
	fresh := runScan(t, b, root)
	if fresh.Files != 4 || fresh.Bytes != 60100 {
		t.Fatalf("a análise nova deveria ver o arquivo novo: %+v", fresh)
	}
	if again := testApp(data).OpenLastScan(); again == nil || again.Files != 4 || again.Bytes != 60100 {
		t.Fatalf("a análise guardada deveria ser a nova: %+v", again)
	}

	// arquivo estragado: nada é aberto (a tela mostra o início normal)
	if err := os.WriteFile(core.LastScanFile(filepath.Join(data, "analises")), []byte("lixo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if testApp(data).OpenLastScan() != nil {
		t.Fatal("arquivo estragado não pode ser aberto")
	}
}
