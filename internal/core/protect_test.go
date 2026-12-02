package core

// Testes da proteção das pastas críticas. Tudo acontece em pastas
// temporárias que fazem o papel de C:\Windows e de C:\ProgramData: nenhum
// arquivo real do Windows é apagado, movido ou alterado.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// fakeWindows monta um "Windows" de mentira numa pasta temporária, com as
// pastas críticas, e põe a proteção dele em uso até o fim do teste.
type fakeWindows struct {
	base, win, data string
	installer       string
	msi             string // um arquivo dentro de Installer
	prot            *Protection
}

func newFakeWindows(t *testing.T) *fakeWindows {
	t.Helper()
	base := t.TempDir()
	// t.TempDir pode vir com nome curto (RUNNER~1); usa o caminho real
	if real, err := finalPath(base); err == nil {
		base = real
	}
	f := &fakeWindows{base: base, win: filepath.Join(base, "Windows"), data: filepath.Join(base, "ProgramData")}
	f.installer = filepath.Join(f.win, "Installer")
	for _, d := range []string{f.installer, filepath.Join(f.win, "WinSxS"), filepath.Join(f.win, `System32\DriverStore`), filepath.Join(f.win, "SysWOW64"),
		filepath.Join(f.win, "servicing"), filepath.Join(f.data, "Package Cache"), filepath.Join(f.win, "Temp"), filepath.Join(base, "Trabalho")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.msi = filepath.Join(f.installer, "1a2b3c.msi")
	write(t, f.msi, 4096)
	f.prot = newProtectionAt(f.win, filepath.Join(f.win, "System32"), f.data)
	t.Cleanup(swapProtection(f.prot))
	return f
}

func mustProtected(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: deveria ser recusado", what)
		return
	}
	if !IsProtectedErr(err) {
		t.Errorf("%s: recusado por outro motivo: %v", what, err)
	}
}

func junction(t *testing.T, link, target string) {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Skipf("não foi possível criar a junction: %v %s", err, out)
	}
}

// Cenário 11: tentativa de exclusão de diretório protegido, por todas as
// portas de saída do aplicativo.
func TestProtectBlocksDirectDelete(t *testing.T) {
	f := newFakeWindows(t)
	mustProtected(t, "shellRecycle(arquivo)", shellRecycle(f.msi))
	mustProtected(t, "shellRecycle(pasta)", shellRecycle(f.installer))
	mustProtected(t, "shellRecycleMany", shellRecycleMany([]string{filepath.Join(f.base, "Trabalho"), f.msi}))
	for i, err := range recycleBatch([]string{f.msi, filepath.Join(f.win, `WinSxS`), filepath.Join(f.data, "Package Cache")}) {
		mustProtected(t, "recycleBatch item "+string(rune('1'+i)), err)
	}
	mustProtected(t, "mover para fora", moveNoReplace(f.msi, filepath.Join(f.base, "Trabalho", "saiu.msi")))
	solto := filepath.Join(f.base, "Trabalho", "solto.msi")
	write(t, solto, 10)
	mustProtected(t, "mover para dentro", moveNoReplace(solto, filepath.Join(f.installer, "entrou.msi")))
	if !exists(f.msi) || !exists(f.installer) || !exists(solto) || !exists(filepath.Join(f.base, "Trabalho")) {
		t.Fatal("algo saiu do lugar")
	}
	// o que não é crítico continua funcionando
	livre := filepath.Join(f.base, "Trabalho", "livre.txt")
	write(t, livre, 10)
	if err := f.prot.CheckModify(livre); err != nil {
		t.Errorf("um arquivo comum foi recusado: %v", err)
	}
	if err := moveNoReplace(livre, filepath.Join(f.base, "Trabalho", "livre2.txt")); err != nil {
		t.Errorf("mover um arquivo comum falhou: %v", err)
	}
	// o Guard das telas recusa as pastas críticas como pasta de trabalho
	g := NewGuard()
	for _, d := range []string{f.installer, filepath.Join(f.win, "WinSxS"), filepath.Join(f.data, "Package Cache")} {
		if _, err := g.ValidateWorkFolder(d); err == nil {
			t.Errorf("%s não pode ser pasta de trabalho", d)
		}
	}
	if g.Critical(f.msi) == "" || g.Critical(livre) != "" {
		t.Error("Critical deveria marcar só o que fica em pasta crítica")
	}
}

// Cenário 12: tentativa de exclusão por caminhos alternativos.
func TestProtectAlternatePaths(t *testing.T) {
	f := newFakeWindows(t)
	alts := map[string]string{
		"maiúsculas":            strings.ToUpper(f.msi),
		"minúsculas":            strings.ToLower(f.msi),
		"barras normais":        strings.ReplaceAll(f.msi, `\`, "/"),
		"prefixo \\\\?\\":       `\\?\` + f.msi,
		"prefixo \\\\.\\":       `\\.\` + f.msi,
		"ponto no fim da pasta": filepath.Join(f.win, "Installer.") + `\1a2b3c.msi`,
		"espaço no fim":         f.msi + " ",
		"ponto no fim":          f.msi + ".",
		"sobe e desce":          filepath.Join(f.win, "Temp") + `\..\Installer\1a2b3c.msi`,
		"sobe pela pasta":       f.installer + `\..\Installer\.\1a2b3c.msi`,
		"fluxo alternativo":     f.msi + "::$DATA",
		"fluxo com nome":        f.msi + ":oculto",
		"barra dupla":           strings.Replace(f.msi, `\Installer\`, `\\Installer\\`, 1),
		"aspas":                 `"` + f.msi + `"`,
	}
	// nome curto (8.3), quando a unidade oferece
	if long, err := windows.UTF16PtrFromString(f.installer); err == nil {
		buf := make([]uint16, 512)
		if n, err := windows.GetShortPathName(long, &buf[0], uint32(len(buf))); err == nil && n > 0 {
			if short := windows.UTF16ToString(buf[:n]); !strings.EqualFold(short, f.installer) {
				alts["nome curto 8.3"] = short + `\1a2b3c.msi`
			}
		}
	}
	for name, p := range alts {
		mustProtected(t, "CheckModify por "+name, f.prot.CheckModify(p))
	}
	for name, p := range alts {
		if strings.Contains(name, "fluxo") || name == "aspas" {
			continue // o Shell nem aceita esses nomes
		}
		mustProtected(t, "shellRecycle por "+name, shellRecycle(p))
	}
	if !exists(f.msi) {
		t.Fatal("o arquivo protegido foi apagado por um caminho alternativo")
	}
	// caminho de dispositivo que não dá para conferir: recusado por segurança
	err := f.prot.CheckModify(`\\?\GLOBALROOT\Device\Inexistente\x.msi`)
	var pe *ProtectedError
	if !errors.As(err, &pe) || !pe.Unresolved {
		t.Errorf("caminho de dispositivo deveria ser recusado por não poder ser conferido: %v", err)
	}
}

// Cenário 13: tentativa de exclusão de diretório superior (apagaria a pasta
// crítica junto).
func TestProtectParentFolders(t *testing.T) {
	f := newFakeWindows(t)
	for _, d := range []string{f.win, filepath.Join(f.win, "System32"), f.data, f.base} {
		err := f.prot.CheckModify(d)
		mustProtected(t, "CheckModify("+d+")", err)
		var pe *ProtectedError
		if errors.As(err, &pe) && !pe.Indirect && !samePath(d, filepath.Join(f.win, "System32")) {
			t.Errorf("%s deveria ser recusada por conter uma pasta crítica: %v", d, err)
		}
		mustProtected(t, "shellRecycle("+d+")", shellRecycle(d))
		mustProtected(t, "moveNoReplace("+d+")", moveNoReplace(d, d+"-movida"))
	}
	// a raiz de qualquer unidade contém System Volume Information
	mustProtected(t, "raiz da unidade", f.prot.CheckModify(filepath.VolumeName(f.base)+`\`))
	if !exists(f.msi) || !exists(f.data) {
		t.Fatal("uma pasta de cima foi apagada")
	}
	// uma pasta vizinha, que não contém nada crítico, não é afetada
	if err := f.prot.CheckModify(filepath.Join(f.win, "Temp")); err != nil {
		t.Errorf("Windows\\Temp não é crítica nem contém pasta crítica: %v", err)
	}
}

// Cenário 14: junctions e links simbólicos que apontam para a pasta crítica.
func TestProtectJunctionsAndSymlinks(t *testing.T) {
	f := newFakeWindows(t)
	link := filepath.Join(f.base, "Trabalho", "atalho-installer")
	junction(t, link, f.installer)
	if _, ok := f.prot.Find(link); ok {
		t.Error("pelo texto do caminho a junction não parece crítica (é o caminho real que entrega)")
	}
	mustProtected(t, "a própria junction", f.prot.CheckModify(link))
	mustProtected(t, "arquivo através da junction", f.prot.CheckModify(filepath.Join(link, "1a2b3c.msi")))
	mustProtected(t, "item novo através da junction", f.prot.CheckModify(filepath.Join(link, `nova\pasta\x.msi`)))
	mustProtected(t, "shellRecycle da junction", shellRecycle(link))
	mustProtected(t, "shellRecycle através da junction", shellRecycle(filepath.Join(link, "1a2b3c.msi")))
	for _, err := range recycleBatch([]string{filepath.Join(link, "1a2b3c.msi")}) {
		mustProtected(t, "recycleBatch através da junction", err)
	}
	// junction para uma pasta de cima (o Windows de mentira inteiro)
	up := filepath.Join(f.base, "Trabalho", "atalho-windows")
	junction(t, up, f.win)
	mustProtected(t, "junction para a pasta do Windows", f.prot.CheckModify(up))
	mustProtected(t, "arquivo por duas pastas de link", f.prot.CheckModify(filepath.Join(up, `Installer\1a2b3c.msi`)))
	// link simbólico (o Windows só deixa criar com privilégio ou modo de desenvolvedor)
	sym := filepath.Join(f.base, "Trabalho", "link-simbolico")
	if err := os.Symlink(f.installer, sym); err == nil {
		mustProtected(t, "link simbólico", f.prot.CheckModify(sym))
		mustProtected(t, "arquivo pelo link simbólico", shellRecycle(filepath.Join(sym, "1a2b3c.msi")))
	} else {
		t.Logf("link simbólico não testado (o Windows não deixou criar): %v", err)
	}
	if !exists(f.msi) {
		t.Fatal("o arquivo protegido foi apagado através de um link")
	}
}

// Cenário 15: o caminho muda entre a validação e a execução da limpeza.
func TestProtectPathSwappedAfterValidation(t *testing.T) {
	f := newFakeWindows(t)
	work := filepath.Join(f.base, "Trabalho")
	cache := filepath.Join(work, "cache")
	target := filepath.Join(cache, "1a2b3c.msi")
	write(t, target, 100)

	// 1. a validação passa: é uma pasta comum
	g := NewGuard()
	if err := g.checkForbidden(target); err != nil {
		t.Fatalf("a validação inicial deveria passar: %v", err)
	}
	if err := f.prot.CheckModify(target); err != nil {
		t.Fatalf("a validação inicial deveria passar: %v", err)
	}
	// 2. outro programa troca a pasta por uma junction para a pasta crítica
	if err := os.Rename(cache, cache+"-original"); err != nil {
		t.Fatal(err)
	}
	junction(t, cache, f.installer)
	// 3. a execução confere de novo e recusa
	errs := recycleBatch([]string{target})
	mustProtected(t, "envio depois da troca", errs[0])
	mustProtected(t, "mover depois da troca", moveNoReplace(target, filepath.Join(work, "saiu.msi")))
	if !exists(f.msi) {
		t.Fatal("o arquivo da pasta crítica foi apagado depois da troca do caminho")
	}
}

// Cenário 16: Windows instalado em unidade diferente de C:.
func TestProtectWindowsOnAnotherDrive(t *testing.T) {
	p := newProtectionAt(`D:\Windows`, `D:\Windows\System32`, `D:\ProgramData`)
	p.resolve = func(s string) (string, error) { return s, nil } // sem disco: só as regras
	protected := []string{
		`D:\Windows\Installer\abc.msi`, `D:\WINDOWS\installer`, `D:\Windows\WinSxS\x\y.dll`, `D:\Windows\System32\drivers\etc\hosts`,
		`D:\Windows\System32\DriverStore\FileRepository\a.inf`, `D:\Windows\SysWOW64\a.dll`, `D:\Windows\servicing\Packages\a.mum`,
		`D:\ProgramData\Package Cache\{GUID}\setup.exe`, `D:\Recovery\WindowsRE\winre.wim`,
		`D:\System Volume Information\x`, `C:\System Volume Information\x`, `E:\System Volume Information`,
		`D:\Windows`, `D:\ProgramData`, `D:\`, `E:\`,
	}
	for _, path := range protected {
		mustProtected(t, path, p.CheckModify(path))
	}
	free := []string{
		`C:\Windows\Installer\abc.msi`, // neste computador de mentira, C: não é a unidade do Windows
		`C:\Recovery\x`, `D:\Windows\Temp\a.tmp`, `D:\ProgramData\App\log.old`, `D:\Usuarios\x\Downloads\a.zip`, `D:\Windows.old\Installer\a.msi`,
	}
	for _, path := range free {
		if err := p.CheckModify(path); err != nil {
			t.Errorf("%s não deveria ser recusado: %v", path, err)
		}
	}
	// a lista mostrada na tela traz os caminhos desta instalação
	ids := map[string]string{}
	for _, d := range p.Dirs() {
		ids[d.ID] = d.Path
	}
	want := map[string]string{"installer": `D:\Windows\Installer`, "winsxs": `D:\Windows\WinSxS`, "system32": `D:\Windows\System32`, "syswow64": `D:\Windows\SysWOW64`,
		"servicing": `D:\Windows\servicing`, "driverstore": `D:\Windows\System32\DriverStore`, "packagecache": `D:\ProgramData\Package Cache`,
		"svi": `D:\System Volume Information`, "recovery": `D:\Recovery`}
	for id, path := range want {
		if ids[id] != path {
			t.Errorf("pasta crítica %s: veio %q, quero %q", id, ids[id], path)
		}
	}
	// a proteção deste computador vem do próprio Windows
	real := NewProtection()
	win, _ := windows.GetWindowsDirectory()
	if d, ok := real.Find(filepath.Join(win, `Installer\x.msi`)); !ok || d.ID != "installer" {
		t.Errorf("a pasta Installer deste Windows (%s) deveria ser crítica", win)
	}
}

// Cenário 17: arquivos protegidos não entram no espaço recuperável nem podem
// ser selecionados, nem pela limpeza com administrador.
func TestProtectedNotRecoverable(t *testing.T) {
	f := newFakeWindows(t)
	old := time.Now().Add(-30 * 24 * time.Hour)
	crit := filepath.Join(f.data, `Package Cache\{11111111-2222-3333-4444-555555555555}\setup.dmp`)
	plain := filepath.Join(f.base, `Trabalho\App\falha.dmp`)
	write(t, crit, 5000)
	write(t, plain, 700)
	os.Chtimes(crit, old, old)
	os.Chtimes(plain, old, old)

	js := NewJunkScan(NewGuard(), []JunkRoot{{Path: f.data, Label: "ProgramData"}, {Path: filepath.Join(f.base, "Trabalho"), Label: "Teste"}})
	js.Start(context.Background())
	js.Wait()
	got := junkByName(js.Result())
	c, ok := got["setup.dmp"]
	if !ok {
		t.Fatal("o arquivo da pasta crítica deveria aparecer na lista (para conferência)")
	}
	if c.State != JunkCritical || c.Selectable {
		t.Errorf("arquivo em pasta crítica: estado=%q selecionável=%v", c.State, c.Selectable)
	}
	if p := got["falha.dmp"]; p.State != JunkOK || !p.Selectable {
		t.Errorf("o arquivo comum deveria poder ir para a Lixeira: %+v", p)
	}
	var recoverable int64
	for _, it := range js.Result().Items {
		if it.Selectable {
			recoverable += it.Size
		}
	}
	if recoverable != 700 {
		t.Errorf("espaço recuperável = %d, quero 700 (só o arquivo comum)", recoverable)
	}
	// limpeza comum: o item crítico é preservado, mesmo se a tela o mandar
	j, err := NewJournal(filepath.Join(t.TempDir(), "ops"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := js.Clean([]string{c.ID}, j)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sent) != 0 || len(res.Preserved) != 1 {
		t.Errorf("limpeza comum: %+v", res)
	}
	// limpeza com administrador: recusada antes de pedir a permissão
	if _, err := js.CleanProtected([]string{c.ID}, j, t.TempDir()); err == nil {
		t.Error("a limpeza com administrador deveria recusar o item de pasta crítica")
	}
	if reason := js.revalidateProtected(js.byID[c.ID]); reason == "" {
		t.Error("a conferência da limpeza com administrador deveria recusar a pasta crítica")
	}
	if !exists(crit) {
		t.Fatal("o arquivo da pasta crítica foi apagado")
	}
	// pastas vazias: a pasta crítica não é aceita como pasta de trabalho, e
	// uma pasta vazia dentro dela aparece como preservada
	vazia := filepath.Join(f.data, `Package Cache\vazia`)
	if err := os.MkdirAll(vazia, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := NewGuard().ValidateWorkFolder(filepath.Join(f.data, "Package Cache")); err == nil {
		t.Error("a pasta crítica não pode ser aceita como pasta de trabalho")
	}
	es, err := FindEmptyDirs(context.Background(), NewGuard(), f.data, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range es.Result().Items {
		if samePath(it.Path, vazia) && it.Selectable {
			t.Error("uma pasta vazia dentro de pasta crítica não pode ser selecionável")
		}
	}
	if res, err := es.Clean(idsOf(es.Result().Items), j); err != nil || len(res.Sent) != 0 {
		t.Errorf("nenhuma pasta vazia de pasta crítica pode ir para a Lixeira: %+v %v", res, err)
	}
	if !exists(vazia) {
		t.Fatal("a pasta vazia da pasta crítica foi apagada")
	}
}

// A mesma conferência dentro dos scripts do PowerShell (inclusive os que
// rodam com administrador).
func TestProtectPowerShellGuard(t *testing.T) {
	f := newFakeWindows(t)
	link := filepath.Join(f.base, "Trabalho", "atalho")
	junction(t, link, f.installer)
	livre := filepath.Join(f.base, "Trabalho", "livre.tmp")
	write(t, livre, 10)
	cases := []struct {
		id, path string
		want     bool
	}{
		{"dentro", f.msi, true},
		{"maiusculas", strings.ToUpper(f.msi), true},
		{"ponto", filepath.Join(f.win, "Installer.") + `\1a2b3c.msi`, true},
		{"sobe", filepath.Join(f.win, "Temp") + `\..\Installer\1a2b3c.msi`, true},
		{"pai", f.win, true},
		{"cache", filepath.Join(f.data, `Package Cache\x.exe`), true},
		{"junction", filepath.Join(link, "1a2b3c.msi"), true},
		{"svi", filepath.VolumeName(f.base) + `\System Volume Information\x`, true},
		{"raiz", filepath.VolumeName(f.base) + `\`, true},
		{"livre", livre, false},
		{"temp", filepath.Join(f.win, `Temp\a.tmp`), false},
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "saida.json")
	var b strings.Builder
	b.WriteString(psPreludeBase)
	b.WriteString(psProtectFns(f.prot))
	b.WriteString("$r = @{}\n")
	for _, c := range cases {
		b.WriteString("$r[" + psq(c.id) + "] = [bool](Test-RxProtected " + psq(c.path) + ")\n")
	}
	// Send-RxBin tem de recusar o arquivo protegido e deixá-lo no lugar
	b.WriteString("try { Send-RxBin " + psq(f.msi) + "; $r['enviou'] = $true } catch { $r['enviou'] = $false }\n")
	b.WriteString("[IO.File]::WriteAllText(" + psq(out) + ", (ConvertTo-Json $r))\n")
	script := filepath.Join(dir, "guarda.ps1")
	if err := writeScript(script, b.String()); err != nil {
		t.Fatal(err)
	}
	if err := runPowerShellFile(script, false); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("o script não gravou o resultado: %v", err)
	}
	got := map[string]bool{}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\uFEFF")), &got); err != nil {
		t.Fatalf("resultado ilegível: %v\n%s", err, raw)
	}
	for _, c := range cases {
		if got[c.id] != c.want {
			t.Errorf("Test-RxProtected(%s = %s) = %v, quero %v", c.id, c.path, got[c.id], c.want)
		}
	}
	if got["enviou"] || !exists(f.msi) {
		t.Error("Send-RxBin mandou para a Lixeira um arquivo de pasta crítica")
	}
	// todo script do Raio-X leva a conferência das pastas deste computador
	if !strings.Contains(psPrelude, "function Test-RxProtected") || !strings.Contains(strings.ToLower(psPrelude), strings.ToLower(MsiInstallerDir())) {
		t.Error("o início dos scripts deveria trazer a conferência das pastas críticas deste computador")
	}
}

func idsOf(items []EmptyDir) []string {
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	return ids
}
