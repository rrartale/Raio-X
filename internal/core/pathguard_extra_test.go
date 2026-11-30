package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateRelativeReservedNames(t *testing.T) {
	for _, bad := range []string{"COM0", "lpt0.txt", "COM¹", "Pasta\\LPT³.pdf", "conin$", "CONOUT$.log", "nul.tar.gz", "AUX"} {
		if _, err := ValidateRelative(bad); err == nil {
			t.Errorf("%q deveria ser recusado (nome reservado)", bad)
		}
	}
	for _, ok := range []string{"COM10.txt", "console.log", "Boletos\\LPT.pdf", "comprovante.pdf"} {
		if _, err := ValidateRelative(ok); err != nil {
			t.Errorf("%q deveria ser aceito: %v", ok, err)
		}
	}
}

func TestGuardProtectsAppData(t *testing.T) {
	base := t.TempDir()
	data := filepath.Join(base, "RaioXDoDisco")
	ops := filepath.Join(data, "operacoes")
	other := filepath.Join(base, "Downloads")
	for _, d := range []string{ops, other} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	g := NewGuard()
	g.ProtectAppData(data)
	for _, p := range []string{data, ops} {
		if _, err := g.ValidateWorkFolder(p); err == nil {
			t.Errorf("%s deveria ser recusada (dados do Raio-X)", p)
		}
	}
	if _, err := g.ValidateWorkFolder(other); err != nil {
		t.Errorf("%s deveria ser aceita: %v", other, err)
	}
}
