package core

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestRecycleBatch(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for i := 0; i < 5; i++ {
		p := filepath.Join(dir, "lote-"+strconv.Itoa(i)+".txt")
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	sub := filepath.Join(dir, "pasta")
	if err := os.MkdirAll(filepath.Join(sub, "dentro"), 0o755); err != nil {
		t.Fatal(err)
	}
	paths = append(paths, sub, filepath.Join(dir, "nao-existe.txt"))

	errs := recycleBatch(paths)
	for i := 0; i < 6; i++ {
		if errs[i] != nil {
			t.Errorf("%s: %v", paths[i], errs[i])
		}
		if _, err := os.Lstat(paths[i]); err == nil {
			t.Errorf("%s continua no lugar", paths[i])
		}
	}
	if !errors.Is(errs[6], errVanished) {
		t.Errorf("o que não existia tem que voltar errVanished, veio %v", errs[6])
	}
}

func TestRecycleVolsCache(t *testing.T) {
	dir := t.TempDir()
	v := newRecycleVols()
	t0 := time.Now()
	for i := 0; i < 50; i++ {
		if ok, reason := v.check(filepath.Join(dir, strconv.Itoa(i)), 10); !ok {
			t.Fatal(reason)
		}
	}
	if len(v.m) != 1 {
		t.Fatalf("a unidade deveria ser conferida uma vez: %d", len(v.m))
	}
	if d := time.Since(t0); d > 2*time.Second {
		t.Errorf("50 conferências na mesma unidade levaram %v", d)
	}
	if ok, _ := v.check(`\\servidor\pasta\x`, 1); ok {
		t.Error("pasta de rede não tem Lixeira")
	}
	// reserve soma o que já foi reservado
	st := v.get(dir)
	st.binRead, st.bin = true, RecycleBinInfo{Available: true, Used: 90, Max: 100}
	if ok, _ := v.reserve(dir, 5, 1); !ok {
		t.Fatal("5 de 10 livres cabe")
	}
	if ok, _ := v.reserve(dir, 6, 1); ok {
		t.Fatal("depois de reservar 5, 6 não cabe mais")
	}
}
