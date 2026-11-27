package core

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// queryRecycleBin devolve o tamanho ocupado e o número de itens da Lixeira de
// uma unidade (root no formato "C:\").
func queryRecycleBin(root string) (size, items int64, err error) {
	rp, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, 0, err
	}
	info := shQueryRBInfo{cbSize: uint32(unsafe.Sizeof(shQueryRBInfo{}))}
	hr, _, _ := procSHQueryRecycleBinW.Call(uintptr(unsafe.Pointer(rp)), uintptr(unsafe.Pointer(&info)))
	if hr != 0 {
		return 0, 0, errors.New("SHQueryRecycleBinW falhou")
	}
	return info.i64Size, info.i64NumItems, nil
}

// recycleBinMax lê a capacidade máxima configurada para a Lixeira da unidade
// (Propriedades da Lixeira). Devolve 0 se não for possível saber.
func recycleBinMax(root string) int64 {
	guid := volumeGUID(root)
	if guid == "" {
		return 0
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\`+guid, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("MaxCapacity")
	if err != nil || v == 0 {
		return 0
	}
	return int64(v) * 1024 * 1024
}
