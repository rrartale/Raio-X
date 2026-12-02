package core

// Chamadas à msi.dll (Windows Installer), todas de leitura. Ficam isoladas
// aqui, atrás da interface msiAPI, para o inventário poder ser testado com
// uma API simulada.
//
// Funções usadas (versões Unicode):
//   MsiEnumProductsExW   – lista os produtos de um contexto
//   MsiGetProductInfoExW – lê uma propriedade de um produto (LocalPackage…)
//   MsiEnumPatchesExW    – lista as atualizações (patches)
//   MsiGetPatchInfoExW   – lê uma propriedade de um patch
//
// Win32_Product (WMI) não é usado: consultar essa classe faz o Windows
// conferir e até reparar cada produto instalado.

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Contextos de instalação (MSIINSTALLCONTEXT).
const (
	msiCtxUserManaged   uint32 = 1
	msiCtxUserUnmanaged uint32 = 2
	msiCtxMachine       uint32 = 4
	msiCtxAllUser              = msiCtxUserManaged | msiCtxUserUnmanaged
	msiCtxAll                  = msiCtxAllUser | msiCtxMachine
)

// Estados de patch (MSIPATCHSTATE).
const (
	msiPatchApplied    uint32 = 1
	msiPatchSuperseded uint32 = 2
	msiPatchObsoleted  uint32 = 4
	msiPatchRegistered uint32 = 8
	msiPatchAll               = msiPatchApplied | msiPatchSuperseded | msiPatchObsoleted | msiPatchRegistered
)

// Códigos de retorno que o inventário trata.
const (
	msiOK              uint32 = 0
	msiAccessDenied    uint32 = 5
	msiInvalidParam    uint32 = 87
	msiMoreData        uint32 = 234
	msiNoMoreItems     uint32 = 259
	msiUnknownProduct  uint32 = 1605
	msiUnknownProperty uint32 = 1608
	msiBadConfig       uint32 = 1610
	msiFunctionFailed  uint32 = 1627
	msiUnknownPatch    uint32 = 1647
)

// msiEveryone é o SID "todos": pede a enumeração de todos os usuários (o
// Windows só atende quem tem administrador).
const msiEveryone = "S-1-1-0"

// msiGUIDLen é o tamanho de um GUID com chaves, mais o NUL final.
const msiGUIDLen = 39

// msiAPI é o que o inventário precisa do Windows Installer.
type msiAPI interface {
	// EnumProducts devolve o produto de número index no escopo pedido.
	EnumProducts(userSid string, context, index uint32) (code string, foundContext uint32, foundSid string, errno uint32)
	// ProductInfo lê uma propriedade de um produto em um contexto só.
	ProductInfo(code, userSid string, context uint32, property string) (string, uint32)
	// EnumPatches devolve o patch de número index no escopo pedido.
	EnumPatches(userSid string, context, filter, index uint32) (patch, product string, foundContext uint32, foundSid string, errno uint32)
	// PatchInfo lê uma propriedade de um patch aplicado a um produto.
	PatchInfo(patch, product, userSid string, context uint32, property string) (string, uint32)
}

var (
	modMsi                   = windows.NewLazySystemDLL("msi.dll")
	procMsiEnumProductsExW   = modMsi.NewProc("MsiEnumProductsExW")
	procMsiGetProductInfoExW = modMsi.NewProc("MsiGetProductInfoExW")
	procMsiEnumPatchesExW    = modMsi.NewProc("MsiEnumPatchesExW")
	procMsiGetPatchInfoExW   = modMsi.NewProc("MsiGetPatchInfoExW")
)

// winMsiAPI chama a msi.dll deste computador.
type winMsiAPI struct{}

// msiAvailable confere se a msi.dll e as funções existem.
func msiAvailable() error {
	for _, p := range []*windows.LazyProc{procMsiEnumProductsExW, procMsiGetProductInfoExW, procMsiEnumPatchesExW, procMsiGetPatchInfoExW} {
		if err := p.Find(); err != nil {
			return fmt.Errorf("a API do Windows Installer não está disponível (%v)", err)
		}
	}
	return nil
}

// optPtr devolve o ponteiro UTF-16 do texto, ou nil quando ele é vazio (a
// API trata NULL como "o usuário atual").
func optPtr(s string) *uint16 {
	if s == "" {
		return nil
	}
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return nil
	}
	return p
}

func (winMsiAPI) EnumProducts(userSid string, context, index uint32) (string, uint32, string, uint32) {
	var code [msiGUIDLen]uint16
	var found uint32
	sid := make([]uint16, 128)
	for {
		n := uint32(len(sid))
		r, _, _ := procMsiEnumProductsExW.Call(0, uintptr(unsafe.Pointer(optPtr(userSid))), uintptr(context), uintptr(index),
			uintptr(unsafe.Pointer(&code[0])), uintptr(unsafe.Pointer(&found)), uintptr(unsafe.Pointer(&sid[0])), uintptr(unsafe.Pointer(&n)))
		if uint32(r) == msiMoreData && int(n) >= len(sid) {
			sid = make([]uint16, n+1) // n vem sem o NUL final
			continue
		}
		if uint32(r) != msiOK {
			return "", 0, "", uint32(r)
		}
		return windows.UTF16ToString(code[:]), found, windows.UTF16ToString(sid), msiOK
	}
}

func (winMsiAPI) EnumPatches(userSid string, context, filter, index uint32) (string, string, uint32, string, uint32) {
	var patch, product [msiGUIDLen]uint16
	var found uint32
	sid := make([]uint16, 128)
	for {
		n := uint32(len(sid))
		r, _, _ := procMsiEnumPatchesExW.Call(0, uintptr(unsafe.Pointer(optPtr(userSid))), uintptr(context), uintptr(filter), uintptr(index),
			uintptr(unsafe.Pointer(&patch[0])), uintptr(unsafe.Pointer(&product[0])), uintptr(unsafe.Pointer(&found)),
			uintptr(unsafe.Pointer(&sid[0])), uintptr(unsafe.Pointer(&n)))
		if uint32(r) == msiMoreData && int(n) >= len(sid) {
			sid = make([]uint16, n+1)
			continue
		}
		if uint32(r) != msiOK {
			return "", "", 0, "", uint32(r)
		}
		return windows.UTF16ToString(patch[:]), windows.UTF16ToString(product[:]), found, windows.UTF16ToString(sid), msiOK
	}
}

// msiString chama uma função "Get…Info" com o padrão de buffer da API: se o
// texto não couber, ela devolve ERROR_MORE_DATA e o tamanho necessário (sem o
// NUL final), e a chamada é repetida com um buffer maior.
func msiString(call func(buf *uint16, n *uint32) uint32) (string, uint32) {
	buf := make([]uint16, 260)
	for i := 0; i < 4; i++ {
		n := uint32(len(buf))
		r := call(&buf[0], &n)
		if r == msiMoreData {
			buf = make([]uint16, n+1)
			continue
		}
		if r != msiOK {
			return "", r
		}
		return windows.UTF16ToString(buf), msiOK
	}
	return "", msiMoreData
}

func (winMsiAPI) ProductInfo(code, userSid string, context uint32, property string) (string, uint32) {
	c, err := windows.UTF16PtrFromString(code)
	if err != nil {
		return "", msiInvalidParam
	}
	p, _ := windows.UTF16PtrFromString(property)
	sid := optPtr(userSid)
	return msiString(func(buf *uint16, n *uint32) uint32 {
		r, _, _ := procMsiGetProductInfoExW.Call(uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(sid)), uintptr(context),
			uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(buf)), uintptr(unsafe.Pointer(n)))
		return uint32(r)
	})
}

func (winMsiAPI) PatchInfo(patch, product, userSid string, context uint32, property string) (string, uint32) {
	pc, err := windows.UTF16PtrFromString(patch)
	if err != nil {
		return "", msiInvalidParam
	}
	pr, err := windows.UTF16PtrFromString(product)
	if err != nil {
		return "", msiInvalidParam
	}
	p, _ := windows.UTF16PtrFromString(property)
	sid := optPtr(userSid)
	return msiString(func(buf *uint16, n *uint32) uint32 {
		r, _, _ := procMsiGetPatchInfoExW.Call(uintptr(unsafe.Pointer(pc)), uintptr(unsafe.Pointer(pr)), uintptr(unsafe.Pointer(sid)), uintptr(context),
			uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(buf)), uintptr(unsafe.Pointer(n)))
		return uint32(r)
	})
}

// msiErrText traduz os códigos de retorno mais comuns.
func msiErrText(code uint32) string {
	switch code {
	case msiAccessDenied:
		return "acesso negado (exige administrador)"
	case msiBadConfig:
		return "os dados de configuração do Windows Installer estão corrompidos"
	case msiInvalidParam:
		return "parâmetro inválido"
	case msiUnknownProduct:
		return "produto desconhecido"
	case msiUnknownPatch:
		return "patch desconhecido"
	case msiUnknownProperty:
		return "propriedade desconhecida"
	case msiFunctionFailed:
		return "a função do Windows Installer falhou"
	case msiMoreData:
		return "o texto devolvido não coube no buffer"
	}
	return windows.Errno(code).Error()
}
