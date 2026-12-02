package core

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestMsiLiveReadOnly roda a auditoria de verdade neste computador, só para
// leitura: nada em C:\Windows\Installer é apagado, movido ou alterado. Serve
// para conferir as chamadas à msi.dll e a leitura do Registro. Não exige
// nenhum resultado específico, porque cada computador tem o seu.
func TestMsiLiveReadOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("pulado com -short")
	}
	if err := msiAvailable(); err != nil {
		t.Skip(err)
	}
	dir := MsiInstallerDir()
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("sem a pasta do cache: %v", err)
	}
	before := snapshotDir(t, dir)

	a := NewSystemMsiAudit()
	a.Start(context.Background())
	done := make(chan struct{})
	go func() { a.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Minute):
		a.Cancel()
		t.Fatal("a auditoria passou de 3 minutos")
	}
	r := a.Result()
	t.Logf("pasta %s: %d itens, %d arquivos, %s em %d ms; administrador=%v", r.Dir, r.Totals.Items, r.Totals.Files, FormatBytes(r.Totals.Bytes), r.DurationMs, r.Elevated)
	for _, s := range r.Sources {
		t.Logf("fonte %-13s ok=%v parcial=%v todos=%v registros=%d erro=%q notas=%v", s.ID, s.OK, s.Partial, s.AllUsers, s.Count, s.Error, s.Notes)
	}
	t.Logf("cobertura: %s (%d de %d), conclusiva=%v", r.Coverage.Level, r.Coverage.OK, r.Coverage.Total, r.Coverage.Conclusive)
	for _, c := range r.ByClass {
		t.Logf("classe %-18s %4d itens %s", c.Label, c.Count, FormatBytes(c.Bytes))
	}
	for _, x := range r.ByExt {
		t.Logf("extensão %-16s %4d itens %s", x.Label, x.Count, FormatBytes(x.Bytes))
	}
	for i, p := range r.Products {
		if i >= 5 {
			break
		}
		t.Logf("produto %s (%s): %s em %d arquivo(s)", p.Name, p.Publisher, FormatBytes(p.Bytes), p.Files)
	}
	shown := map[string]int{}
	for _, e := range r.Entries {
		if e.Class == MsiLinked || shown[e.Class] >= 4 {
			continue
		}
		shown[e.Class]++
		t.Logf("[%s] %s (%s): %s | %v", e.Label, e.Name, FormatBytes(e.Size), e.Reason, e.Evidence)
	}

	if r.Totals.CleanableBytes != 0 {
		t.Errorf("espaço autorizado para limpeza deveria ser zero, veio %d", r.Totals.CleanableBytes)
	}
	var sum int64
	for _, e := range r.Entries {
		if e.Class != MsiMissing {
			sum += e.Size
		}
		if e.Class == MsiOrphan && !r.Coverage.Conclusive {
			t.Errorf("%s virou possível órfão com a coleta incompleta", e.Name)
		}
		if e.Class == "" || e.Reason == "" {
			t.Errorf("%s ficou sem classificação ou sem motivo", e.Name)
		}
	}
	if sum != r.Totals.Bytes {
		t.Errorf("a soma dos itens (%d) não bate com o total (%d)", sum, r.Totals.Bytes)
	}
	// a leitura não pode ter mexido em nada
	if after := snapshotDir(t, dir); after != before {
		t.Errorf("a pasta mudou durante a auditoria:\nantes:  %s\ndepois: %s", before, after)
	}
}

// snapshotDir resume o primeiro nível de uma pasta (quantidade de itens e
// soma dos tamanhos dos arquivos), para conferir que nada mudou.
func snapshotDir(t *testing.T, dir string) string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Skipf("sem acesso à pasta: %v", err)
	}
	var size int64
	for _, e := range list {
		if fi, err := e.Info(); err == nil && !fi.IsDir() {
			size += fi.Size()
		}
	}
	return FormatBytes(size) + " em " + FormatBytes(int64(len(list))) + " itens"
}
