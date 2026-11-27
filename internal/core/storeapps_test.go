package core

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func psParseErrors(t *testing.T, path string) string {
	t.Helper()
	check := `$e=$null; [void][System.Management.Automation.Language.Parser]::ParseFile('` + path + `',[ref]$null,[ref]$e); if ($e.Count) { $e | % { $_.Message + ' @ ' + $_.Extent.StartLineNumber }; exit 1 }`
	out, err := exec.Command(powershellExe(), "-NoProfile", "-NonInteractive", "-Command", check).CombinedOutput()
	if err != nil {
		return string(out)
	}
	return ""
}

func TestStoreScripts(t *testing.T) {
	dir := t.TempDir()
	full := "Microsoft.WindowsCalculator_11.2405.2.0_x64__8wekyb3d8bbwe"
	for _, action := range []string{"uninstall", "reset", "terminate"} {
		s, err := buildStoreScript(full, `C:\Program Files\WindowsApps\O'Brien`, action)
		if err != nil {
			t.Fatal(action, err)
		}
		p := filepath.Join(dir, action+".ps1")
		if err := writeScript(p, "$out = 'x'\n"+s); err != nil {
			t.Fatal(err)
		}
		if e := psParseErrors(t, p); e != "" {
			t.Errorf("%s com erro de sintaxe: %s\n%s", action, e, s)
		}
		if !strings.Contains(s, "O''Brien") {
			t.Error("pasta sem aspas escapadas")
		}
	}
	for _, bad := range []string{"x; Remove-Item C:\\", "a'b_1.0_x64__abc", "", "Foo"} {
		if _, err := buildStoreScript(bad, `C:\x`, "uninstall"); err == nil {
			t.Errorf("aceitou pacote inválido %q", bad)
		}
	}
	if _, err := buildStoreScript(full, `C:\x`, "format"); err == nil {
		t.Error("aceitou ação desconhecida")
	}
	if _, err := buildStoreScript(full, "", "terminate"); err == nil {
		t.Error("encerrar sem pasta não deveria ser possível")
	}
	p := filepath.Join(dir, "ponto.ps1")
	if err := writeScript(p, buildRestoreScript("Raio-X: antes de desinstalar O'Brien", filepath.Join(dir, "r.json"))); err != nil {
		t.Fatal(err)
	}
	if e := psParseErrors(t, p); e != "" {
		t.Errorf("script do ponto de restauração com erro: %s", e)
	}
}

// Todos os pacotes reais (somente leitura) precisam passar na validação.
func TestStoreNamesReal(t *testing.T) {
	apps, err := listStoreApps(context.Background())
	if err != nil {
		t.Skip(err)
	}
	for _, a := range apps {
		if !reAppxFull.MatchString(a.Source) {
			t.Errorf("nome de pacote real recusado: %q", a.Source)
		}
	}
	t.Logf("%d pacotes conferidos; proteção do sistema: %+v", len(apps), GetRestoreStatus())
}

func TestWindowsToolsExist(t *testing.T) {
	got := ListWindowsTools()
	if len(got) < 12 {
		t.Errorf("poucas ferramentas encontradas: %d", len(got))
	}
	ids := map[string]bool{}
	for _, x := range got {
		if ids[x.ID] {
			t.Errorf("id repetido %s", x.ID)
		}
		ids[x.ID] = true
	}
	for _, want := range []string{"protection", "services", "tasks", "sfc", "dism"} {
		if !ids[want] {
			t.Errorf("faltou %s", want)
		}
	}
	if RunWindowsTool("calc; format c:") == nil {
		t.Error("aceitou ferramenta desconhecida")
	}
}
