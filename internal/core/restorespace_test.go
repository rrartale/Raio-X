package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseWMIDate(t *testing.T) {
	want := time.Date(2026, 11, 27, 12, 30, 12, 0, time.UTC).UnixMilli()
	cases := map[string]int64{
		"20261127123012.000000-000": want,
		"20261127093012.000000-180": want, // horário de Brasília
		"20261127153012.000000+180": want,
		"20261127123012":            want,
		"":                          0,
		"lixo":                      0,
	}
	for in, w := range cases {
		if got := parseWMIDate(in); got != w {
			t.Errorf("parseWMIDate(%q) = %d, quero %d", in, got, w)
		}
	}
}

func TestParseRestoreJSON(t *testing.T) {
	js := "\xef\xbb\xbf" + `{"volumes":[
	  {"volume":"D:","label":"Dados","capacity":1000,"used":0,"allocated":0,"max":100,"copies":0},
	  {"volume":"C:","label":"","capacity":512000000000,"used":12884901888,"allocated":13958643712,"max":-1,"copies":4}],
	 "points":[
	  {"seq":40,"description":"Antes de instalar","created":"20261101100000.000000-000","type":0},
	  {"seq":41,"description":"Raio-X","created":"20261120100000.000000-000","type":12},
	  {"seq":42,"description":"Driver","created":"20261125100000.000000-000","type":99}],
	 "error":""}`
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	rs, err := parseRestoreJSON([]byte(js), now)
	if err != nil {
		t.Fatal(err)
	}
	if rs.Measured != now.UnixMilli() || rs.Used != 12884901888 {
		t.Errorf("medição/soma erradas: %+v", rs)
	}
	if len(rs.Volumes) != 2 || rs.Volumes[0].Volume != "C:" || rs.Volumes[0].Max != -1 || rs.Volumes[0].Copies != 4 {
		t.Errorf("unidades erradas: %+v", rs.Volumes)
	}
	if len(rs.Points) != 3 || rs.Points[0].Seq != 42 || rs.Points[0].Kind != "Outro" || rs.Points[2].Kind != "Instalação de programa" {
		t.Errorf("pontos errados (o mais novo primeiro): %+v", rs.Points)
	}
	// resultado vazio (sem cópias de sombra) e erro do Windows
	rs, err = parseRestoreJSON([]byte(`{"volumes":[],"points":[],"error":"Acesso negado"}`), now)
	if err != nil || rs.Used != 0 || len(rs.Volumes) != 0 || !strings.Contains(rs.Note, "Acesso negado") {
		t.Errorf("vazio errado: %+v %v", rs, err)
	}
	if _, err := parseRestoreJSON([]byte("não é json"), now); err == nil {
		t.Error("deveria recusar resultado ilegível")
	}
}

func TestLoadRestoreSpace(t *testing.T) {
	f := filepath.Join(t.TempDir(), "pontos.json")
	if LoadRestoreSpace(f) != nil {
		t.Error("sem arquivo deveria devolver nil")
	}
	os.WriteFile(f, []byte(`{"measured":123,"used":5,"volumes":[],"points":[]}`), 0o600)
	if rs := LoadRestoreSpace(f); rs == nil || rs.Used != 5 {
		t.Errorf("leitura errada: %+v", rs)
	}
}

// O script roda sem administrador (aqui o Windows nega o acesso): tem que
// gravar um resultado válido com o motivo, sem travar.
func TestRestoreScriptRuns(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "r.json")
	script := filepath.Join(dir, "medir.ps1")
	if err := writeScript(script, buildRestoreSpaceScript(out)); err != nil {
		t.Fatal(err)
	}
	if err := runPowerShellFileFor(script, false, time.Minute, "teste"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal("o script não gravou o resultado:", err)
	}
	if _, err := parseRestoreJSON(b, time.Now()); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
}
