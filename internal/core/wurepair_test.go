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

// fakeWindowsDir troca a pasta do Windows por uma temporária.
func fakeWindowsDir(t *testing.T) string {
	t.Helper()
	win := t.TempDir()
	os.MkdirAll(filepath.Join(win, "System32"), 0o700)
	old := wuWindowsDir
	wuWindowsDir = func() string { return win }
	t.Cleanup(func() { wuWindowsDir = old })
	return win
}

func mkFile(t *testing.T, p string, n int) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, make([]byte, n), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestListWUOldCaches(t *testing.T) {
	win := fakeWindowsDir(t)
	os.MkdirAll(filepath.Join(win, "SoftwareDistribution"), 0o700) // a nova, que o Windows recriou
	sd := filepath.Join(win, "SoftwareDistribution.raiox-20261204-113529")
	mkFile(t, filepath.Join(sd, "Download", "a.cab"), 1000)
	mkFile(t, filepath.Join(sd, "b.log"), 24)
	cr := filepath.Join(win, "System32", "catroot2.raiox-20261204-113529")
	mkFile(t, filepath.Join(cr, "edb.log"), 500)
	// o que não pode aparecer
	os.MkdirAll(filepath.Join(win, "SoftwareDistribution.old"), 0o700)
	os.MkdirAll(filepath.Join(win, "SoftwareDistribution.raiox-abc"), 0o700)
	os.MkdirAll(filepath.Join(win, "catroot2.raiox-20261204-113529"), 0o700) // pasta certa no lugar errado
	mkFile(t, filepath.Join(win, "SoftwareDistribution.raiox-20261101-000000"), 10) // arquivo, não pasta
	junction(t, filepath.Join(win, "SoftwareDistribution.raiox-20261102-000000"), t.TempDir())

	got := ListWUOldCaches()
	if len(got) != 2 {
		t.Fatalf("esperava 2 pastas, veio %+v", got)
	}
	by := map[string]WUOldCache{}
	for _, c := range got {
		by[c.Kind] = c
	}
	s, c := by["SoftwareDistribution"], by["catroot2"]
	if s.Path != sd || s.Size != 1024 || s.Files != 2 || !s.Live || s.Saved == 0 {
		t.Fatalf("SoftwareDistribution: %+v", s)
	}
	if c.Path != cr || c.Size != 500 || c.Live {
		t.Fatalf("catroot2 (sem a pasta nova, Live tem de ser falso): %+v", c)
	}
	if time.UnixMilli(s.Saved).Format("20060102-150405") != "20261204-113529" {
		t.Fatalf("data do reparo: %v", time.UnixMilli(s.Saved))
	}

	// só apaga o que a lista encontrou, e só com a pasta nova no lugar
	if _, err := DeleteWUOldCaches([]string{filepath.Join(win, "SoftwareDistribution")}, t.TempDir()); err == nil {
		t.Fatal("a pasta em uso nunca pode ser apagada")
	}
	if _, err := DeleteWUOldCaches([]string{cr}, t.TempDir()); err == nil || !strings.Contains(err.Error(), "catroot2") {
		t.Fatalf("sem a catroot2 nova não pode apagar a antiga: %v", err)
	}
	if _, err := DeleteWUOldCaches(nil, t.TempDir()); err == nil {
		t.Fatal("lista vazia")
	}
}

// O script de remoção roda de verdade em pastas temporárias (sem
// administrador): apaga a pasta certa, recusa nome estranho e não segue
// junções lá dentro.
func TestWUOldCacheScript(t *testing.T) {
	root := t.TempDir()
	ok := filepath.Join(root, "SoftwareDistribution.raiox-20261204-113529")
	mkFile(t, filepath.Join(ok, "Download", "x.cab"), 10)
	outside := t.TempDir()
	mkFile(t, filepath.Join(outside, "importante.txt"), 5)
	junction(t, filepath.Join(ok, "link"), outside)
	odd := filepath.Join(root, "Outra pasta")
	os.MkdirAll(odd, 0o700)
	gone := filepath.Join(root, "catroot2.raiox-20261204-113529")

	out := filepath.Join(t.TempDir(), "resultado.json")
	runPS(t, buildWUOldCacheScript([]string{ok, odd, gone}, out))
	r, err := readScriptResults(out)
	if err != nil {
		t.Fatal(err)
	}
	if !r["0"].OK || !pathMissing(ok) {
		t.Fatalf("devia apagar a pasta antiga: %+v", r["0"])
	}
	if pathMissing(filepath.Join(outside, "importante.txt")) {
		t.Fatal("seguiu a junção e apagou o que estava fora")
	}
	if r["1"].OK || pathMissing(odd) {
		t.Fatalf("nome estranho tinha de ser preservado: %+v", r["1"])
	}
	if !r["2"].OK || r["2"].Msg != "Já não existia." {
		t.Fatalf("pasta que não existe: %+v", r["2"])
	}
}

// Lista as pastas antigas deste computador (só lê). Roda só com RAIOX_LIVE=1.
func TestListWUOldCachesAqui(t *testing.T) {
	if os.Getenv("RAIOX_LIVE") != "1" {
		t.Skip("só com RAIOX_LIVE=1")
	}
	for _, c := range ListWUOldCaches() {
		t.Logf("%s: %.2f GB em %d arquivos, guardada em %s, pasta nova no lugar: %v", c.Path, float64(c.Size)/(1<<30), c.Files, time.UnixMilli(c.Saved).Format("02/01/2006 15:04"), c.Live)
	}
}

func TestOpenWindowsUpdateSettingsOnlyKnownPages(t *testing.T) {
	if err := OpenWindowsUpdateSettings("ms-settings:qualquer"); err == nil {
		t.Fatal("página fora da lista não pode abrir")
	}
}
