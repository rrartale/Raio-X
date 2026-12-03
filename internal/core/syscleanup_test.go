package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseDockerSize(t *testing.T) {
	cases := map[string]int64{"0B": 0, "512MB": 512e6, "1.5GB (45%)": 1.5e9, "12.3kB": 12300, "2GiB": 2 << 30, "": 0, "abc": 0}
	for in, want := range cases {
		if got := parseDockerSize(in); got != want {
			t.Errorf("%q = %d, esperado %d", in, got, want)
		}
	}
}

// Todas as categorias oferecidas precisam existir na Limpeza de Disco deste Windows.
func TestSysCatalogHandlersExist(t *testing.T) {
	ids := map[string]bool{}
	for _, d := range sysCatalog() {
		if ids[d.id] {
			t.Errorf("id repetido: %s", d.id)
		}
		ids[d.id] = true
		for _, h := range d.handlers {
			if !volumeCacheExists(h) {
				t.Errorf("%s: a categoria %q não existe no registro", d.id, h)
			}
		}
		if d.id != dismCategory && len(d.handlers) == 0 {
			t.Errorf("%s sem categoria da Limpeza de Disco", d.id)
		}
		for _, h := range d.handlers {
			if h == "Recycle Bin" || h == "DownloadsFolder" || h == "User file versions" {
				t.Errorf("%s: %q nunca deve ser oferecida", d.id, h)
			}
		}
	}
}

func TestMeasureTreeAge(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "novo.tmp"), 100)
	write(t, filepath.Join(dir, "sub", "velho.tmp"), 300)
	write(t, filepath.Join(dir, "cache", "so-leitura.mod"), 200)
	old := time.Now().AddDate(0, 0, -30)
	for _, p := range []string{filepath.Join(dir, "sub", "velho.tmp"), filepath.Join(dir, "cache", "so-leitura.mod")} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	ro := filepath.Join(dir, "cache", "so-leitura.mod")
	if err := os.Chmod(ro, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(ro, 0o666) })

	// regra padrão do Windows (Flags 65): pula somente leitura, ocultos e do sistema
	m := measureTree(context.Background(), dir, newCleanRule(time.Now(), 7, 0x41))
	if m.total != 600 || m.old != 300 || m.kept != 200 || m.files != 3 || m.denied {
		t.Errorf("regra padrão: %+v", m)
	}
	// com DDEVCF_REMOVEREADONLY, o somente leitura também é apagado
	if m := measureTree(context.Background(), dir, newCleanRule(time.Now(), 7, 0x45)); m.old != 500 || m.kept != 0 {
		t.Errorf("com REMOVEREADONLY: %+v", m)
	}
	// sem regra (categorias que levam tudo): nada é "sem uso"
	if m := measureTree(context.Background(), dir, cleanRule{}); m.total != 600 || m.old != 0 || m.kept != 0 {
		t.Errorf("sem regra: %+v", m)
	}
	if m := measureTree(context.Background(), filepath.Join(dir, "nao"), cleanRule{}); m.total != 0 || m.denied {
		t.Error("pasta inexistente deveria dar zero, sem erro")
	}
}

func TestCleanRuleNames(t *testing.T) {
	if got := newCleanRule(time.Now(), 7, 0x41).skipNames(); got != "somente leitura, ocultos ou do sistema" {
		t.Errorf("padrão: %q", got)
	}
	if got := newCleanRule(time.Now(), 7, 0x41|0x10|0x08).skipNames(); got != "somente leitura" {
		t.Errorf("só leitura: %q", got)
	}
	if r := tempCleanRule(time.Now()); r.days <= 0 || r.before.IsZero() {
		t.Errorf("regra do registro: %+v", r)
	}
}

// Confere a sintaxe dos scripts gerados com o analisador do próprio PowerShell (sem executar).
func TestSysScriptsParse(t *testing.T) {
	dir := t.TempDir()
	scripts := map[string]string{
		"limpeza.ps1":   buildSysCleanupScript([]string{"Temporary Files", "D3D Shader Cache"}, true, dir, filepath.Join(dir, "r.json")),
		"compactar.ps1": buildCompactScript([]Consumer{{ID: "a1", Path: `C:\Users\x\O'Brien\ext4.vhdx`}, {ID: "b2", Path: `C:\y\docker_data.vhdx`}}, dir, filepath.Join(dir, "r.json")),
	}
	for name, body := range scripts {
		p := filepath.Join(dir, name)
		if err := writeScript(p, body); err != nil {
			t.Fatal(err)
		}
		check := `$e=$null; [void][System.Management.Automation.Language.Parser]::ParseFile('` + p + `',[ref]$null,[ref]$e); if ($e.Count) { $e | % { $_.Message + ' @ ' + $_.Extent.StartLineNumber }; exit 1 }`
		out, err := exec.Command(powershellExe(), "-NoProfile", "-NonInteractive", "-Command", check).CombinedOutput()
		if err != nil {
			t.Errorf("%s com erro de sintaxe: %s\n%s", name, out, body)
		}
	}
	s := scripts["limpeza.ps1"]
	for _, want := range []string{"finally", "Remove-ItemProperty", "/sagerun:777", "StartComponentCleanup", "'Temporary Files'"} {
		if !strings.Contains(s, want) {
			t.Errorf("script de limpeza sem %q", want)
		}
	}
	if strings.Contains(s, "ResetBase") {
		t.Error("o DISM não deve usar /ResetBase (impediria desinstalar atualizações)")
	}
	if c := scripts["compactar.ps1"]; !strings.Contains(c, "attach vdisk readonly") || !strings.Contains(c, "O''Brien") {
		t.Error("script de compactação inesperado")
	}
}

// Medição real (somente leitura): só informa.
func TestScanSystemCleanupReal(t *testing.T) {
	s := ScanSystemCleanup(context.Background())
	if s.Capacity == 0 || len(s.Categories) < 8 {
		t.Fatalf("medição incompleta: %+v", s)
	}
	t.Logf("%s livre %s de %s, %d ms", s.Drive, FormatBytes(s.Free), FormatBytes(s.Capacity), s.DurationMs)
	for _, c := range s.Categories {
		t.Logf("  %-45s %10s (total %s, conhecido=%v) %s", c.Name, FormatBytes(c.Size), FormatBytes(c.Total), c.SizeKnown, c.Note)
	}
	for _, c := range s.Consumers {
		t.Logf("  [%s] %-50s %10s %v %s", c.Kind, c.Name, FormatBytes(c.Size), c.Actions, c.State)
		if c.Docker != nil {
			t.Logf("      docker: rodando=%v recuperável=%s %s", c.Docker.Running, FormatBytes(c.Docker.Reclaimable), c.Docker.Note)
		}
	}
}
