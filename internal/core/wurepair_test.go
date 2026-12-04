package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func runPS(t *testing.T, script string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "teste.ps1")
	if err := writeScript(f, script); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(powershellExe(), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", f)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// O script de reparo não roda nos testes (pararia os serviços do Windows):
// aqui só o PowerShell confere que não há erro de sintaxe.
func TestWURepairScriptParses(t *testing.T) {
	dir := t.TempDir()
	s := filepath.Join(dir, "reparo.ps1")
	if err := writeScript(s, buildWURepairScript(filepath.Join(dir, "resultado.json"))); err != nil {
		t.Fatal(err)
	}
	out := runPS(t, "$e = $null; [void][Management.Automation.Language.Parser]::ParseFile("+psq(s)+", [ref]$null, [ref]$e); if ($e) { $e | ForEach-Object { $_.ToString() } } else { 'ok' }")
	if out != "ok" {
		t.Fatalf("erros de sintaxe no script:\n%s", out)
	}
}

// A parte que grava o andamento roda de verdade (sem tocar em nada do
// Windows) e o resultado tem de ser lido pelo Raio-X.
func TestWURepairProgressFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "20261204-120000"+wuRepairSuffix)
	os.MkdirAll(dir, 0o700)
	full := buildWURepairScript(filepath.Join(dir, "resultado.json"))
	head, _, ok := strings.Cut(full, "\n$svc = ")
	if !ok {
		t.Fatal("não achei o início das etapas no script")
	}
	runPS(t, head+"\nSet-Step 0 'run' ''\nSet-Step 0 'ok' 'Serviços parados.'\n$res.renamed += 'C:\\Windows\\SoftwareDistribution.raiox-x'\nSet-Step 1 'warn' 'catroot2: em uso'\n")

	st, err := WindowsUpdateRepairStatus(root)
	if err != nil || st == nil {
		t.Fatalf("status: %v %v", st, err)
	}
	if st.Done || st.Stale || st.Started == 0 || len(st.Steps) != len(wuRepairSteps) {
		t.Fatalf("%+v", st)
	}
	if st.Steps[0].State != "ok" || st.Steps[0].Note != "Serviços parados." || st.Steps[1].State != "warn" || st.Steps[2].State != "wait" {
		t.Fatalf("etapas: %+v", st.Steps)
	}
	if len(st.Renamed) != 1 || !strings.HasSuffix(st.Renamed[0], "SoftwareDistribution.raiox-x") {
		t.Fatalf("pastas guardadas: %v", st.Renamed)
	}
	if st.Steps[3].Title != "Reparar a imagem do Windows (DISM)" {
		t.Fatalf("título com acento: %q", st.Steps[3].Title)
	}
}

func TestWURepairStatusPicksNewest(t *testing.T) {
	root := t.TempDir()
	if st, err := WindowsUpdateRepairStatus(filepath.Join(root, "nao-existe")); st != nil || err != nil {
		t.Fatalf("sem pasta: %v %v", st, err)
	}
	write := func(name, body string) string {
		d := filepath.Join(root, name)
		os.MkdirAll(d, 0o700)
		if body != "" {
			os.WriteFile(filepath.Join(d, "resultado.json"), []byte(body), 0o600)
		}
		return d
	}
	write("20261201-100000"+wuRepairSuffix, `{"started":1,"finished":2,"done":true,"steps":[]}`)
	write("20261203-100000"+wuRepairSuffix, "") // aviso de administrador recusado: sem resultado
	write("20261202-100000-outra-coisa", `{"done":false}`)
	old := write("20261202-100000"+wuRepairSuffix, `{"started":5,"finished":0,"done":false,"steps":[]}`)
	past := time.Now().Add(-4 * time.Hour)
	os.Chtimes(filepath.Join(old, "resultado.json"), past, past)

	st, _ := WindowsUpdateRepairStatus(root)
	if st == nil || st.Dir != old || st.Done || !st.Stale {
		t.Fatalf("devia pegar o de 02/12, parado há horas: %+v", st)
	}
}

func TestOpenWindowsUpdateSettingsOnlyKnownPages(t *testing.T) {
	if err := OpenWindowsUpdateSettings("ms-settings:qualquer"); err == nil {
		t.Fatal("página fora da lista não pode abrir")
	}
}
