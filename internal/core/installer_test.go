package core

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Usa uma chave de teste em HKCU\Software, apagada no fim.
func TestSyncInstalledVersion(t *testing.T) {
	old := installerKey
	installerKey = fmt.Sprintf(`Software\RaioXTesteInstalador-%d`, os.Getpid())
	t.Cleanup(func() {
		registry.DeleteKey(registry.CURRENT_USER, installerKey)
		installerKey = old
	})

	dir := t.TempDir()
	exe := filepath.Join(dir, "RaioXDoDisco.exe")
	if err := os.WriteFile(exe, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if done, err := SyncInstalledVersion(exe, "9.9.9"); done || err != nil {
		t.Fatalf("sem instalação não podia gravar: %v %v", done, err)
	}

	k, _, err := registry.CreateKey(registry.CURRENT_USER, installerKey, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	k.SetStringValue("InstallLocation", dir+`\`) // o Inno Setup grava com a barra no fim
	k.SetStringValue("DisplayVersion", "3.0.7")

	other := filepath.Join(t.TempDir(), "RaioXDoDisco.exe")
	if done, _ := SyncInstalledVersion(other, "9.9.9"); done {
		t.Fatal("cópia em outra pasta não podia mexer na instalação")
	}
	if done, err := SyncInstalledVersion(exe, "9.9.9"); !done || err != nil {
		t.Fatalf("devia gravar: %v %v", done, err)
	}
	if v, _, _ := k.GetStringValue("DisplayVersion"); v != "9.9.9" {
		t.Fatalf("versão no registro: %q", v)
	}
	if done, _ := SyncInstalledVersion(exe, "9.9.9"); done {
		t.Fatal("versão igual não precisa gravar de novo")
	}
}
