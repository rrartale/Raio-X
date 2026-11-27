package core

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"
)

// lnk falso: só precisa conter o caminho em UTF-16, como os atalhos reais.
func fakeLnk(t *testing.T, path, target string) {
	t.Helper()
	b := []byte("L\x00\x00\x00 cabecalho ")
	for _, u := range utf16.Encode([]rune(target)) {
		b = append(b, byte(u), byte(u>>8))
	}
	b = append(b, 0, 0)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func setKey(t *testing.T, sub string, vals map[string]string) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, sub, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	for n, v := range vals {
		if err := k.SetStringValue(n, v); err != nil {
			t.Fatal(err)
		}
	}
}

func hkcuExists(sub string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, sub, registry.READ)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// Plano, limpeza real (sem administrador: tudo é do usuário) e desfazer.
func TestOrphanPlanCleanupAndUndo(t *testing.T) {
	g := NewGuard()
	tmp := t.TempDir()
	name := "RaioXTesteOrfao" + strconv.FormatInt(time.Now().UnixNano(), 36)
	missing := filepath.Join(tmp, "ZetaOrfaoApp") // nunca criada: o programa "foi apagado"
	top := `SOFTWARE\` + name
	uninst := `SOFTWARE\` + name + `-Lista`
	defer func() {
		_, _ = runReg("delete", `HKCU\`+top, "/f")
		_, _ = runReg("delete", `HKCU\`+uninst, "/f")
	}()
	setKey(t, top+`\Installer`, map[string]string{"InstallLocation": missing, "Version": "1.0"})
	setKey(t, top+`\Prefs`, map[string]string{"Tema": `C:\outro\lugar`}) // não aponta para a pasta: fica
	setKey(t, uninst, map[string]string{"DisplayName": name, "Publisher": "Zeta", "InstallLocation": missing, "UninstallString": `"` + missing + `\Desinstalar.exe"`})

	menu := filepath.Join(tmp, "perfil", "Menu")
	fakeLnk(t, filepath.Join(menu, name, name+".lnk"), missing+`\App.exe`)
	fakeLnk(t, filepath.Join(menu, name, "Outro.lnk"), `C:\Outro Programa\outro.exe`)
	fakeLnk(t, filepath.Join(menu, "Parecido.lnk"), missing+`X\App.exe`) // prefixo igual, outra pasta

	k, err := registry.OpenKey(registry.CURRENT_USER, uninst, registry.READ)
	if err != nil {
		t.Fatal(err)
	}
	a, ok := entryFromKey(uninstallRoot{root: registry.CURRENT_USER, tag: "HKCU"}, "x", k)
	k.Close()
	if !ok || !a.Orphan {
		t.Fatalf("entrada órfã não reconhecida: %+v", a)
	}
	a.ID = "HKCU|x"
	env := orphanEnv{
		software:  []regRoot{{registry.CURRENT_USER, 0, "HKCU", true}},
		softSub:   "SOFTWARE",
		shortcuts: []leftoverRoot{{menu, true, true}},
		profile:   filepath.Join(tmp, "perfil"),
	}
	p, err := planOrphan(g, a, regLoc{registry.CURRENT_USER, 0, uninst}, nil, env)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string][]string{}
	for _, it := range p.Items {
		kinds[it.Kind] = append(kinds[it.Kind], it.Path)
	}
	if len(kinds["regkey"]) != 1 || kinds["regkey"][0] != `HKCU\`+top+`\Installer` {
		t.Errorf("chave do instalador: %v (a chave Prefs não aponta para a pasta e deve ficar)", kinds["regkey"])
	}
	if len(kinds["shortcut"]) != 1 || !strings.HasSuffix(kinds["shortcut"][0], name+".lnk") {
		t.Errorf("atalhos: %v", kinds["shortcut"])
	}
	if len(kinds["folder"]) != 1 || len(kinds["uninstall"]) != 1 || p.Items[len(p.Items)-1].Kind != "uninstall" {
		t.Errorf("itens inesperados: %+v", p.Items)
	}
	if p.NeedsAdmin {
		t.Error("tudo é do usuário: não deveria pedir administrador")
	}

	j, _ := NewJournal(filepath.Join(tmp, "ops"))
	res, err := runOrphanPlan(p, j, filepath.Join(tmp, "registro"), false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 0 || res.Removed != 3 {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	if hkcuExists(top+`\Installer`) || hkcuExists(uninst) {
		t.Fatal("as chaves deveriam ter sido apagadas")
	}
	if !hkcuExists(top + `\Prefs`) {
		t.Fatal("a chave que não aponta para a pasta deveria continuar")
	}
	if exists(filepath.Join(menu, name, name+".lnk")) || !exists(filepath.Join(menu, name, "Outro.lnk")) || !exists(filepath.Join(menu, "Parecido.lnk")) {
		t.Fatal("só o atalho do programa deveria ir para a Lixeira")
	}
	for _, o := range res.Items {
		if o.Kind == "folder" && o.Status != "kept" {
			t.Errorf("a pasta com outro atalho deveria ficar: %+v", o)
		}
		if (o.Kind == "regkey" || o.Kind == "uninstall") && (o.Backup == "" || !exists(o.Backup)) {
			t.Errorf("sem cópia .reg: %+v", o)
		}
	}
	ops := j.List()
	if len(ops) != 1 || ops[0].Type != "orphan" || len(ops[0].RegKeys) != 2 || len(ops[0].Trashed) != 1 {
		t.Fatalf("histórico inesperado: %+v", ops)
	}

	ur, err := j.Undo(ops[0].ID, g)
	if err != nil {
		t.Fatal(err)
	}
	if ur.Restored != 2 || !hkcuExists(top+`\Installer`) || !hkcuExists(uninst) {
		t.Fatalf("as chaves deveriam voltar: %+v", ur)
	}
	if again := j.List(); again[0].RegPending != 0 {
		t.Fatalf("restauração não registrada: %+v", again[0])
	}
}

func TestOrphanPlanRefusesInstalledProgram(t *testing.T) {
	g := NewGuard()
	dir := t.TempDir()
	a := InstalledApp{ID: "HKCU|y", Name: "Presente", Location: dir}
	if _, err := planOrphan(g, a, regLoc{registry.CURRENT_USER, 0, `SOFTWARE\nada`}, nil, orphanEnv{}); err == nil {
		t.Fatal("programa com pasta existente não pode ser limpo por aqui")
	}
}

func TestOrphanHelpers(t *testing.T) {
	if got := psq(`C:\O'Brien\x`); got != `'C:\O''Brien\x'` {
		t.Errorf("psq = %s", got)
	}
	dirs := []string{`C:\Program Files\Zeta`}
	for in, want := range map[string]bool{
		`"C:\Program Files\Zeta\z.exe" -x`: true,
		`c:\program files\zeta`:            true,
		`C:\Program Files\ZetaPlus\z.exe`:  false,
		`C:\Program Files\Outro`:           false,
	} {
		if pointsInto(in, dirs) != want {
			t.Errorf("pointsInto(%q) != %v", in, want)
		}
	}
	l := regLoc{registry.LOCAL_MACHINE, registry.WOW64_32KEY, `SOFTWARE\Zeta`}
	if l.display() != `HKLM\SOFTWARE\WOW6432Node\Zeta` {
		t.Errorf("display 32 bits: %s", l.display())
	}
	u := regLoc{registry.CURRENT_USER, 0, `SOFTWARE\Zeta`}
	if u.forScript("S-1-5-21-1") != `HKU\S-1-5-21-1\SOFTWARE\Zeta` {
		t.Errorf("forScript: %s", u.forScript("S-1-5-21-1"))
	}
	if !sameIDs([]OrphanItem{{ID: "a"}, {ID: "b"}}, []string{"b", "a"}) || sameIDs([]OrphanItem{{ID: "a"}}, []string{"a", "b"}) {
		t.Error("sameIDs")
	}
}
