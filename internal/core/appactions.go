package core

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Ações rápidas por programa: abrir a chave dele no Editor do Registro e
// abrir o instalador em modo Modificar/Reparar. Tudo é relido do registro
// aqui; nada do que a interface manda vira comando.

var reMsiGUID = regexp.MustCompile(`^\{[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}\}$`)

// appRoot acha a raiz do registro de um programa tradicional pelo ID.
func appRoot(id string) (*uninstallRoot, string, error) {
	tag, sub, ok := strings.Cut(id, "|")
	if !ok || sub == "" || strings.ContainsAny(sub, `\/`) {
		return nil, "", errors.New("programa inválido")
	}
	for i := range uninstallRoots {
		if uninstallRoots[i].tag == tag {
			return &uninstallRoots[i], sub, nil
		}
	}
	return nil, "", errors.New("programa inválido")
}

// modifyCommand devolve o comando de Modificar/Reparar que o instalador
// registrou: ModifyPath, ou a manutenção do Windows Installer (MSI).
func modifyCommand(k registry.Key, sub string) (string, string, bool) {
	if v, ok := regInt(k, "NoModify"); ok && v == 1 {
		return "", "", false
	}
	if mp := regString(k, "ModifyPath"); mp != "" {
		exe, args, err := splitCommandLine(mp)
		if err != nil || (strings.ContainsAny(exe, `\/`) && pathMissing(exe)) {
			return "", "", false
		}
		return exe, args, true
	}
	if v, ok := regInt(k, "WindowsInstaller"); ok && v == 1 && reMsiGUID.MatchString(sub) {
		return "msiexec.exe", "/i " + sub, true
	}
	return "", "", false
}

// ModifyApp abre o instalador do programa em modo de manutenção
// (Modificar/Reparar). O Windows pede administrador se o instalador precisar.
func ModifyApp(id string) error {
	r, sub, err := appRoot(id)
	if err != nil {
		return err
	}
	k, err := registry.OpenKey(r.root, uninstallPath+`\`+sub, registry.READ|r.access)
	if err != nil {
		return errors.New("o programa não está mais registrado; atualize a lista")
	}
	defer k.Close()
	exe, args, ok := modifyCommand(k, sub)
	if !ok {
		return errors.New("o instalador deste programa não oferece Modificar ou Reparar")
	}
	return shellOpen(exe, args, "o instalador")
}

// AppRegistryKey devolve o caminho completo da chave do programa no registro.
func AppRegistryKey(id string) (string, error) {
	r, sub, err := appRoot(id)
	if err != nil {
		return "", err
	}
	base := `HKEY_CURRENT_USER\` + uninstallPath
	if r.root == registry.LOCAL_MACHINE {
		base = `HKEY_LOCAL_MACHINE\` + uninstallPath
		if r.access == registry.WOW64_32KEY {
			base = `HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\` + strings.TrimPrefix(uninstallPath, `SOFTWARE\`)
		}
	}
	return base + `\` + sub, nil
}

var regPrefixes = []struct {
	short, long string
	root        registry.Key
}{
	{"HKCU", "HKEY_CURRENT_USER", registry.CURRENT_USER},
	{"HKLM", "HKEY_LOCAL_MACHINE", registry.LOCAL_MACHINE},
	{"HKU", "HKEY_USERS", registry.USERS},
	{"HKCR", "HKEY_CLASSES_ROOT", registry.CLASSES_ROOT},
}

// normalizeRegPath aceita "HKCU\..." ou "HKEY_CURRENT_USER\..." e devolve a
// forma longa, a raiz e a subchave.
func normalizeRegPath(p string) (string, registry.Key, string, error) {
	p = strings.TrimSpace(strings.TrimRight(p, `\`))
	if p == "" || strings.ContainsAny(p, "\x00\r\n") || len(p) > 1024 {
		return "", 0, "", errors.New("caminho de registro inválido")
	}
	head, sub, _ := strings.Cut(p, `\`)
	for _, x := range regPrefixes {
		if strings.EqualFold(head, x.short) || strings.EqualFold(head, x.long) {
			full := x.long
			if sub != "" {
				full += `\` + sub
			}
			return full, x.root, sub, nil
		}
	}
	return "", 0, "", errors.New("caminho de registro inválido")
}

// OpenRegistryKey abre o Editor do Registro já na chave indicada. O Editor
// do Registro pede administrador por conta própria; o Raio-X não altera nada.
func OpenRegistryKey(path string) error {
	full, root, sub, err := normalizeRegPath(path)
	if err != nil {
		return err
	}
	// caminhos com WOW6432Node são abertos como estão (sem redirecionamento)
	k, err := registry.OpenKey(root, sub, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			k = 0
		} else {
			return errors.New("a chave não existe mais no registro: " + full)
		}
	}
	if k != 0 {
		k.Close()
	}
	// O Editor do Registro abre na última chave vista (LastKey). O prefixo do
	// "Computador" é traduzido no Windows, então reaproveita o que já estiver lá.
	ak, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Applets\Regedit`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("não foi possível preparar o Editor do Registro: %v", err)
	}
	prefix := ""
	if old, _, err := ak.GetStringValue("LastKey"); err == nil {
		if i := strings.Index(strings.ToUpper(old), `\HKEY_`); i > 0 {
			prefix = old[:i+1]
		}
	}
	err = ak.SetStringValue("LastKey", prefix+full)
	ak.Close()
	if err != nil {
		return fmt.Errorf("não foi possível preparar o Editor do Registro: %v", err)
	}
	// -m abre uma janela nova mesmo que o Editor já esteja aberto
	return shellOpen(windowsDir()+`\regedit.exe`, "-m", "o Editor do Registro")
}

func windowsDir() string {
	if d, err := windows.GetWindowsDirectory(); err == nil && d != "" {
		return d
	}
	return `C:\Windows`
}

// shellOpen abre um programa pelo Windows (que mostra o aviso do UAC quando
// o manifesto dele pede administrador).
func shellOpen(exe, args, what string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, _ := windows.UTF16PtrFromString(exe)
	var argp *uint16
	if args != "" {
		argp, _ = windows.UTF16PtrFromString(args)
	}
	if err := windows.ShellExecute(0, verb, file, argp, nil, windows.SW_SHOWNORMAL); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("cancelado no aviso do Windows")
		}
		return fmt.Errorf("não foi possível abrir %s: %v", what, err)
	}
	return nil
}
