package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writeBytes grava um arquivo com conteúdo derivado de seed (mesmo seed =
// mesmo conteúdo) e, se mid >= 0, muda um byte no meio.
func writeBytes(t *testing.T, path string, size int, seed byte, mid int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(i%251) ^ seed
	}
	if mid >= 0 {
		b[mid] ^= 0xFF
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func dupByPath(r DupScanResult) map[string]DupFile {
	m := map[string]DupFile{}
	for _, g := range r.Groups {
		for _, f := range g.Files {
			m[f.Path] = f
		}
	}
	return m
}

func TestFindDuplicates(t *testing.T) {
	root := t.TempDir()
	big := 300 << 10
	a := filepath.Join(root, "foto.jpg")
	writeBytes(t, a, big, 1, -1)
	writeBytes(t, filepath.Join(root, "foto (1).jpg"), big, 1, -1)
	writeBytes(t, filepath.Join(root, "sub", "foto - Cópia.jpg"), big, 1, -1)
	// mesmo tamanho, mesmo começo e fim, mas diferente no meio: não é cópia
	writeBytes(t, filepath.Join(root, "x1.bin"), big, 7, -1)
	writeBytes(t, filepath.Join(root, "x2.bin"), big, 7, big/2)
	// pequenos iguais (abaixo do dupEdge: comparados direto pelo conteúdo)
	writeBytes(t, filepath.Join(root, "n1.txt"), 2000, 3, -1)
	writeBytes(t, filepath.Join(root, "n2.txt"), 2000, 3, -1)
	// abaixo do tamanho mínimo: ignorados
	writeBytes(t, filepath.Join(root, "t1.txt"), 10, 4, -1)
	writeBytes(t, filepath.Join(root, "t2.txt"), 10, 4, -1)
	// dentro de node_modules e .git: não entram
	writeBytes(t, filepath.Join(root, "node_modules", "foto.jpg"), big, 1, -1)
	writeBytes(t, filepath.Join(root, ".git", "foto.jpg"), big, 1, -1)
	// hard link: o mesmo arquivo com outro nome não é cópia
	if err := os.Link(a, filepath.Join(root, "link-da-foto.jpg")); err != nil {
		t.Fatal(err)
	}
	// DLL repetida: aparece, mas protegida
	writeBytes(t, filepath.Join(root, "p1", "lib.dll"), 5000, 9, -1)
	writeBytes(t, filepath.Join(root, "p2", "lib.dll"), 5000, 9, -1)

	ds, err := FindDuplicates(context.Background(), NewGuard(), root, 1000, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := ds.Result()
	if len(r.Groups) != 3 {
		for _, g := range r.Groups {
			t.Logf("grupo %d bytes: %d arquivos", g.Size, len(g.Files))
		}
		t.Fatalf("quero 3 grupos (fotos, n*.txt, lib.dll), veio %d", len(r.Groups))
	}
	if g := r.Groups[0]; g.Size != int64(big) || len(g.Files) != 3 {
		t.Fatalf("o maior grupo deveria vir primeiro, com 3 fotos: %+v", g)
	}
	if r.HardLinks != 1 {
		t.Errorf("HardLinks = %d, quero 1", r.HardLinks)
	}
	if r.Skipped < 2 {
		t.Errorf("Skipped = %d, quero node_modules e .git", r.Skipped)
	}
	m := dupByPath(r)
	keep := m[a]
	if !keep.Keep && !m[filepath.Join(root, "link-da-foto.jpg")].Keep {
		t.Errorf("deveria ficar o arquivo sem nome de cópia: %+v", r.Groups[0].Files)
	}
	if m[filepath.Join(root, "p1", "lib.dll")].Selectable {
		t.Error("DLL deveria vir protegida")
	}
	if _, ok := m[filepath.Join(root, "x1.bin")]; ok {
		t.Error("x1/x2 têm conteúdo diferente e não podem ser repetidos")
	}
}

func TestDuplicatesClean(t *testing.T) {
	root := t.TempDir()
	j, err := NewJournal(filepath.Join(t.TempDir(), "ops"))
	if err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(root, "doc.pdf")
	b := filepath.Join(root, "doc (1).pdf")
	c := filepath.Join(root, "velho", "doc.pdf")
	for _, p := range []string{a, b, c} {
		writeBytes(t, p, 4000, 5, -1)
	}
	ds, err := FindDuplicates(context.Background(), NewGuard(), root, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := dupByPath(ds.Result())
	if len(m) != 3 {
		t.Fatalf("quero 3 arquivos: %+v", m)
	}
	// c muda depois da busca: tem que ficar
	time.Sleep(20 * time.Millisecond)
	writeBytes(t, c, 4000, 6, -1)

	// Pedir as três: a marcada para ficar não pode ir se não sobrar outra.
	res, err := ds.Clean(context.Background(), []string{m[a].ID, m[b].ID, m[c].ID}, j)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sent) != 0 || len(res.Preserved) != 3 {
		t.Fatalf("sem cópia que fique, nada pode ir: %+v", res)
	}

	// Agora só a cópia (1): a fica, c mudou mas não foi pedida.
	res, err = ds.Clean(context.Background(), []string{m[b].ID}, j)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sent) != 1 || res.Sent[0].Path != b || res.Freed != 4000 {
		t.Fatalf("quero só %s enviado: %+v", b, res)
	}
	if _, err := os.Stat(b); !os.IsNotExist(err) {
		t.Fatal("a cópia deveria ter ido para a Lixeira")
	}
	if _, err := os.Stat(a); err != nil {
		t.Fatal("o original tem que continuar")
	}
	after := dupByPath(ds.Result())
	if !after[b].Sent || after[a].Sent {
		t.Fatalf("estado errado depois do envio: %+v", after)
	}

	// c mudou de conteúdo: pedido sozinho, fica.
	res, err = ds.Clean(context.Background(), []string{m[c].ID}, j)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sent) != 0 || len(res.Preserved) != 1 {
		t.Fatalf("arquivo alterado tem que ficar: %+v", res)
	}
	if ops := j.List(); len(ops) == 0 {
		t.Fatal("o envio deveria estar no Histórico")
	}
}

func TestPickKeep(t *testing.T) {
	fs := []DupFile{
		{Path: `C:\a\foto (1).jpg`, Mod: 100, Selectable: true},
		{Path: `C:\a\b\c\foto.jpg`, Mod: 200, Selectable: true},
		{Path: `C:\a\foto.jpg`, Mod: 200, Selectable: true},
	}
	pickKeep(fs)
	if !fs[2].Keep || fs[0].Keep || fs[1].Keep {
		t.Fatalf("quero o nome sem cópia e caminho mais curto: %+v", fs)
	}
	fs[0].Selectable = false
	pickKeep(fs)
	if !fs[0].Keep {
		t.Fatalf("um protegido sempre fica: %+v", fs)
	}
}
