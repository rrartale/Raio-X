//go:build windows

// fakeapp é o executável dos programas falsos de tools/testapps: só mostra um
// aviso e fecha. Enquanto o aviso está aberto, o processo continua rodando
// (serve para testar "Encerrar o app" e "Aberto agora").
package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func main() {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), filepath.Ext(os.Args[0]))
	title, _ := syscall.UTF16PtrFromString(name)
	msg, _ := syscall.UTF16PtrFromString("Este é um programa falso, criado para testar o Raio-X do Disco.\n\nEle não faz nada. Pode fechar esta janela.")
	const mbIconInformation = 0x40
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), mbIconInformation)
}
