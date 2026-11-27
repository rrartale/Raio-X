package core

import (
	"context"
	"testing"
)

func TestRegistryPaths(t *testing.T) {
	cases := map[string]string{
		`HKCU\Software\X\`:             `HKEY_CURRENT_USER\Software\X`,
		`hklm\SOFTWARE\WOW6432Node\Y`:  `HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Y`,
		`HKEY_USERS\S-1-5-21\Software`: `HKEY_USERS\S-1-5-21\Software`,
	}
	for in, want := range cases {
		if got, _, _, err := normalizeRegPath(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", `C:\Windows`, "HKCU\a\nb", `HKXX\a`} {
		if _, _, _, err := normalizeRegPath(bad); err == nil {
			t.Errorf("%q deveria ser recusado", bad)
		}
	}
	if p, _ := AppRegistryKey("HKLM32|{ABC}"); p != `HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\{ABC}` {
		t.Error(p)
	}
	if p, _ := AppRegistryKey("HKCU|Zeta"); p != `HKEY_CURRENT_USER\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Zeta` {
		t.Error(p)
	}
	if _, err := AppRegistryKey(`HKCU|..\x`); err == nil {
		t.Error("subchave com barra deveria ser recusada")
	}
}

// Somente leitura: quantos programas oferecem Modificar/Reparar.
func TestCanModifyReal(t *testing.T) {
	n, m := 0, 0
	for _, a := range ListInstalledApps(context.Background()).Apps {
		if a.Kind == "win32" {
			n++
			if a.CanModify {
				m++
				t.Logf("modificar: %s", a.Name)
			}
		}
	}
	t.Logf("%d de %d programas com Modificar/Reparar", m, n)
}
