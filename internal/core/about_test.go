package core

import "testing"

func TestAboutInfoReal(t *testing.T) {
	b, s := ReadBuildInfo(), ReadSystemInfo()
	if s.Windows == "" || s.Build == "" || s.RAM == 0 || s.Cores == 0 {
		t.Errorf("informações do sistema incompletas: %+v", s)
	}
	t.Log("\n" + AboutText("teste", b, s))
}
