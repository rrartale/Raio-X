package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestJunkKind(t *testing.T) {
	cases := map[string]string{
		"LOG.old":                   JunkLevelDB,
		"log.OLD":                   JunkLevelDB,
		"updater.log.old":           JunkOldLog,
		"updater_history.jsonl.old": JunkOldLog,
		"scvpn.LOG.old":             JunkOldLog,
		"dummy_1284097878.tmp":      JunkTemp,
		"4fa107b1.dmp":              JunkDump,
		"LOG":                       "",
		"settings.old":              "",
		"arquivo.txt":               "",
		"tmp":                       "",
		"backup.old.zip":            "",
	}
	for name, want := range cases {
		if got := junkKind(name); got != want {
			t.Errorf("junkKind(%q) = %q, quero %q", name, got, want)
		}
	}
}

func TestJunkProgram(t *testing.T) {
	root := `C:\Users\x\AppData\Local`
	cases := map[string]string{
		root + `\Google\Chrome\User Data\Default\Local Storage\leveldb\LOG.old`:                `Google\Chrome`,
		root + `\Packages\5319275A.WhatsAppDesktop_cv1g1gvanyjgm\LocalCache\EBWebView\LOG.old`: "WhatsAppDesktop",
		root + `\Packages\MSTeams_8wekyb3d8bbwe\LocalCache\LOG.old`:                            "MSTeams",
		root + `\Temp\cv_debug.log.old`:                                                        "Pasta Temp",
		root + `\FortiClient\LOG.old`:                                                          "FortiClient",
		root + `\solto.dmp`:                                                                    "Local",
	}
	for p, want := range cases {
		if got := junkProgram(root, p); got != want {
			t.Errorf("junkProgram(%q) = %q, quero %q", p, got, want)
		}
	}
}

// junkFixture cria uma pasta com lixo conhecido e arquivos que não podem entrar.
func junkFixture(t *testing.T) (root string, old time.Time) {
	t.Helper()
	root = t.TempDir()
	old = time.Now().Add(-30 * 24 * time.Hour)
	write(t, filepath.Join(root, `App\Perfil\leveldb\LOG.old`), 300)
	write(t, filepath.Join(root, `App\Perfil\leveldb\LOG`), 300) // atual: fica
	write(t, filepath.Join(root, `Google\Updater\updater.log.old`), 2000)
	write(t, filepath.Join(root, `Outro\velho.tmp`), 50)
	write(t, filepath.Join(root, `Outro\novo.tmp`), 50) // recente: fica
	write(t, filepath.Join(root, `CrashDumps\app.dmp`), 4000)
	write(t, filepath.Join(root, `Outro\notas.txt`), 10)
	os.Chtimes(filepath.Join(root, `Outro\velho.tmp`), old, old)
	return root, old
}

func runJunk(t *testing.T, root string) *JunkScan {
	t.Helper()
	js := NewJunkScan(NewGuard(), []JunkRoot{{Path: root, Label: "Teste"}})
	js.Start(context.Background())
	js.Wait()
	return js
}

func junkByName(r JunkResult) map[string]JunkItem {
	m := map[string]JunkItem{}
	for _, it := range r.Items {
		m[filepath.Base(it.Path)] = it
	}
	return m
}

func TestJunkScanFinds(t *testing.T) {
	root, _ := junkFixture(t)
	r := runJunk(t, root).Result()
	got := junkByName(r)
	for _, name := range []string{"LOG.old", "updater.log.old", "velho.tmp", "app.dmp"} {
		it, ok := got[name]
		if !ok {
			t.Errorf("%s não foi encontrado", name)
			continue
		}
		if !it.Selectable || it.State != JunkOK {
			t.Errorf("%s deveria poder ir para a Lixeira: %+v", name, it)
		}
	}
	for _, name := range []string{"LOG", "novo.tmp", "notas.txt"} {
		if _, ok := got[name]; ok {
			t.Errorf("%s não deveria ser listado", name)
		}
	}
	if len(r.Items) != 4 {
		t.Errorf("itens = %d, quero 4", len(r.Items))
	}
	if got["LOG.old"].Program != `App\Perfil` || got["LOG.old"].Where != "Teste" {
		t.Errorf("programa/lugar errados: %+v", got["LOG.old"])
	}
	if r.Items[0].Size < r.Items[len(r.Items)-1].Size {
		t.Error("os itens deveriam vir do maior para o menor")
	}
}

func TestJunkScanInUse(t *testing.T) {
	root, _ := junkFixture(t)
	p := filepath.Join(root, `CrashDumps\app.dmp`)
	u, _ := windows.UTF16PtrFromString(p)
	h, err := windows.CreateFile(u, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	it := junkByName(runJunk(t, root).Result())["app.dmp"]
	windows.CloseHandle(h)
	if it.State != JunkInUse || it.Selectable {
		t.Errorf("arquivo aberto deveria ficar como em uso: %+v", it)
	}
}

func TestJunkScanSkipsLinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	write(t, filepath.Join(outside, "LOG.old"), 10)
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("sem permissão para criar link simbólico:", err)
	}
	if n := len(runJunk(t, root).Result().Items); n != 0 {
		t.Errorf("a busca seguiu um link: %d itens", n)
	}
}

func TestJunkRevalidate(t *testing.T) {
	root, _ := junkFixture(t)
	js := runJunk(t, root)
	var it *JunkItem
	for _, x := range js.items {
		if filepath.Base(x.Path) == "updater.log.old" {
			it = x
		}
	}
	if it == nil {
		t.Fatal("updater.log.old não encontrado")
	}
	if reason := js.revalidate(it); reason != "" {
		t.Fatalf("não deveria mudar: %s", reason)
	}
	os.WriteFile(it.Path, []byte("novo conteúdo"), 0o644)
	if reason := js.revalidate(it); reason == "" {
		t.Error("o arquivo mudou e deveria ser preservado")
	}
	os.Remove(it.Path)
	if reason := js.revalidate(it); reason == "" {
		t.Error("o arquivo sumiu e deveria ser preservado")
	}
}

func TestJunkClean(t *testing.T) {
	root, _ := junkFixture(t)
	js := runJunk(t, root)
	got := junkByName(js.Result())
	j, err := NewJournal(filepath.Join(t.TempDir(), "ops"))
	if err != nil {
		t.Fatal(err)
	}
	// O .tmp muda depois da busca: tem que ser preservado.
	tmp := got["velho.tmp"].Path
	os.WriteFile(tmp, []byte("voltou a ser usado"), 0o644)
	out, err := js.Clean([]string{got["LOG.old"].ID, got["app.dmp"].ID, got["velho.tmp"].ID}, j)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Sent) != 2 || len(out.Preserved) != 1 {
		t.Fatalf("enviados=%d preservados=%d: %+v", len(out.Sent), len(out.Preserved), out)
	}
	if exists(got["LOG.old"].Path) || exists(got["app.dmp"].Path) {
		t.Error("os arquivos enviados continuam no lugar")
	}
	if !exists(tmp) || !exists(got["updater.log.old"].Path) {
		t.Error("arquivo preservado ou não escolhido sumiu")
	}
	if ops := j.List(); len(ops) != 1 || len(ops[0].Trashed) != 2 {
		t.Errorf("histórico errado: %+v", ops)
	}
	after := junkByName(js.Result())
	if !after["LOG.old"].Sent || after["LOG.old"].Selectable {
		t.Error("o item enviado deveria ficar marcado")
	}
}

func TestJunkProtectedRoot(t *testing.T) {
	g := NewGuard()
	pf, _ := windows.KnownFolderPath(windows.FOLDERID_ProgramFilesX86, 0)
	pd, _ := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if !g.inProtectedRoot(filepath.Join(pf, `Google\GoogleUpdater\updater.log.old`)) || !g.inProtectedRoot(filepath.Join(pd, `Kaspersky Lab\dummy_1.tmp`)) {
		t.Error("Arquivos de Programas e ProgramData deveriam contar como protegidos")
	}
	if g.inProtectedRoot(pf) {
		t.Error("a própria raiz não pode ser alvo")
	}
	if g.inProtectedRoot(filepath.Join(g.windowsDir, `Temp\x.tmp`)) || g.inProtectedRoot(t.TempDir()) {
		t.Error("a pasta do Windows e o perfil não são alvos da limpeza protegida")
	}
}

func TestJunkProtectedScript(t *testing.T) {
	root, _ := junkFixture(t)
	js := runJunk(t, root)
	got := junkByName(js.Result())
	// fora de Arquivos de Programas/ProgramData: recusado antes de pedir administrador
	if reason := js.revalidateProtected(js.byID[got["LOG.old"].ID]); reason == "" {
		t.Fatal("um arquivo do perfil não pode passar pela limpeza protegida")
	}
	// o script em si (sem administrador, em pasta temporária)
	ready := []*JunkItem{js.byID[got["LOG.old"].ID], js.byID[got["app.dmp"].ID], js.byID[got["updater.log.old"].ID]}
	os.WriteFile(got["updater.log.old"].Path, []byte("mudou"), 0o644)
	j, err := NewJournal(filepath.Join(t.TempDir(), "ops"))
	if err != nil {
		t.Fatal(err)
	}
	var res JunkCleanResult
	if err := js.cleanByScript(&res, ready, j, t.TempDir(), false); err != nil {
		t.Fatal(err)
	}
	if len(res.Sent) != 2 || len(res.Preserved) != 1 {
		t.Fatalf("enviados=%d preservados=%d: %+v", len(res.Sent), len(res.Preserved), res)
	}
	if exists(got["LOG.old"].Path) || exists(got["app.dmp"].Path) || !exists(got["updater.log.old"].Path) {
		t.Error("o script não respeitou a conferência de tamanho e data")
	}
	if ops := j.List(); len(ops) != 1 || len(ops[0].Trashed) != 2 {
		t.Errorf("histórico errado: %+v", ops)
	}
}
