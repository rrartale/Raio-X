package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiffSnapshots(t *testing.T) {
	const MB = 1 << 20
	prev := sizeSnapshot{Root: `D:\`, At: 1, Bytes: 1000 * MB, Dirs: map[string]int64{
		`Jogos`:       500 * MB,
		`Jogos\Steam`: 480 * MB,
		`Fotos`:       300 * MB,
		`Velha`:       120 * MB,
		`A\B\C`:       10 * MB,
		`A\B\C\Fundo`: 200 * MB, // nível fundo: só compara se estiver nas duas
		`Projetos`:    80 * MB,
	}}
	cur := sizeSnapshot{Root: `D:\`, At: 2, Bytes: 1500 * MB, Dirs: map[string]int64{
		`jogos`:          1500 * MB,
		`jogos\Steam`:    1450 * MB, // explica quase todo o crescimento de Jogos
		`Fotos`:          150 * MB,
		`Nova`:           90 * MB,
		`A\B\C`:          10 * MB,
		`Projetos`:       100 * MB, // +20 MB: abaixo do mínimo
		`X\Y\Z\Profunda`: 900 * MB, // não estava antes: ignorada
	}}
	g := diffSnapshots(prev, cur)
	if len(g.Grew) != 2 || g.Grew[0].Rel != `jogos\Steam` || g.Grew[0].Delta != 970*MB || g.Grew[1].Rel != "Nova" || !g.Grew[1].New {
		t.Fatalf("cresceu: %+v", g.Grew)
	}
	if len(g.Shrank) != 2 || g.Shrank[0].Rel != "Fotos" || g.Shrank[1].Rel != "Velha" || !g.Shrank[1].Gone {
		t.Fatalf("diminuiu: %+v", g.Shrank)
	}
}

func TestCompareWithPrevious(t *testing.T) {
	root := t.TempDir()
	store := t.TempDir()
	sub := filepath.Join(root, "Cresce")
	_ = os.MkdirAll(sub, 0o755)
	write := func(name string, size int64) {
		f, err := os.Create(filepath.Join(sub, name))
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Truncate(size)
		f.Close()
	}
	write("a.bin", 2<<20)
	scan := func() *Scan {
		s := NewScan(root)
		s.Start(context.Background())
		s.Wait()
		return s
	}
	first := scan()
	if g := first.CompareWithPrevious(store); g != nil {
		t.Fatal("a primeira análise não tem com o que comparar")
	}
	// A comparação só vale contra uma análise mais antiga, e a data é guardada
	// em milissegundos: numa pasta tão pequena as duas análises cabem no mesmo
	// milissegundo. Espera o relógio andar antes da segunda.
	for time.Now().UnixMilli() <= first.finished.UnixMilli() {
		time.Sleep(time.Millisecond)
	}
	write("b.bin", 60<<20)
	g := scan().CompareWithPrevious(store)
	if g == nil || len(g.Grew) != 1 || g.Grew[0].Rel != "Cresce" || g.Grew[0].Delta != 60<<20 {
		t.Fatalf("%+v", g)
	}
}
