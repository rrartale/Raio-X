package core

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// scanCacheTree monta uma árvore pequena, com pastas vazias, nomes com acento
// e arquivos de tamanhos conhecidos, e devolve a análise completa dela.
func scanCacheTree(t *testing.T) *Scan {
	t.Helper()
	root := t.TempDir()
	files := map[string]int{
		`solto.txt`:                      10,
		`Vídeos\férias.mp4`:              5000,
		`Vídeos\2024\natal.mkv`:          7000,
		`Projetos\app\src\main.go`:       300,
		`Projetos\app\node_modules\a.js`: 40,
		`Projetos\app\node_modules\b.js`: 60,
		`Documentos\relatório final.pdf`: 900,
	}
	for rel, size := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, bytes.Repeat([]byte{'x'}, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, `Vazia\dentro`), 0o755); err != nil {
		t.Fatal(err)
	}
	s := NewScan(root)
	s.Start(context.Background())
	s.Wait()
	return s
}

// sameScan confere que duas análises respondem igual a tudo o que a tela pede.
func sameScan(t *testing.T, a, b *Scan) {
	t.Helper()
	sa, sb := a.Summary(), b.Summary()
	sa.ScanID, sb.ScanID = "", ""
	if !reflect.DeepEqual(sa, sb) {
		t.Fatalf("resumo diferente:\n%+v\n%+v", sa, sb)
	}
	if fa, fb := a.TopFiles(""), b.TopFiles(""); !reflect.DeepEqual(fa, fb) {
		t.Fatalf("maiores arquivos diferentes:\n%+v\n%+v", fa, fb)
	}
	var walk func(path string)
	walk = func(path string) {
		la, ea := a.Level(path)
		lb, eb := b.Level(path)
		if ea != nil || eb != nil {
			t.Fatalf("Level(%s): %v / %v", path, ea, eb)
		}
		if !reflect.DeepEqual(la, lb) {
			t.Fatalf("pasta %s diferente:\n%+v\n%+v", path, la, lb)
		}
		ta, _ := a.Treemap(path)
		tb, _ := b.Treemap(path)
		if !reflect.DeepEqual(ta, tb) {
			t.Fatalf("mapa de %s diferente", path)
		}
		if fa, fb := a.TopFiles(path), b.TopFiles(path); !reflect.DeepEqual(fa, fb) {
			t.Fatalf("maiores arquivos de %s diferentes", path)
		}
		for _, c := range la.Children {
			walk(c.Path)
		}
	}
	walk(a.Root)
}

func TestScanCacheRoundTrip(t *testing.T) {
	s := scanCacheTree(t)
	if sum := s.Summary(); sum.Files != 7 || sum.Bytes != 13310 || sum.Dirs != 10 {
		t.Fatalf("análise de partida inesperada: %+v", sum)
	}
	dir := filepath.Join(t.TempDir(), "analises")
	if err := s.SaveLast(dir); err != nil {
		t.Fatal(err)
	}
	got, err := LoadLastScan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Done() || got.Progress().Running {
		t.Fatal("a análise lida deveria estar pronta")
	}
	if got.ID == s.ID || got.ID == "" {
		t.Fatalf("a análise lida precisa de identificação própria: %q", got.ID)
	}
	sameScan(t, s, got)

	// gravar a análise lida dá o mesmo resultado (nada se perde na ida e volta)
	dir2 := filepath.Join(t.TempDir(), "analises")
	if err := got.SaveLast(dir2); err != nil {
		t.Fatal(err)
	}
	again, err := LoadLastScan(dir2)
	if err != nil {
		t.Fatal(err)
	}
	sameScan(t, s, again)
}

func TestScanCacheReplacesPrevious(t *testing.T) {
	dir := t.TempDir()
	first := scanCacheTree(t)
	if err := first.SaveLast(dir); err != nil {
		t.Fatal(err)
	}
	second := scanCacheTree(t)
	if err := second.SaveLast(dir); err != nil {
		t.Fatal(err)
	}
	got, err := LoadLastScan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !samePath(got.Root, second.Root) {
		t.Fatalf("ficou a análise antiga: %s", got.Root)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != scanFileName {
		t.Fatalf("deveria sobrar só o arquivo da análise: %v", entries)
	}
}

func TestScanCacheSkipsCancelled(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := NewScan(root)
	s.Start(ctx)
	s.Wait()
	if !s.Summary().Cancelled {
		t.Fatal("a análise deveria estar marcada como interrompida")
	}
	dir := t.TempDir()
	if err := s.SaveLast(dir); err == nil {
		t.Fatal("análise interrompida não pode ser guardada")
	}
	if _, err := os.Stat(LastScanFile(dir)); !os.IsNotExist(err) {
		t.Fatalf("não deveria existir arquivo: %v", err)
	}
	// e uma análise ainda não terminada também não
	if err := NewScan(root).SaveLast(dir); err == nil {
		t.Fatal("análise não terminada não pode ser guardada")
	}
}

func TestScanCacheRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadLastScan(dir); err == nil {
		t.Fatal("sem arquivo deveria dar erro")
	}
	s := scanCacheTree(t)
	if err := s.SaveLast(dir); err != nil {
		t.Fatal(err)
	}
	good, err := os.ReadFile(LastScanFile(dir))
	if err != nil {
		t.Fatal(err)
	}
	load := func(data []byte) error {
		_, err := readScan(bytes.NewReader(data))
		return err
	}
	if err := load(good); err != nil {
		t.Fatalf("o arquivo bom deveria abrir: %v", err)
	}
	// descompactado, para estragar por dentro
	zr, err := gzip.NewReader(bytes.NewReader(good[len(scanFileMagic):]))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	pack := func(body []byte) []byte {
		var b bytes.Buffer
		b.WriteString(scanFileMagic)
		zw := gzip.NewWriter(&b)
		zw.Write(body)
		zw.Close()
		return b.Bytes()
	}
	if err := load(pack(plain)); err != nil {
		t.Fatalf("recompactado igual deveria abrir: %v", err)
	}

	bad := map[string][]byte{
		"vazio":            {},
		"lixo":             []byte("isto não é uma análise"),
		"só o começo":      good[:len(scanFileMagic)],
		"outra marca":      append([]byte("RXSCAN9\n"), good[len(scanFileMagic):]...),
		"sobra no fim":     pack(append(append([]byte(nil), plain...), 0)),
		"outra versão":     pack(bytes.Replace(plain, []byte(`"version":1`), []byte(`"version":2`), 1)),
		"total adulterado": pack(bytes.Replace(plain, []byte(`"bytes":13310`), []byte(`"bytes":13311`), 1)),
		"pastas a menos":   pack(bytes.Replace(plain, []byte(`"nodes":10`), []byte(`"nodes":9`), 1)),
		"pastas a mais":    pack(bytes.Replace(plain, []byte(`"nodes":10`), []byte(`"nodes":11`), 1)),
	}
	// cortado em qualquer ponto: erro, nunca pânico nem resultado pela metade
	for _, cut := range []int{1, len(plain) / 4, len(plain) / 2, len(plain) - 20, len(plain) - 1} {
		bad["cortado"+string(rune('a'+len(bad)))] = pack(plain[:cut])
	}
	for _, cut := range []int{len(good) / 3, len(good) - 5} {
		bad["gzip cortado"+string(rune('a'+len(bad)))] = good[:cut]
	}
	for name, data := range bad {
		if err := load(data); err == nil {
			t.Errorf("%s: deveria ser recusado", name)
		}
	}

	// nome de pasta trocado por outro do mesmo tamanho: a árvore muda, mas os
	// totais batem; continua abrindo (é só um nome) e sem pânico
	if err := load(pack(bytes.Replace(plain, []byte("Vazia"), []byte("Cheia"), 1))); err != nil {
		t.Errorf("troca de nome não deveria impedir a leitura: %v", err)
	}
}
