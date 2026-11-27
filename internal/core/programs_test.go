package core

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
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

// Programa apagado sem passar pelo desinstalador: a chave continua, mas a
// pasta e o desinstalador sumiram. Usa uma chave temporária fora da lista real.
func TestOrphanUninstallEntry(t *testing.T) {
	base := filepath.Join(t.TempDir(), "Programa")
	sub := `SOFTWARE\RaioXTesteOrfao` + strconv.FormatInt(time.Now().UnixNano(), 36)
	defer func() { _ = registry.DeleteKey(registry.CURRENT_USER, sub) }()
	r := uninstallRoot{root: registry.CURRENT_USER, tag: "HKCU", scope: "Este usuário"}
	read := func(loc, uninst string) InstalledApp {
		t.Helper()
		k, _, err := registry.CreateKey(registry.CURRENT_USER, sub, registry.ALL_ACCESS)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		_ = k.SetStringValue("DisplayName", "Programa Teste")
		_ = k.SetStringValue("InstallLocation", loc)
		_ = k.SetStringValue("UninstallString", uninst)
		a, ok := entryFromKey(r, "x", k)
		if !ok {
			t.Fatal("entrada não lida")
		}
		return a
	}
	exe := filepath.Join(base, "Desinstalar.exe")

	gone := read(base, `"`+exe+`"`)
	if !gone.LocationMissing || !gone.Orphan || gone.CanUninstall || !strings.Contains(gone.UninstallNote, "não existe mais") {
		t.Errorf("órfão não detectado: %+v", gone)
	}
	unquoted := read(base, exe+` /S`)
	if !unquoted.Orphan || unquoted.CanUninstall {
		t.Errorf("órfão sem aspas não detectado: %+v", unquoted)
	}

	write(t, exe, 10)
	ok := read(base, `"`+exe+`" /S`)
	if ok.LocationMissing || ok.Orphan || !ok.CanUninstall {
		t.Errorf("programa presente marcado como órfão: %+v", ok)
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	half := read(base, `"`+exe+`"`) // pasta ainda existe, só o desinstalador sumiu
	if half.LocationMissing || half.Orphan || half.CanUninstall {
		t.Errorf("desinstalador ausente com pasta presente: %+v", half)
	}
}

func TestAppIcons(t *testing.T) {
	wd, _ := os.LookupEnv("WINDIR")
	notepad := InstalledApp{ID: "HKLM64|x", Kind: "win32", iconSrc: `"` + filepath.Join(wd, "notepad.exe") + `",0`}
	if ic := AppIcon(notepad); !strings.HasPrefix(ic, "data:image/png;base64,") || len(ic) < 200 {
		t.Fatalf("ícone do Bloco de Notas não extraído: %.60q", ic)
	}
	if ic := AppIcon(InstalledApp{ID: "HKLM64|y", Kind: "win32", iconSrc: `C:\nao\existe.exe,0`}); ic != "" {
		t.Error("arquivo inexistente deveria ficar sem ícone")
	}
	// lista real: só informa a cobertura
	res := ListInstalledApps(context.Background())
	var win, winOK, store, storeOK int
	start := time.Now()
	for _, a := range res.Apps {
		if a.System {
			continue
		}
		ok := AppIcon(a) != ""
		if a.Kind == "store" {
			store++
			if ok {
				storeOK++
			}
		} else {
			win++
			if ok {
				winOK++
			}
		}
	}
	t.Logf("ícones: programas %d/%d, Store %d/%d, em %v", winOK, win, storeOK, store, time.Since(start))
	if win > 10 && winOK*2 < win {
		t.Errorf("poucos programas com ícone: %d/%d", winOK, win)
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

// Data só com o dia: a hora vem da pasta ou do registro, se forem do mesmo dia.
func TestInstallTimeOfDay(t *testing.T) {
	informed, ok := parseInstallDate(time.Now().Format("20060102"))
	if !ok {
		t.Fatal("data de hoje não foi lida")
	}
	dir := t.TempDir() // criada agora
	later := time.Now().Add(time.Minute).UnixMilli()
	apps := []InstalledApp{
		{Kind: "win32", Name: "pasta", Installed: informed, dayOnly: true, dateFolder: dir, keyTime: later},
		{Kind: "win32", Name: "registro", Installed: informed, dayOnly: true, keyTime: later},
		{Kind: "win32", Name: "outro dia", Installed: informed, dayOnly: true, keyTime: informed - 2*dayMs},
	}
	fillRegistryDates(apps)
	if f := folderCreated(dir); apps[0].Installed != f || localDay(f) != localDay(informed) {
		t.Errorf("pasta: %d, esperado %d", apps[0].Installed, f)
	}
	if apps[1].Installed != later {
		t.Errorf("registro: %d, esperado %d", apps[1].Installed, later)
	}
	if apps[2].Installed != informed {
		t.Errorf("outro dia: não deveria mudar (%d)", apps[2].Installed)
	}
}
