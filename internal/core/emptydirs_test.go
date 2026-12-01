package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func mkdirs(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func writeFile(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindEmptyDirs(t *testing.T) {
	root := t.TempDir()
	j := func(p ...string) string { return filepath.Join(append([]string{root}, p...)...) }
	mkdirs(t,
		j("a"),                    // vazia
		j("b", "c", "d"),          // árvore vazia: vira um item só (b, com 2 dentro)
		j("e", "f"),               // e tem arquivo; f vazia
		j("proj", ".git", "refs"), // dentro do .git: nunca oferecida
		j("g", "h"),               // h tem arquivo: g e h não estão vazias
	)
	writeFile(t, j("arquivo.txt"))
	writeFile(t, j("e", "nota.txt"))
	writeFile(t, j("g", "h", "foto.jpg"))
	// Junction para uma pasta vazia: conta como conteúdo, não é seguida.
	target := t.TempDir()
	linkParent := j("comlink")
	mkdirs(t, linkParent)
	if err := os.Symlink(target, filepath.Join(linkParent, "atalho")); err != nil {
		t.Logf("sem permissão para criar link (ignorado): %v", err)
	}

	es, err := FindEmptyDirs(context.Background(), NewGuard(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := es.Result()
	got := map[string]int{}
	for _, it := range r.Items {
		got[it.Rel] = it.Nested
		if !it.Selectable {
			t.Errorf("%s deveria poder ser escolhida: %s", it.Rel, it.Reason)
		}
	}
	want := map[string]int{"a": 0, "b": 2, filepath.Join("e", "f"): 0}
	if len(got) != len(want) {
		t.Fatalf("itens = %v, quero %v", got, want)
	}
	for k, n := range want {
		if g, ok := got[k]; !ok || g != n {
			t.Errorf("%s: nested=%d (ok=%v), quero %d", k, g, ok, n)
		}
	}
	if r.Skipped == 0 {
		t.Error("o .git deveria contar como pulado")
	}
}

func TestFindEmptyDirsRootStays(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, filepath.Join(root, "x", "y"), filepath.Join(root, "z"))
	es, err := FindEmptyDirs(context.Background(), NewGuard(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := es.Result()
	if len(r.Items) != 2 {
		t.Fatalf("a pasta escolhida nunca sai; quero x e z: %+v", r.Items)
	}
	for _, it := range r.Items {
		if it.Path == root {
			t.Fatal("a própria pasta escolhida foi oferecida")
		}
	}
}

// Antes do envio cada pasta é conferida: se apareceu arquivo ou sumiu, fica.
func TestEmptyCleanRevalidates(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, filepath.Join(root, "ganhou-arquivo", "sub"), filepath.Join(root, "sumiu"))
	writeFile(t, filepath.Join(root, "fica.txt"))
	es, err := FindEmptyDirs(context.Background(), NewGuard(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range es.Result().Items {
		ids = append(ids, it.ID)
	}
	if len(ids) != 2 {
		t.Fatalf("quero 2 itens: %+v", es.Result().Items)
	}
	writeFile(t, filepath.Join(root, "ganhou-arquivo", "sub", "novo.txt"))
	if err := os.Remove(filepath.Join(root, "sumiu")); err != nil {
		t.Fatal(err)
	}
	jn, err := NewJournal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	res, err := es.Clean(ids, jn)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sent) != 0 || len(res.Preserved) != 2 {
		t.Fatalf("nada deveria ir para a Lixeira: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(root, "ganhou-arquivo", "sub", "novo.txt")); err != nil {
		t.Fatal("o arquivo novo sumiu:", err)
	}
}

func TestFindEmptyDirsCancel(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, filepath.Join(root, "a"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	es, err := FindEmptyDirs(ctx, NewGuard(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !es.Result().Cancelled {
		t.Error("deveria marcar como cancelada")
	}
}

// Depois do envio, a pasta de cima que ficou vazia entra na lista (nunca a
// pasta escolhida) e engole os itens vazios que estavam dentro dela.
func TestEmptyNowEmptyParents(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "p")
	q := filepath.Join(p, "q")
	s := filepath.Join(p, "s")
	mkdirs(t, q, s)
	writeFile(t, filepath.Join(p, "f.txt"))
	es, err := FindEmptyDirs(context.Background(), NewGuard(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(es.Result().Items); n != 2 {
		t.Fatalf("quero q e s: %+v", es.Result().Items)
	}
	// O arquivo sai e q "vai para a Lixeira" (aqui, apagada direto no teste).
	if err := os.Remove(filepath.Join(p, "f.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(q); err != nil {
		t.Fatal(err)
	}
	var qid string
	for _, it := range es.Result().Items {
		if it.Path == q {
			qid = it.ID
		}
	}
	es.mu.Lock()
	es.byID[qid].Sent = true
	es.mu.Unlock()

	added := es.addNowEmpty([]string{q}, knownFolders())
	if len(added) != 1 || added[0].Path != p || added[0].Nested != 1 || !added[0].NowEmpty || !added[0].Selectable {
		t.Fatalf("quero só p (com s dentro): %+v", added)
	}
	items := es.Result().Items
	for _, it := range items {
		if it.Path == s {
			t.Fatal("s deveria ter saído da lista: vai junto com p")
		}
		if it.Path == root {
			t.Fatal("a pasta escolhida nunca entra")
		}
	}
	if _, ok := es.byID[added[0].ID]; !ok {
		t.Fatal("a pasta nova precisa poder ser enviada pelo ID")
	}
	// Com algo dentro de novo, nada é oferecido.
	writeFile(t, filepath.Join(s, "novo.txt"))
	if got := es.nowEmptyTops([]string{filepath.Join(s, "x")}, knownFolders()); len(got) != 0 {
		t.Fatalf("nada deveria ficar vazio: %v", got)
	}
}
