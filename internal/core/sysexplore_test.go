package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExploreSysCategory(t *testing.T) {
	base := t.TempDir()
	env := sysEnv{
		windir: filepath.Join(base, "Windows"),
		temp:   filepath.Join(base, "Temp"),
		local:  filepath.Join(base, "Local"),
	}
	old := time.Now().AddDate(0, 0, -30)
	age := func(p string) {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}

	// Arquivos temporários: duas pastas, uma delas (Windows\Temp) inexistente.
	write(t, filepath.Join(env.temp, "grande", "a.bin"), 500)
	write(t, filepath.Join(env.temp, "grande", "b.bin"), 300)
	age(filepath.Join(env.temp, "grande", "b.bin"))
	write(t, filepath.Join(env.temp, "solto.tmp"), 100)
	age(filepath.Join(env.temp, "solto.tmp"))

	x, err := exploreSysCategory(context.Background(), env, "temp")
	if err != nil {
		t.Fatal(err)
	}
	if !x.OlderOnly || x.Size != 900 || x.Old != 400 || x.Files != 3 {
		t.Fatalf("temp: olderOnly=%v size=%d old=%d files=%d", x.OlderOnly, x.Size, x.Old, x.Files)
	}
	if len(x.Entries) != 2 || x.Entries[0].Name != "grande" || !x.Entries[0].IsDir || x.Entries[0].Size != 800 || x.Entries[0].Old != 300 || x.Entries[0].Files != 2 {
		t.Fatalf("temp: itens = %+v", x.Entries)
	}
	if x.Entries[1].Name != "solto.tmp" || x.Entries[1].Old != 100 || x.Entries[1].Root != env.temp {
		t.Fatalf("temp: arquivo solto = %+v", x.Entries[1])
	}
	if len(x.Roots) != 2 || x.Roots[0].Size != 900 || !x.Roots[1].Missing {
		t.Fatalf("temp: pastas = %+v", x.Roots)
	}

	// Despejos: a pasta Minidump e o arquivo MEMORY.DMP, que fica solto no Windows.
	write(t, filepath.Join(env.windir, "Minidump", "1.dmp"), 50)
	write(t, filepath.Join(env.windir, "MEMORY.DMP"), 700)
	x, err = exploreSysCategory(context.Background(), env, "dumps")
	if err != nil {
		t.Fatal(err)
	}
	if x.Size != 750 || len(x.Entries) != 2 || x.Entries[0].Name != "MEMORY.DMP" || x.Entries[0].Root != env.windir {
		t.Fatalf("dumps: %+v", x.Entries)
	}

	// Miniaturas: só os thumbcache_*.db da pasta do Explorador.
	exp := filepath.Join(env.local, `Microsoft\Windows\Explorer`)
	write(t, filepath.Join(exp, "thumbcache_256.db"), 40)
	write(t, filepath.Join(exp, "iconcache_16.db"), 99)
	x, err = exploreSysCategory(context.Background(), env, "thumbs")
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Entries) != 1 || x.Entries[0].Name != "thumbcache_256.db" || x.Size != 40 {
		t.Fatalf("thumbs: %+v", x.Entries)
	}

	// Categorias que só o Windows mede, e ids desconhecidos.
	if _, err := exploreSysCategory(context.Background(), env, "drivers"); err == nil {
		t.Error("drivers: deveria recusar (só o Windows mede)")
	}
	if _, err := exploreSysCategory(context.Background(), env, "nada"); err == nil {
		t.Error("id desconhecido deveria dar erro")
	}
}
