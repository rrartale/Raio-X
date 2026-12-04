package core

import (
	"context"
	"testing"
	"time"
)

func TestAVState(t *testing.T) {
	cases := []struct {
		state       int64
		enabled, ok bool
		what        string
	}{
		{0x061000, true, true, "Defender ligado e em dia"},
		{0x061100, true, true, "ligado (0x11) e em dia"},
		{0x060100, false, true, "Defender passivo (outro antivírus ativo)"},
		{0x041010, true, false, "ligado, definições desatualizadas"},
		{0x040000, false, true, "desligado"},
	}
	for _, c := range cases {
		en, ok := avState(c.state)
		if en != c.enabled || ok != c.ok {
			t.Errorf("%s (0x%X): ligado=%v em dia=%v; esperado %v %v", c.what, c.state, en, ok, c.enabled, c.ok)
		}
	}
}

func TestParseWinHealth(t *testing.T) {
	out := []byte("\xef\xbb\xbf" + `{"disks":[{"name":"Samsung SSD 990","media":"SSD","health":"Healthy","status":"OK","size":2000398934016},{"name":"WD Blue","media":"HDD","health":"Warning","status":"Degraded","size":1000204886016}],` +
		`"av":[{"name":"Windows Defender","state":393472},{"name":"Kaspersky","state":266240},{"name":"Kaspersky","state":266240}],"lastUpdate":1764720000000,"updateTitle":"Atualização cumulativa",` +
		`"failed":[{"title":"2026-11 Atualização Prévia (KB5132057)","at":1764633600000,"hr":-2145124300},{"title":"2026-11 Atualização de Segurança (KB5132061)","at":1763280000000,"hr":-2145124300}]}`)
	var h WinHealth
	if err := parseWinHealth(out, &h); err != nil {
		t.Fatal(err)
	}
	if len(h.Disks) != 2 || h.Disks[1].Health != "Warning" || h.Disks[1].Media != "HDD" {
		t.Fatalf("discos: %+v", h.Disks)
	}
	if len(h.Antivirus) != 2 || h.Antivirus[0].Enabled || !h.Antivirus[1].Enabled {
		t.Fatalf("antivírus (repetido vira um só): %+v", h.Antivirus)
	}
	if len(h.FailedUpdates) != 2 || h.FailedUpdates[0].At == 0 {
		t.Fatalf("atualizações que falharam: %+v", h.FailedUpdates)
	}
	// -2145124300 é o 0x80240034 (falha no download) como o Windows devolve
	if f := h.FailedUpdates[0]; f.Code != "0x80240034" || !f.Preview {
		t.Fatalf("prévia com código: %+v", f)
	}
	if f := h.FailedUpdates[1]; f.Preview {
		t.Fatalf("a de segurança não é prévia: %+v", f)
	}
	if h.LastUpdate != 1764720000000 || h.UpdateTitle == "" || h.DiskNote != "" || h.AVNote != "" {
		t.Fatalf("resto: %+v", h)
	}
}

func TestParseWinHealthPartes(t *testing.T) {
	var h WinHealth
	if err := parseWinHealth([]byte(`{"diskErr":"acesso negado","av":[],"updErr":"falhou"}`), &h); err != nil {
		t.Fatal(err)
	}
	if h.DiskNote == "" || h.UpdateNote == "" || h.AVNote != "" || len(h.Disks) != 0 {
		t.Fatalf("cada parte deve ter a própria nota: %+v", h)
	}
	if err := parseWinHealth([]byte("não é json"), &h); err == nil {
		t.Fatal("saída inválida deveria dar erro")
	}
}

// Roda a consulta de verdade neste computador (só leitura) e mostra o resultado.
func TestReadWinHealthAqui(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	h := ReadWinHealth(ctx)
	t.Logf("reinicialização pendente: %v %v", h.RebootPending, h.RebootReasons)
	for _, d := range h.Disks {
		t.Logf("disco: %s (%s) saúde=%s estado=%s %d GB", d.Name, d.Media, d.Health, d.Status, d.Size>>30)
	}
	for _, a := range h.Antivirus {
		t.Logf("antivírus: %s ligado=%v em dia=%v", a.Name, a.Enabled, a.UpToDate)
	}
	if h.LastUpdate > 0 {
		t.Logf("última atualização: %s — %s", time.UnixMilli(h.LastUpdate).Format("02/01/2006 15:04"), h.UpdateTitle)
	}
	for _, f := range h.FailedUpdates {
		t.Logf("falhou: %s — %s", time.UnixMilli(f.At).Format("02/01/2006 15:04"), f.Title)
	}
	t.Logf("notas: disco=%q av=%q update=%q · %d ms", h.DiskNote, h.AVNote, h.UpdateNote, h.DurationMs)
	if len(h.Disks) == 0 && h.DiskNote == "" {
		t.Error("sem discos e sem nota de erro")
	}
}
