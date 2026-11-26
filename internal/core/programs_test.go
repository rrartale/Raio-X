package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseInstallDate(t *testing.T) {
	cases := map[string]string{
		"20240315":   "2024-03-15",
		"2023-11-02": "2023-11-02",
		"25/12/2022": "2022-12-25",
		"03/04/2021": "2021-03-04", // ambíguo: segue o padrão americano (MM/DD)
	}
	for in, want := range cases {
		ms, ok := parseInstallDate(in)
		if !ok {
			t.Errorf("%q não foi entendido", in)
			continue
		}
		if got := time.UnixMilli(ms).Format("2006-01-02"); got != want {
			t.Errorf("%q = %s, esperado %s", in, got, want)
		}
	}
	for _, bad := range []string{"", "abc", "20241399", "1899-01-01", "31/02/2024"} {
		if _, ok := parseInstallDate(bad); ok {
			t.Errorf("%q deveria ser recusado", bad)
		}
	}
}

func TestSplitCommandLine(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Meu Programa")
	exe := filepath.Join(dir, "unins000.exe")
	write(t, exe, 10)
	cases := []struct{ in, exe, args string }{
		{`"` + exe + `" /SILENT`, exe, "/SILENT"},
		{exe + ` /x /y`, exe, "/x /y"},
		{exe, exe, ""},
	}
	for _, c := range cases {
		e, a, err := splitCommandLine(c.in)
		if err != nil || e != c.exe || a != c.args {
			t.Errorf("%q → (%q, %q, %v)", c.in, e, a, err)
		}
	}
	e, a, err := splitCommandLine(`MsiExec.exe /X{12345678-1234-1234-1234-123456789012}`)
	if err != nil || !strings.EqualFold(filepath.Base(e), "msiexec.exe") || !strings.HasPrefix(a, "/X{") {
		t.Errorf("MsiExec → (%q, %q, %v)", e, a, err)
	}
	if _, _, err := splitCommandLine(`C:\nao\existe\uninst.exe /S`); err == nil {
		t.Error("desinstalador inexistente deveria falhar")
	}
}

func TestParseAppx(t *testing.T) {
	js := "\ufeff" + `[{"full":"A_1.0.0.0_x64__abc","name":"Contoso.App","display":"Contoso","publisher":"Contoso Ltda","version":"1.0.0.0","arch":"X64","installed":1700000000000,"location":"C:\\x","sig":"Store"},
	{"full":"Microsoft.Windows.Shell_1_neutral__x","name":"Microsoft.Windows.Shell","display":"ms-resource:AppName","version":"1.0.0.0","arch":"Neutral","sig":"System"}]`
	apps, err := parseAppx([]byte(js))
	if err != nil || len(apps) != 2 {
		t.Fatalf("parseAppx: %v %d", err, len(apps))
	}
	if apps[0].Name != "Contoso" || apps[0].Kind != "store" || apps[0].Arch != "64 bits" || apps[0].Installed != 1700000000000 || !apps[0].CanUninstall {
		t.Errorf("app da Store: %+v", apps[0])
	}
	if apps[1].Name != "Microsoft.Windows.Shell" || !apps[1].System || apps[1].CanUninstall {
		t.Errorf("componente do sistema: %+v", apps[1])
	}
}

func TestFillRegistryDatesIgnoresBulkRewrite(t *testing.T) {
	inst := time.Date(2023, 1, 10, 12, 0, 0, 0, time.Local).UnixMilli()
	bulk := time.Date(2024, 12, 13, 9, 0, 0, 0, time.Local).UnixMilli()
	upd := time.Date(2025, 6, 1, 9, 0, 0, 0, time.Local).UnixMilli()
	dir := t.TempDir()
	var apps []InstalledApp
	for i := 0; i < 8; i++ { // oito chaves regravadas no mesmo dia
		apps = append(apps, InstalledApp{Kind: "win32", Installed: inst, keyTime: bulk + int64(i)*60000})
	}
	apps = append(apps,
		InstalledApp{Kind: "win32", Installed: inst, keyTime: upd},  // atualização real
		InstalledApp{Kind: "win32", keyTime: bulk, dateFolder: dir}, // sem data: usa a pasta
		InstalledApp{Kind: "win32", keyTime: bulk},                  // sem data e sem pasta
		InstalledApp{Kind: "win32", keyTime: upd + 3*dayMs},         // sem data: usa o registro
	)
	fillRegistryDates(apps)
	if apps[0].Updated != 0 || apps[0].UpdatedNote == "" {
		t.Errorf("regravação em massa não deveria virar atualização: %+v", apps[0])
	}
	if apps[8].Updated != upd {
		t.Errorf("atualização real perdida: %+v", apps[8])
	}
	if apps[9].Installed == 0 || !strings.Contains(apps[9].InstalledNote, "pasta") {
		t.Errorf("deveria estimar pela pasta: %+v", apps[9])
	}
	if apps[10].Installed != 0 {
		t.Errorf("data em massa não deveria virar instalação: %+v", apps[10])
	}
	if apps[11].Installed != upd+3*dayMs {
		t.Errorf("deveria estimar pelo registro: %+v", apps[11])
	}
}

// Lê o registro e a Store de verdade (somente leitura).
func TestListInstalledAppsReal(t *testing.T) {
	res := ListInstalledApps(context.Background())
	var win32, store, withDate, withSize int
	for _, a := range res.Apps {
		if a.Name == "" || a.ID == "" {
			t.Fatalf("entrada sem nome/ID: %+v", a)
		}
		switch a.Kind {
		case "win32":
			win32++
		case "store":
			store++
		}
		if a.Installed > 0 {
			withDate++
		}
		if a.Size > 0 {
			withSize++
		}
	}
	t.Logf("%d programas, %d apps da Store, %d com data, %d com tamanho, %d ms; erro Store: %q", win32, store, withDate, withSize, res.DurationMs, res.StoreError)
	days := map[string]int{}
	for _, a := range res.Apps {
		if a.Updated > 0 {
			days[time.UnixMilli(a.Updated).Format("2006-01-02")]++
		}
	}
	t.Logf("datas de atualização (dia: quantidade): %v", days)
	if win32 == 0 {
		t.Error("nenhum programa encontrado no registro")
	}
	if res.StoreError != "" {
		t.Error(res.StoreError)
	}
}

func TestMeasureAppFolders(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "app", "a.bin"), 1000)
	write(t, filepath.Join(dir, "app", "sub", "b.bin"), 500)
	g := NewGuard()
	wd, _ := os.LookupEnv("WINDIR")
	out := MeasureAppFolders(context.Background(), g, map[string]string{"ok": filepath.Join(dir, "app"), "win": wd, "raiz": `C:\`, "sumiu": filepath.Join(dir, "nao")})
	by := map[string]AppSize{}
	for _, r := range out {
		by[r.ID] = r
	}
	if by["ok"].Size != 1500 || by["ok"].Files != 2 {
		t.Errorf("medição: %+v", by["ok"])
	}
	for _, id := range []string{"win", "raiz", "sumiu"} {
		if by[id].Size != 0 || by[id].Note == "" {
			t.Errorf("%s deveria ser recusado: %+v", id, by[id])
		}
	}
}
