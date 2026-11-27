package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestResolveCommand(t *testing.T) {
	win := os.Getenv("WINDIR")
	cases := []struct{ cmd, state string }{
		{`"` + win + `\System32\notepad.exe" /x`, "ok"},
		{`%windir%\System32\notepad.exe`, "ok"},
		{`notepad.exe`, "ok"},
		{`"C:\Nao Existe\Raio X\app.exe" --min`, "missing"},
		{`C:\Nao Existe\Raio X\app.exe --min`, "missing"},
		{`rundll32.exe C:\Nao Existe\x.dll,Start`, "missing"},
		{`programa-que-nao-existe.exe`, "unknown"},
		{``, "unknown"},
	}
	for _, c := range cases {
		if _, st := resolveCommand(c.cmd); st != c.state {
			t.Errorf("%q: esperado %s, veio %s", c.cmd, c.state, st)
		}
	}
}

func TestRegFileValue(t *testing.T) {
	b := regFileValue(regFileKey(`HKCU\`+runSub, "S-1-5-21-1"), `My "App"`, `C:\x\a.exe -q`, false)
	if b[0] != 0xFF || b[1] != 0xFE {
		t.Fatal("sem BOM UTF-16")
	}
	u := make([]uint16, (len(b)-2)/2)
	for i := range u {
		u[i] = uint16(b[2+2*i]) | uint16(b[3+2*i])<<8
	}
	s := string(utf16.Decode(u))
	for _, want := range []string{`[HKEY_USERS\S-1-5-21-1\Software\Microsoft\Windows\CurrentVersion\Run]`, `"My \"App\""="C:\\x\\a.exe -q"`} {
		if !strings.Contains(s, want) {
			t.Errorf("faltou %q em:\n%s", want, s)
		}
	}
	if !strings.Contains(string(regFileValue(`HKEY_LOCAL_MACHINE`+`\X`, "n", "%a%", true)), "h\x00e\x00x\x00(\x002\x00)") {
		t.Error("REG_EXPAND_SZ deveria usar hex(2)")
	}
}

func TestStartupScriptsParse(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.ps1")
	if err := writeScript(p, "$linkFiles = @('a''b.lnk')\n"+startupScript); err != nil {
		t.Fatal(err)
	}
	if e := psParseErrors(t, p); e != "" {
		t.Error(e)
	}
}

// Leitura real (somente leitura): só informa.
func TestListStartupReal(t *testing.T) {
	r := ListStartup(context.Background())
	if r.Warning != "" {
		t.Log("aviso:", r.Warning)
	}
	for _, it := range r.Items {
		t.Logf("%-8s on=%-5v run=%-5v %-7s adm=%-5v rm=%-5v %-40.40s | %-25.25s | %s", it.Source, it.Enabled, it.Running, it.FileState, it.NeedsAdmin, it.CanRemove, it.Name, it.Publisher, it.Path)
	}
	t.Logf("%d entradas em %d ms", len(r.Items), r.DurationMs)
}

// O caminho rápido precisa achar o mesmo que o PowerShell (somente leitura).
func TestStartupFastMatchesPowerShell(t *testing.T) {
	fast, err := comStartup(nil)
	if err != nil {
		t.Fatal(err)
	}
	svcs, err := readServices()
	if err != nil {
		t.Fatal(err)
	}
	slow, err := runStartupScript(context.Background(), nil)
	if err != nil {
		t.Skip(err)
	}
	key := func(p, n string) string { return strings.ToLower(p + n) }
	got := map[string]psTask{}
	for _, x := range fast.Tasks {
		got[key(x.Path, x.Name)] = x
	}
	for _, x := range slow.Tasks {
		f, ok := got[key(x.Path, x.Name)]
		if !ok {
			t.Errorf("tarefa faltando no caminho rápido: %s%s", x.Path, x.Name)
			continue
		}
		if f.State != x.State && !(x.State == "Queued" || f.State == "Ready") {
			t.Errorf("%s: estado %s x %s", x.Name, f.State, x.State)
		}
		if len(f.Actions) != len(x.Actions) || (len(f.Actions) > 0 && f.Actions[0].Exe != x.Actions[0].Exe) {
			t.Errorf("%s: ações diferentes %+v x %+v", x.Name, f.Actions, x.Actions)
		}
	}
	if len(fast.Tasks) != len(slow.Tasks) {
		t.Errorf("tarefas: rápido %d, PowerShell %d", len(fast.Tasks), len(slow.Tasks))
	}
	// o WMI omite alguns serviços hospedados no svchost (que a tela não mostra)
	shown := func(list []psService) int {
		n := 0
		for _, s := range list {
			if !strings.Contains(strings.ToLower(s.Path), `\svchost.exe`) {
				n++
			}
		}
		return n
	}
	if a, b := shown(svcs), shown(slow.Services); a != b {
		t.Errorf("serviços: rápido %d, PowerShell %d", a, b)
	}
	t.Logf("%d tarefas, %d serviços", len(fast.Tasks), len(svcs))
}
