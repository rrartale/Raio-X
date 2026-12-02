package core

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
)

func treeChild(t TreeNode, kind, name string) *TreeNode {
	for i := range t.Children {
		if t.Children[i].Kind == kind && (name == "" || t.Children[i].Name == name) {
			return &t.Children[i]
		}
	}
	return nil
}

// A soma dos filhos é o tamanho do pai em todos os níveis.
func treeCheckSums(t *testing.T, n TreeNode) {
	t.Helper()
	if len(n.Children) == 0 {
		return
	}
	var sum int64
	last := int64(-1)
	for _, c := range n.Children {
		sum += c.Size
		if last >= 0 && c.Size > last {
			t.Errorf("%s: filhos fora de ordem de tamanho", n.Path)
		}
		last = c.Size
		treeCheckSums(t, c)
	}
	if sum != n.Size {
		t.Errorf("%s: filhos somam %d, a pasta tem %d", n.Path, sum, n.Size)
	}
}

func TestTreemap(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "videos", "filme.mp4"), 300_000)
	write(t, filepath.Join(root, "videos", "serie", "ep1.mkv"), 200_000)
	write(t, filepath.Join(root, "docs", "a.pdf"), 20_000)
	write(t, filepath.Join(root, "docs", "sub", "b.docx"), 10_000)
	write(t, filepath.Join(root, "docs", "sub", "mais", "fundo", "c.txt"), 4_000)
	write(t, filepath.Join(root, "raiz.zip"), 50_000)
	write(t, filepath.Join(root, "migalha", "x.txt"), 10) // menor que 1/1500 do total
	outside := t.TempDir()
	write(t, filepath.Join(outside, "enorme.bin"), 900_000)
	mklinkJ(t, filepath.Join(root, "atalho"), outside)

	s := NewScan(root)
	if _, err := s.Treemap(root); err == nil {
		t.Fatal("antes de a análise terminar tem que dar erro")
	}
	s.Start(context.Background())
	s.Wait()

	tm, err := s.Treemap(root)
	if err != nil {
		t.Fatal(err)
	}
	if tm.Size != 584_010 || tm.Kind != "dir" || tm.Path != root {
		t.Fatalf("raiz inesperada: %+v", tm)
	}
	treeCheckSums(t, tm)

	v := treeChild(tm, "dir", "videos")
	if v == nil || v.Size != 500_000 || v.Files != 2 {
		t.Fatalf("videos: %+v", v)
	}
	if f := treeChild(*v, "files", ""); f == nil || f.Size != 300_000 || f.Files != 1 || f.Path != filepath.Join(root, "videos") {
		t.Fatalf("arquivos soltos de videos: %+v", f)
	}
	if f := treeChild(tm, "files", ""); f == nil || f.Size != 50_000 {
		t.Fatalf("arquivos soltos da raiz: %+v", f)
	}
	// o que é pequeno demais vira um bloco só, contando as pastas
	o := treeChild(tm, "other", "")
	if o == nil || o.Size != 10 || o.Count != 1 || o.Files != 1 {
		t.Fatalf("itens pequenos: %+v", o)
	}
	if treeChild(tm, "dir", "migalha") != nil {
		t.Error("pasta minúscula não deveria ter bloco próprio")
	}
	if treeChild(tm, "dir", "atalho") != nil {
		t.Error("a junction não entra no mapa")
	}
	// três níveis de pasta: docs > sub > mais; "fundo" já não é aberto
	d := treeChild(tm, "dir", "docs")
	if d == nil {
		t.Fatal("docs não apareceu")
	}
	sub := treeChild(*d, "dir", "sub")
	if sub == nil {
		t.Fatal("docs\\sub não apareceu")
	}
	mais := treeChild(*sub, "dir", "mais")
	if mais == nil || mais.Size != 4_000 || len(mais.Children) != 0 {
		t.Fatalf("docs\\sub\\mais deveria ser o último nível: %+v", mais)
	}

	// mapa de uma subpasta, e pasta que não existe na análise
	sm, err := s.Treemap(filepath.Join(root, "docs"))
	if err != nil || sm.Size != 34_000 {
		t.Fatalf("mapa de docs: %+v, %v", sm, err)
	}
	treeCheckSums(t, sm)
	if _, err := s.Treemap(filepath.Join(root, "nao-existe")); err == nil {
		t.Error("pasta fora da análise tem que dar erro")
	}
}

// Muitas pastas do mesmo tamanho: só as primeiras ganham bloco.
func TestTreemapCapsChildren(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < treeMaxKids+15; i++ {
		write(t, filepath.Join(root, "p"+strconv.Itoa(i), "a.bin"), 1_000)
	}
	s := NewScan(root)
	s.Start(context.Background())
	s.Wait()
	tm, err := s.Treemap(root)
	if err != nil {
		t.Fatal(err)
	}
	treeCheckSums(t, tm)
	o := treeChild(tm, "other", "")
	if o == nil || o.Count != 15 || o.Size != 15_000 {
		t.Fatalf("esperava 15 pastas agrupadas: %+v", o)
	}
	if len(tm.Children) != treeMaxKids+1 {
		t.Fatalf("esperava %d blocos, vieram %d", treeMaxKids+1, len(tm.Children))
	}
}
