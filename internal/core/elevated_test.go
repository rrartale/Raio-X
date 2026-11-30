package core

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// runLoader roda o carregador sem administrador (o mesmo comando da janela
// de administrador, só que sem o aviso do Windows) e devolve o código de saída.
func runLoader(t *testing.T, script string) int {
	t.Helper()
	loader, err := elevatedLoader(script, scriptHash(script))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(powershellExe(), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", loader)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	err = cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0
}

func TestElevatedLoaderRunsCheckedScript(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "saída ' com aspas.txt")
	script := filepath.Join(dir, "teste ' é.ps1")
	if err := writeScript(script, "$out = "+psq(out)+"\nfunction Diz($x) { 'olá ' + $x }\n[IO.File]::WriteAllText($out, (Diz 'mundo'))\n"); err != nil {
		t.Fatal(err)
	}
	if code := runLoader(t, script); code != 0 {
		t.Fatalf("código de saída %d", code)
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "olá mundo" {
		t.Fatalf("o script não rodou certo: %q %v", b, err)
	}
}

func TestElevatedLoaderRefusesChangedScript(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "invasor.txt")
	script := filepath.Join(dir, "medir.ps1")
	if err := writeScript(script, "'ok'\n"); err != nil {
		t.Fatal(err)
	}
	// Outro programa troca o script depois de gravado.
	if err := os.WriteFile(script, []byte("[IO.File]::WriteAllText("+psq(out)+", 'x')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := runLoader(t, script); code != exitScriptChanged {
		t.Fatalf("deveria recusar o script alterado; código %d", code)
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("o script alterado rodou")
	}
}

// Um script de verdade (funções, try/catch, ConvertTo-Json) roda igual pelo carregador.
func TestElevatedLoaderRealScript(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "r.json")
	script := filepath.Join(dir, "medir.ps1")
	if err := writeScript(script, buildRestoreSpaceScript(out)); err != nil {
		t.Fatal(err)
	}
	if code := runLoader(t, script); code != 0 {
		t.Fatalf("código de saída %d", code)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal("o script não gravou o resultado:", err)
	}
	if _, err := parseRestoreJSON(b, time.Now()); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
}

func TestElevatedLoaderNeedsKnownScript(t *testing.T) {
	if _, err := elevatedLoader(`C:\qualquer.ps1`, scriptHash(`C:\qualquer.ps1`)); err == nil {
		t.Fatal("script desconhecido deveria ser recusado")
	}
}
