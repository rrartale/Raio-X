package core

// Chamadas nativas do Windows usadas pelo aplicativo: identidade de arquivos,
// caminho final, Lixeira (SHFileOperationW), Explorador e DPAPI.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	modShell32                     = windows.NewLazySystemDLL("shell32.dll")
	procSHFileOperationW           = modShell32.NewProc("SHFileOperationW")
	procSHQueryRecycleBinW         = modShell32.NewProc("SHQueryRecycleBinW")
	procILCreateFromPathW          = modShell32.NewProc("ILCreateFromPathW")
	procILFree                     = modShell32.NewProc("ILFree")
	procSHOpenFolderAndSelectItems = modShell32.NewProc("SHOpenFolderAndSelectItems")
)

const (
	fileReadAttributes = 0x80

	foDelete              = 0x0003
	fofSilent             = 0x0004
	fofNoConfirmation     = 0x0010
	fofAllowUndo          = 0x0040
	fofNoErrorUI          = 0x0400
	fofNoConnectedElement = 0x2000
	fofWantNukeWarning    = 0x4000
)

// FileID identifica um arquivo de forma única dentro do sistema: número de
// série do volume + índice do arquivo (NTFS file ID).
type FileID struct {
	Vol uint32 `json:"vol"`
	Hi  uint32 `json:"hi"`
	Lo  uint32 `json:"lo"`
}

func (f FileID) IsZero() bool { return f.Vol == 0 && f.Hi == 0 && f.Lo == 0 }

// fileIdentity abre o item sem seguir pontos de nova análise e lê seu ID.
func fileIdentity(path string) (FileID, error) {
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return FileID{}, err
	}
	h, err := windows.CreateFile(p, fileReadAttributes,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return FileID{}, err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return FileID{}, err
	}
	return FileID{Vol: info.VolumeSerialNumber, Hi: info.FileIndexHigh, Lo: info.FileIndexLow}, nil
}

// finalPath resolve o caminho real (links nos ancestrais, nomes 8.3, maiúsculas).
func finalPath(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(p, fileReadAttributes,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", err
		}
		if int(n) < len(buf) {
			s := windows.UTF16ToString(buf[:n])
			switch {
			case strings.HasPrefix(s, `\\?\UNC\`):
				s = `\\` + s[8:]
			case strings.HasPrefix(s, `\\?\`):
				s = s[4:]
			}
			return s, nil
		}
		buf = make([]uint16, n+1)
	}
}

// longPath adiciona o prefixo \\?\ para caminhos longos em chamadas diretas à API.
func longPath(p string) string {
	if len(p) < 248 || strings.HasPrefix(p, `\\?\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}

// isLinkLike indica links simbólicos, junctions e pontos de montagem.
// O Go não marca como diretório os pontos de nova análise "substitutos de nome"
// (junctions/montagens), então um item com atributo de diretório que não é
// reportado como diretório é tratado como link. Pastas do OneDrive (reparse
// de nuvem) continuam sendo diretórios normais.
func isLinkLike(fi fs.FileInfo) bool {
	if fi.Mode()&fs.ModeSymlink != 0 {
		return true
	}
	if a, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		if a.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 &&
			a.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 && !fi.IsDir() {
			return true
		}
	}
	return false
}

// moveNoReplace move sem sobrescrever: falha se o destino já existir.
func moveNoReplace(src, dst string) error {
	// pastas críticas do Windows: nada sai delas nem entra nelas (protect.go)
	if err := guardModify(src); err != nil {
		return err
	}
	if err := guardModify(dst); err != nil {
		return err
	}
	s, err := windows.UTF16PtrFromString(longPath(src))
	if err != nil {
		return err
	}
	d, err := windows.UTF16PtrFromString(longPath(dst))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(s, d, 0)
}

type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// shellRecycle envia um item à Lixeira com a API do Shell. FOF_WANTNUKEWARNING
// garante que o Windows avise (em vez de excluir em silêncio) caso o item não
// possa ir para a Lixeira.
func shellRecycle(path string) error {
	// pastas críticas do Windows: conferidas logo antes do envio (protect.go)
	if err := guardModify(path); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil {
		defer windows.CoUninitialize()
	}
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // lista terminada por dois NULs
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofNoConnectedElement | fofWantNukeWarning,
	}
	r, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if op.fAnyOperationsAborted != 0 {
		return errors.New("operação cancelada no aviso do Windows; o item foi preservado")
	}
	if r != 0 {
		return fmt.Errorf("o Windows recusou o envio à Lixeira (código 0x%X)", r)
	}
	if _, err := os.Lstat(path); err == nil {
		return errors.New("o item continua no local após a operação")
	}
	return nil
}

type shQueryRBInfo struct {
	cbSize      uint32
	_           uint32
	i64Size     int64
	i64NumItems int64
}

// RecycleCheck informa se o volume oferece Lixeira para um item do tamanho dado.
// Para muitos itens, use recycleVols, que confere cada unidade uma vez só
// (a consulta ao Windows leva perto de 0,1 s).
func RecycleCheck(path string, size int64) (bool, string) {
	return recycleVolumeInfo(path).fits(size)
}

// recycleVol é a conferência da Lixeira de uma unidade.
type recycleVol struct {
	vol    string
	ok     bool
	reason string
	maxCap int64 // capacidade máxima configurada (bytes); 0 = sem limite lido
}

// fits diz se um item do tamanho dado pode ir para a Lixeira desta unidade.
func (v recycleVol) fits(size int64) (bool, string) {
	if !v.ok {
		return false, v.reason
	}
	if v.maxCap > 0 && size > v.maxCap {
		return false, fmt.Sprintf("O item (%s) é maior que a capacidade máxima da Lixeira da unidade %s (%s); o item foi preservado.", FormatBytes(size), v.vol, FormatBytes(v.maxCap))
	}
	return true, ""
}

func recycleVolumeInfo(path string) recycleVol {
	vol := filepath.VolumeName(path)
	v := recycleVol{vol: vol}
	if vol == "" || strings.HasPrefix(vol, `\\`) {
		v.reason = "Pastas de rede não têm Lixeira; o item foi preservado."
		return v
	}
	root := vol + `\`
	rp, _ := windows.UTF16PtrFromString(root)
	if t := windows.GetDriveType(rp); t != windows.DRIVE_FIXED {
		v.reason = fmt.Sprintf("A unidade %s é %s e o Windows não oferece Lixeira nela; o item foi preservado.", vol, driveTypeName(t))
		return v
	}
	info := shQueryRBInfo{cbSize: uint32(unsafe.Sizeof(shQueryRBInfo{}))}
	hr, _, _ := procSHQueryRecycleBinW.Call(uintptr(unsafe.Pointer(rp)), uintptr(unsafe.Pointer(&info)))
	if hr != 0 {
		v.reason = fmt.Sprintf("A Lixeira não está disponível na unidade %s; o item foi preservado.", vol)
		return v
	}
	// Configuração da Lixeira por volume (Propriedades da Lixeira).
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket`, registry.QUERY_VALUE); err == nil {
		if n, _, err := k.GetIntegerValue("NukeOnDelete"); err == nil && n == 1 {
			k.Close()
			v.reason = "A Lixeira está configurada para excluir permanentemente; o item foi preservado."
			return v
		}
		k.Close()
	}
	if guid := volumeGUID(root); guid != "" {
		if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\`+guid, registry.QUERY_VALUE); err == nil {
			defer k.Close()
			if n, _, err := k.GetIntegerValue("NukeOnDelete"); err == nil && n == 1 {
				v.reason = fmt.Sprintf("A Lixeira da unidade %s está configurada para excluir permanentemente; o item foi preservado.", vol)
				return v
			}
			if n, _, err := k.GetIntegerValue("MaxCapacity"); err == nil && n > 0 {
				v.maxCap = int64(n) * 1024 * 1024
			}
		}
	}
	v.ok = true
	return v
}

func volumeGUID(root string) string {
	rp, _ := windows.UTF16PtrFromString(root)
	buf := make([]uint16, 64)
	if err := windows.GetVolumeNameForVolumeMountPoint(rp, &buf[0], uint32(len(buf))); err != nil {
		return ""
	}
	s := windows.UTF16ToString(buf)
	i, j := strings.Index(s, "{"), strings.Index(s, "}")
	if i < 0 || j < i {
		return ""
	}
	return s[i : j+1]
}

func driveTypeName(t uint32) string {
	switch t {
	case windows.DRIVE_REMOVABLE:
		return "removível"
	case windows.DRIVE_REMOTE:
		return "de rede"
	case windows.DRIVE_CDROM:
		return "de mídia óptica"
	case windows.DRIVE_RAMDISK:
		return "um disco de RAM"
	default:
		return "de tipo desconhecido"
	}
}

// RevealInExplorer abre o Explorador com o item selecionado.
func RevealInExplorer(path string) error {
	if _, err := os.Lstat(path); err != nil {
		return fmt.Errorf("o caminho não existe mais: %s", path)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	p, _ := windows.UTF16PtrFromString(path)
	pidl, _, _ := procILCreateFromPathW.Call(uintptr(unsafe.Pointer(p)))
	if pidl == 0 {
		return openExplorerCmd(`/select,"` + path + `"`)
	}
	defer procILFree.Call(pidl)
	hr, _, _ := procSHOpenFolderAndSelectItems.Call(pidl, 0, 0, 0)
	if hr != 0 {
		return openExplorerCmd(`/select,"` + path + `"`)
	}
	return nil
}

// OpenFolder abre a pasta no Explorador.
func OpenFolder(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("a pasta não existe mais: %s", path)
	}
	if !fi.IsDir() {
		return RevealInExplorer(path)
	}
	return openExplorerCmd(`"` + path + `"`)
}

// OpenRecycleBin abre a Lixeira do Windows.
func OpenRecycleBin() error { return openExplorerCmd("shell:RecycleBinFolder") }

func openExplorerCmd(args string) error {
	exe := filepath.Join(os.Getenv("WINDIR"), "explorer.exe")
	cmd := exec.Command(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + exe + `" ` + args}
	return cmd.Start()
}

// protectData/unprotectData usam a DPAPI (vinculada ao usuário do Windows).
func protectData(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, nil
	}
	in := windows.DataBlob{Size: uint32(len(plain)), Data: &plain[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

func unprotectData(enc []byte) ([]byte, error) {
	if len(enc) == 0 {
		return nil, nil
	}
	in := windows.DataBlob{Size: uint32(len(enc)), Data: &enc[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
