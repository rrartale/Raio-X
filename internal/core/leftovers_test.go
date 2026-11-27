package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestProductKeys(t *testing.T) {
	has := func(keys []string, k string) bool {
		for _, x := range keys {
			if x == k {
				return true
			}
		}
		return false
	}
	k := productKeys("Mozilla Firefox (x64 pt-BR)", "Mozilla", "", "", "")
	if !has(k, "mozillafirefox") || !has(k, "firefox") {
		t.Errorf("Firefox: %v", k)
	}
	k = productKeys("7-Zip 24.08 (x64)", "Igor Pavlov", `C:\Program Files\7-Zip`, "", "")
	if !has(k, "7zip") || len(k) != 1 {
		t.Errorf("7-Zip: %v", k)
	}
	k = productKeys("Update", "Contoso", "", "", "")
	if len(k) != 0 {
		t.Errorf("nome genérico não deveria gerar chave: %v", k)
	}
	// "T3 Code" não pode virar "code" (a pasta de dados do VS Code)
	k = productKeys("T3 Code (Beta)", "T3 Tools", "", "", "")
	if has(k, "code") || !has(k, "t3code") {
		t.Errorf("T3 Code: %v", k)
	}
	if pk := publisherKeys("Citrix Systems, Inc."); !pk["citrix"] || !pk["citrixsystems"] {
		t.Errorf("publisherKeys = %v", pk)
	}
	if publisherKey("Zeta Corp Ltda.") != "zeta" {
		t.Errorf("publisherKey = %q", publisherKey("Zeta Corp Ltda."))
	}
}

// Simula as sobras de um programa em um perfil temporário e uma chave real em
// HKCU\Software (apagada no fim), remove e desfaz.
func TestLeftoversScanRemoveUndo(t *testing.T) {
	tmp := t.TempDir()
	prof := filepath.Join(tmp, "perfil")
	roaming := filepath.Join(prof, "AppData", "Roaming")
	desktop := filepath.Join(prof, "Desktop")
	progData := filepath.Join(tmp, "ProgramData")
	g := NewGuard()
	g.profile = prof
	old := leftoverRootsFn
	leftoverRootsFn = func() []leftoverRoot {
		return []leftoverRoot{{roaming, true, false}, {desktop, true, true}, {progData, false, false}}
	}
	defer func() { leftoverRootsFn = old }()

	prod := "ZetaApp" + newID()[:6]
	loc := filepath.Join(prof, "AppData", "Local", "Programs", prod)
	write(t, filepath.Join(loc, "zeta.exe"), 100)
	write(t, filepath.Join(roaming, prod, "config.ini"), 300)
	write(t, filepath.Join(roaming, "Zeta", prod, "cache.dat"), 200) // pasta do editor
	write(t, filepath.Join(roaming, "OutroApp", "x.ini"), 10)
	write(t, filepath.Join(roaming, "Shared", "x.ini"), 10) // de outro programa instalado
	write(t, filepath.Join(progData, prod, "licenca.dat"), 50)
	lnk := filepath.Join(desktop, prod+".lnk")
	write(t, lnk, 10)
	write(t, filepath.Join(desktop, "Outro.lnk"), 10)

	regSub := `SOFTWARE\` + prod
	k, _, err := registry.CreateKey(registry.CURRENT_USER, regSub+`\Sub`, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	_ = k.SetStringValue("Tema", "escuro")
	k.Close()
	defer deleteTestKey(regSub)

	rec := UninstallRecord{ID: "r1", AppID: "HKCU|nao-existe-" + prod, Name: prod + " 2.1 (x64)", Publisher: "Zeta Corp Ltda", Kind: "win32", Location: loc}
	others := []InstalledApp{{ID: "x", Name: "Shared", Kind: "win32", Location: filepath.Join(roaming, "Shared")}}

	// ainda instalado: tudo só informativo
	still := ScanLeftovers(context.Background(), g, rec, append(others, InstalledApp{ID: rec.AppID, Name: rec.Name, Kind: "win32"}))
	if !still.StillInstalled {
		t.Fatal("deveria detectar que o programa continua instalado")
	}
	for _, it := range still.Items {
		if it.Removable {
			t.Fatalf("com o programa instalado nada pode ser removido: %+v", it)
		}
	}

	// desinstalado há uma hora, mas as pastas mudaram agora: ficam preservadas
	recOld := rec
	recOld.At = time.Now().Add(-time.Hour).UnixMilli()
	for _, it := range ScanLeftovers(context.Background(), g, recOld, others).Items {
		if it.Kind != "regkey" && it.Removable {
			t.Errorf("pasta alterada depois da desinstalação não deveria ser removível: %s", it.Path)
		}
	}

	s := ScanLeftovers(context.Background(), g, rec, others)
	by := map[string]Leftover{}
	for _, it := range s.Items {
		rel := it.Path
		if r, err := filepath.Rel(tmp, it.Path); err == nil && !strings.HasPrefix(r, "..") {
			rel = filepath.ToSlash(r)
		}
		by[rel] = it
		t.Logf("%-7s %-5s removível=%-5v %s — %s %s", it.Kind, it.Confidence, it.Removable, rel, it.Reason, it.Note)
	}
	want := map[string]bool{
		"perfil/AppData/Local/Programs/" + prod: true,
		"perfil/AppData/Roaming/" + prod:        true,
		"perfil/AppData/Roaming/Zeta/" + prod:   true,
		"ProgramData/" + prod:                   false,
		"perfil/Desktop/" + prod + ".lnk":       true,
		`HKCU\` + regSub:                        true,
	}
	for p, rem := range want {
		it, ok := by[p]
		if !ok {
			t.Errorf("sobra não encontrada: %s", p)
			continue
		}
		if it.Removable != rem {
			t.Errorf("%s: removível=%v, esperado %v (%s)", p, it.Removable, rem, it.Note)
		}
	}
	for _, p := range []string{"perfil/AppData/Roaming/OutroApp", "perfil/AppData/Roaming/Shared", "perfil/Desktop/Outro.lnk"} {
		if _, ok := by[p]; ok {
			t.Errorf("não deveria ser sobra: %s", p)
		}
	}

	// a pasta do editor muda depois da busca: deve ser preservada
	time.Sleep(20 * time.Millisecond)
	write(t, filepath.Join(roaming, "Zeta", prod, "novo.dat"), 10)

	j, err := NewJournal(filepath.Join(tmp, "ops"))
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{by["perfil/AppData/Roaming/"+prod].ID, by["perfil/AppData/Roaming/Zeta/"+prod].ID, by[`HKCU\`+regSub].ID, by["ProgramData/"+prod].ID}
	res, err := s.Remove(ids, others, j, filepath.Join(tmp, "registro"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Removed) != 2 || len(res.Preserved) != 2 {
		t.Fatalf("removidos=%+v preservados=%+v", res.Removed, res.Preserved)
	}
	if _, err := os.Stat(filepath.Join(roaming, prod)); !os.IsNotExist(err) {
		t.Error("a pasta deveria ter ido para a Lixeira")
	}
	if _, err := os.Stat(filepath.Join(roaming, "Zeta", prod)); err != nil {
		t.Error("a pasta alterada deveria ter sido preservada")
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, regSub, registry.READ); err == nil {
		k.Close()
		t.Fatal("a chave deveria ter sido apagada")
	}

	// o histórico mostra a chave e o desfazer a reimporta
	var sum *OpSummary
	for _, o := range j.List() {
		if o.ID == res.OpID {
			o := o
			sum = &o
		}
	}
	if sum == nil || len(sum.RegKeys) != 1 || len(sum.Trashed) != 1 || sum.RegPending != 1 {
		t.Fatalf("histórico: %+v", sum)
	}
	u, err := j.Undo(res.OpID, g)
	if err != nil || u.Restored != 1 {
		t.Fatalf("desfazer: %+v %v", u, err)
	}
	k2, err := registry.OpenKey(registry.CURRENT_USER, regSub+`\Sub`, registry.READ)
	if err != nil {
		t.Fatal("a chave não voltou com o desfazer")
	}
	v, _, _ := k2.GetStringValue("Tema")
	k2.Close()
	if v != "escuro" {
		t.Errorf("valor restaurado = %q", v)
	}
	// desfazer de novo não reimporta duas vezes
	if u2, _ := j.Undo(res.OpID, g); u2.Restored != 0 {
		t.Errorf("segundo desfazer: %+v", u2)
	}
}

func deleteTestKey(sub string) {
	if !strings.HasPrefix(sub, `SOFTWARE\ZetaApp`) {
		return
	}
	_, _ = runReg("delete", `HKCU\`+sub, "/f")
}

func TestUninstallLog(t *testing.T) {
	l := NewUninstallLog(filepath.Join(t.TempDir(), "d.json"))
	a := InstalledApp{ID: "HKCU|x", Name: "X", Kind: "win32", uninstDir: `C:\X`}
	r1, err := l.Add(a)
	if err != nil {
		t.Fatal(err)
	}
	r2, _ := l.Add(a) // a mesma desinstalação substitui a anterior
	if got := l.List(); len(got) != 1 || got[0].ID != r2.ID || got[0].UninstDir != `C:\X` {
		t.Fatalf("lista: %+v", got)
	}
	if _, ok := l.Get(r1.ID); ok {
		t.Error("registro antigo deveria ter sido substituído")
	}
	_ = l.Remove(r2.ID)
	if len(l.List()) != 0 {
		t.Error("remoção falhou")
	}
}

func TestManualRecord(t *testing.T) {
	g := NewGuard()
	installed := []InstalledApp{{ID: "x|1", Name: "Editor Zeta Pro", Kind: "win32", Location: filepath.Join(os.TempDir(), "ZetaPro")}}
	r, err := g.ManualRecord("  Programa Raio Teste  ", "", installed)
	if err != nil || r.Kind != "manual" || r.Name != "Programa Raio Teste" || !strings.HasPrefix(r.AppID, "manual|") {
		t.Fatalf("busca por nome: %+v %v", r, err)
	}
	dir := filepath.Join(t.TempDir(), "AppRaioTeste")
	if r, err := g.ManualRecord("", dir, installed); err != nil || r.Name != "AppRaioTeste" || r.Location == "" {
		t.Fatalf("busca por pasta: %+v %v", r, err)
	}
	for _, c := range []struct{ name, folder string }{
		{"", ""},
		{"abc", ""},             // curto demais
		{"Editor Zeta Pro", ""}, // ainda instalado
		{"", os.Getenv("WINDIR")},
		{"", os.Getenv("APPDATA")},
		{"", os.Getenv("USERPROFILE")},
		{"", `C:\`},
	} {
		if _, err := g.ManualRecord(c.name, c.folder, installed); err == nil {
			t.Errorf("%q / %q deveria ser recusado", c.name, c.folder)
		}
	}
}

func TestUninstallGoneKeepsRecord(t *testing.T) {
	if _, _, err := UninstallApp(`HKCU|RaioX-Nao-Existe-` + newID()); !errors.Is(err, ErrNotRegistered) {
		t.Fatalf("esperado ErrNotRegistered, veio %v", err)
	}
	l := NewUninstallLog(filepath.Join(t.TempDir(), "d.json"))
	first, _ := l.Add(InstalledApp{ID: "HKCU|x", Name: "X"})
	before := l.List()
	if _, err := l.Add(InstalledApp{ID: "HKCU|x", Name: "X"}); err != nil {
		t.Fatal(err)
	}
	_ = l.Reset(before)
	if r, ok := l.ByApp("HKCU|x"); !ok || r.ID != first.ID {
		t.Fatalf("o registro anterior deveria voltar: %+v", r)
	}
}
