package core

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// BuildInfo descreve como este executável foi gerado (lido do próprio binário).
type BuildInfo struct {
	GoVersion    string `json:"goVersion"`
	WailsVersion string `json:"wailsVersion"`
	Commit       string `json:"commit"`     // hash curto do Git
	CommitTime   int64  `json:"commitTime"` // ms
	Modified     bool   `json:"modified"`   // havia alterações não salvas no Git
	Arch         string `json:"arch"`
}

// SystemInfo resume o computador (somente leitura, nada sai do PC).
type SystemInfo struct {
	Windows       string `json:"windows"`    // "Windows 11 Pro"
	DisplayVer    string `json:"displayVer"` // "25H2"
	Build         string `json:"build"`      // "26300.1234"
	CPU           string `json:"cpu"`
	Cores         int    `json:"cores"`
	RAM           int64  `json:"ram"`
	WebView2      string `json:"webView2"`
	Elevated      bool   `json:"elevated"`
	BootTime      int64  `json:"bootTime"` // ms
	InstallDateMs int64  `json:"installDate"`
}

// ReadBuildInfo lê as informações gravadas pelo compilador Go.
func ReadBuildInfo() BuildInfo {
	b := BuildInfo{GoVersion: strings.TrimPrefix(runtime.Version(), "go"), Arch: runtime.GOARCH}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return b
	}
	for _, d := range bi.Deps {
		if d.Path == "github.com/wailsapp/wails/v3" {
			b.WailsVersion = strings.TrimPrefix(d.Version, "v")
		}
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			if len(s.Value) > 7 {
				b.Commit = s.Value[:7]
			} else {
				b.Commit = s.Value
			}
		case "vcs.time":
			if t, err := time.Parse(time.RFC3339, s.Value); err == nil {
				b.CommitTime = t.UnixMilli()
			}
		case "vcs.modified":
			b.Modified = s.Value == "true"
		}
	}
	return b
}

type memoryStatusEx struct {
	length, memoryLoad                                 uint32
	totalPhys, availPhys, totalPageFile, availPageFile uint64
	totalVirtual, availVirtual, availExtendedVirtual   uint64
}

var procGlobalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
var procGetTickCount64 = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount64")

// ReadSystemInfo lê a versão do Windows, processador, memória e WebView2.
func ReadSystemInfo() SystemInfo {
	s := SystemInfo{Cores: runtime.NumCPU(), Elevated: windows.GetCurrentProcessToken().IsElevated()}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.READ); err == nil {
		s.Windows = regString(k, "ProductName")
		s.DisplayVer = regString(k, "DisplayVersion")
		build := regString(k, "CurrentBuild")
		if ubr, _, err := k.GetIntegerValue("UBR"); err == nil && build != "" {
			s.Build = build + "." + strconv.FormatUint(ubr, 10)
		} else {
			s.Build = build
		}
		// O registro do Windows 11 ainda diz "Windows 10" no nome do produto.
		if n, err := strconv.Atoi(build); err == nil && n >= 22000 {
			s.Windows = strings.Replace(s.Windows, "Windows 10", "Windows 11", 1)
		}
		if d, _, err := k.GetIntegerValue("InstallDate"); err == nil && d > 0 {
			s.InstallDateMs = int64(d) * 1000
		}
		k.Close()
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.READ); err == nil {
		s.CPU = strings.Join(strings.Fields(regString(k, "ProcessorNameString")), " ")
		k.Close()
	}
	m := memoryStatusEx{}
	m.length = uint32(unsafe.Sizeof(m))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		s.RAM = int64(m.totalPhys)
	}
	if r, _, _ := procGetTickCount64.Call(); r != 0 {
		s.BootTime = time.Now().Add(-time.Duration(r) * time.Millisecond).UnixMilli()
	}
	s.WebView2 = webView2Version()
	return s
}

// webView2Version: o runtime "Evergreen" registra a versão no EdgeUpdate.
func webView2Version() string {
	const client = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	for _, c := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + client},
		{registry.LOCAL_MACHINE, `SOFTWARE\` + client},
		{registry.CURRENT_USER, `Software\` + client},
	} {
		k, err := registry.OpenKey(c.root, c.path, registry.READ)
		if err != nil {
			continue
		}
		v := regString(k, "pv")
		k.Close()
		if v != "" && v != "0.0.0.0" {
			return v
		}
	}
	return ""
}

// AboutText monta um resumo em texto para copiar (suporte/relato de problema).
func AboutText(version string, b BuildInfo, s SystemInfo) string {
	var w strings.Builder
	fmt.Fprintf(&w, "Raio-X do Disco %s", version)
	if b.Commit != "" {
		fmt.Fprintf(&w, " (%s", b.Commit)
		if b.Modified {
			w.WriteString(", com alterações locais")
		}
		w.WriteString(")")
	}
	fmt.Fprintf(&w, "\nGo %s", b.GoVersion)
	if b.WailsVersion != "" {
		fmt.Fprintf(&w, " · Wails %s", b.WailsVersion)
	}
	fmt.Fprintf(&w, " · %s\n", b.Arch)
	fmt.Fprintf(&w, "%s %s (build %s)\n", s.Windows, s.DisplayVer, s.Build)
	fmt.Fprintf(&w, "%s · %d núcleos lógicos · %s de RAM\n", s.CPU, s.Cores, FormatBytes(s.RAM))
	if s.WebView2 != "" {
		fmt.Fprintf(&w, "WebView2 %s\n", s.WebView2)
	}
	if s.Elevated {
		w.WriteString("Executando como administrador\n")
	} else {
		w.WriteString("Executando sem administrador\n")
	}
	return w.String()
}

// OpenURI abre um endereço com o programa padrão do Windows.
func OpenURI(uri string) error { return openURI(uri) }
