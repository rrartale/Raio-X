package core

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// installerKey é a entrada de desinstalação que o instalador (Inno Setup,
// installer\RaioXDoDisco.iss) grava em HKCU. O nome vem do AppId de lá.
// Trocado nos testes.
var installerKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{EB8608B2-D419-498F-BCD7-6A0644D0A2B6}_is1`

// SyncInstalledVersion mantém em dia a versão que Configurações › Aplicativos
// mostra: a atualização pelo Sobre troca o executável sem passar pelo
// instalador. Só mexe na entrada do próprio Raio-X, e só quando ela aponta
// para a pasta deste executável (uma cópia portátil em outra pasta não muda
// nada). Diz se gravou.
func SyncInstalledVersion(exe, version string) (bool, error) {
	if exe == "" || version == "" {
		return false, nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, installerKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, nil // não foi instalado pelo instalador
	}
	defer k.Close()
	loc, _, err := k.GetStringValue("InstallLocation")
	if err != nil || loc == "" {
		return false, nil
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	if !strings.EqualFold(filepath.Clean(loc), filepath.Dir(filepath.Clean(exe))) {
		return false, nil
	}
	if cur, _, _ := k.GetStringValue("DisplayVersion"); cur == version {
		return false, nil
	}
	if err := k.SetStringValue("DisplayVersion", version); err != nil {
		return false, err
	}
	return true, nil
}
