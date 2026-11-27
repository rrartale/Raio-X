package core

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Ícones dos programas, como data URLs PNG de 32×32 (somente leitura):
// programas tradicionais usam o DisplayIcon do registro (ou o executável da
// pasta, ou o ícone guardado pelo Windows Installer); apps da Store usam o
// logotipo declarado no AppxManifest.xml.

var (
	modUser32          = windows.NewLazySystemDLL("user32.dll")
	modGdi32           = windows.NewLazySystemDLL("gdi32.dll")
	procExtractIconExW = modShell32.NewProc("ExtractIconExW")
	procDestroyIcon    = modUser32.NewProc("DestroyIcon")
	procGetIconInfo    = modUser32.NewProc("GetIconInfo")
	procGetDC          = modUser32.NewProc("GetDC")
	procReleaseDC      = modUser32.NewProc("ReleaseDC")
	procGetDIBits      = modGdi32.NewProc("GetDIBits")
	procGetObjectW     = modGdi32.NewProc("GetObjectW")
	procDeleteObject   = modGdi32.NewProc("DeleteObject")
)

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  windows.Handle
	hbmColor windows.Handle
}

type gdiBitmap struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       uintptr
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type bitmapInfo struct {
	header bitmapInfoHeader
	colors [2]uint32
}

// AppIcon devolve o ícone do programa como data URL ("" se não houver).
func AppIcon(a InstalledApp) string {
	if a.Kind == "store" {
		if b := storeLogo(a.Location); b != nil {
			return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
		}
		return ""
	}
	for _, src := range iconSources(a) {
		file, idx := src.file, src.index
		if file == "" || pathMissing(file) {
			continue
		}
		if b, err := extractIconPNG(file, idx); err == nil {
			return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
		}
	}
	return ""
}

type iconSource struct {
	file  string
	index int
}

var reIconIndex = regexp.MustCompile(`,\s*(-?\d+)\s*$`)

func iconSources(a InstalledApp) []iconSource {
	var out []iconSource
	if s := strings.TrimSpace(a.iconSrc); s != "" {
		idx := 0
		if m := reIconIndex.FindStringSubmatchIndex(s); m != nil {
			idx, _ = strconv.Atoi(s[m[2]:m[3]])
			s = s[:m[0]]
		}
		s = strings.Trim(strings.TrimSpace(s), `"`)
		if strings.ContainsAny(s, `\/`) {
			out = append(out, iconSource{s, idx})
		}
	}
	// ícone guardado pelo Windows Installer (programas MSI)
	if _, sub, ok := strings.Cut(a.ID, "|"); ok && strings.HasPrefix(sub, "{") {
		if wd, err := windows.GetWindowsDirectory(); err == nil {
			for _, pat := range []string{"*.ico", "*.exe"} {
				m, _ := filepath.Glob(filepath.Join(wd, "Installer", sub, pat))
				sort.Strings(m)
				for _, f := range m {
					out = append(out, iconSource{f, 0})
				}
			}
		}
	}
	// executável principal na pasta de instalação
	if a.Location != "" && !a.LocationMissing && !IsDriveRoot(a.Location) {
		if exe := guessMainExe(a.Location, a.Name); exe != "" {
			out = append(out, iconSource{exe, 0})
		}
	}
	return out
}

// guessMainExe procura, no primeiro nível da pasta, o .exe com o nome mais
// parecido com o do programa (ignorando desinstaladores).
func guessMainExe(dir, name string) string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	key := nameKey(cleanProductName(name))
	best, bestScore := "", 0
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.EqualFold(filepath.Ext(n), ".exe") {
			continue
		}
		k := nameKey(strings.TrimSuffix(n, filepath.Ext(n)))
		if strings.Contains(k, "unins") || strings.Contains(k, "uninst") || strings.Contains(k, "setup") || strings.Contains(k, "update") || strings.Contains(k, "crash") || strings.Contains(k, "helper") {
			continue
		}
		score := 1
		switch {
		case k != "" && k == key:
			score = 4
		case k != "" && key != "" && (strings.Contains(key, k) || strings.Contains(k, key)):
			score = 3
		}
		if score > bestScore {
			best, bestScore = filepath.Join(dir, n), score
		}
	}
	if bestScore < 3 {
		return "" // sem um nome parecido, melhor não chutar
	}
	return best
}

// extractIconPNG extrai o ícone grande (32×32) e o converte em PNG.
func extractIconPNG(file string, index int) ([]byte, error) {
	p, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return nil, err
	}
	var large windows.Handle
	n, _, _ := procExtractIconExW.Call(uintptr(unsafe.Pointer(p)), uintptr(int32(index)), uintptr(unsafe.Pointer(&large)), 0, 1)
	if n == 0 || n == 0xFFFFFFFF || large == 0 {
		return nil, errors.New("sem ícone")
	}
	defer procDestroyIcon.Call(uintptr(large))
	img, err := hiconToImage(large)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func hiconToImage(h windows.Handle) (*image.NRGBA, error) {
	var ii iconInfo
	if r, _, _ := procGetIconInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&ii))); r == 0 {
		return nil, errors.New("GetIconInfo falhou")
	}
	if ii.hbmMask != 0 {
		defer procDeleteObject.Call(uintptr(ii.hbmMask))
	}
	if ii.hbmColor == 0 {
		return nil, errors.New("ícone monocromático")
	}
	defer procDeleteObject.Call(uintptr(ii.hbmColor))
	var bm gdiBitmap
	if r, _, _ := procGetObjectW.Call(uintptr(ii.hbmColor), unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		return nil, errors.New("GetObject falhou")
	}
	w, hgt := int(bm.bmWidth), int(bm.bmHeight)
	if w <= 0 || hgt <= 0 || w > 256 || hgt > 256 {
		return nil, errors.New("tamanho de ícone inesperado")
	}
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return nil, errors.New("GetDC falhou")
	}
	defer procReleaseDC.Call(0, hdc)
	read := func(hbm windows.Handle) ([]byte, error) {
		bi := bitmapInfo{header: bitmapInfoHeader{biWidth: int32(w), biHeight: -int32(hgt), biPlanes: 1, biBitCount: 32}}
		bi.header.biSize = uint32(unsafe.Sizeof(bi.header))
		buf := make([]byte, w*hgt*4)
		if r, _, _ := procGetDIBits.Call(hdc, uintptr(hbm), 0, uintptr(hgt), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0); r == 0 {
			return nil, errors.New("GetDIBits falhou")
		}
		return buf, nil
	}
	px, err := read(ii.hbmColor)
	if err != nil {
		return nil, err
	}
	hasAlpha := false
	for i := 3; i < len(px); i += 4 {
		if px[i] != 0 {
			hasAlpha = true
			break
		}
	}
	var mask []byte
	if !hasAlpha && ii.hbmMask != 0 {
		mask, _ = read(ii.hbmMask)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, hgt))
	for y := 0; y < hgt; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			a := px[i+3]
			if !hasAlpha {
				a = 255
				if mask != nil && mask[i] != 0 { // branco na máscara = transparente
					a = 0
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{R: px[i+2], G: px[i+1], B: px[i], A: a})
		}
	}
	return img, nil
}

// ---------- apps da Store ----------

type appxManifest struct {
	Properties struct {
		Logo string `xml:"Logo"`
	} `xml:"Properties"`
	Applications struct {
		App []struct {
			Visual struct {
				Square44 string `xml:"Square44x44Logo,attr"`
				Bg       string `xml:"BackgroundColor,attr"`
			} `xml:"VisualElements"`
		} `xml:"Application"`
	} `xml:"Applications"`
}

// storeLogo lê o logotipo do pacote, preferindo a versão de 32 px sem placa.
func storeLogo(location string) []byte {
	if location == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(location, "AppxManifest.xml"))
	if err != nil || len(b) > 4<<20 {
		return nil
	}
	var m appxManifest
	if xml.Unmarshal(b, &m) != nil {
		return nil
	}
	var cands []string
	for _, a := range m.Applications.App {
		if a.Visual.Square44 != "" {
			cands = append(cands, a.Visual.Square44)
		}
	}
	if m.Properties.Logo != "" {
		cands = append(cands, m.Properties.Logo)
	}
	// a primeira variante que não seja um desenho todo branco (some no tema claro)
	var fallback []byte
	for _, c := range cands {
		for _, f := range logoFiles(filepath.Join(location, filepath.FromSlash(strings.ReplaceAll(c, `\`, "/")))) {
			data, err := os.ReadFile(f)
			if err != nil || len(data) > 512<<10 {
				continue
			}
			if !mostlyWhite(data) {
				return data
			}
			if fallback == nil {
				fallback = data
			}
		}
	}
	if fallback != nil {
		// só há desenho branco: aplica a cor de fundo do app, como no Menu Iniciar
		bg := ""
		for _, a := range m.Applications.App {
			bg = firstNonEmpty(bg, a.Visual.Bg)
		}
		if tile := onBackground(fallback, bg); tile != nil {
			return tile
		}
	}
	return fallback
}

var reHexColor = regexp.MustCompile(`^#([0-9a-fA-F]{6})$`)

// onBackground desenha o logotipo sobre um quadrado arredondado da cor do app
// (azul do Windows quando ele declara fundo transparente).
func onBackground(data []byte, bg string) []byte {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	c := color.NRGBA{0x00, 0x78, 0xD4, 255}
	if m := reHexColor.FindStringSubmatch(strings.TrimSpace(bg)); m != nil {
		v, _ := strconv.ParseUint(m[1], 16, 32)
		c = color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	r := w / 6
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// cantos arredondados
			dx, dy := 0, 0
			if x < r {
				dx = r - x
			} else if x >= w-r {
				dx = x - (w - r - 1)
			}
			if y < r {
				dy = r - y
			} else if y >= h-r {
				dy = y - (h - r - 1)
			}
			if dx*dx+dy*dy > r*r {
				continue
			}
			s := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			a := uint32(s.A)
			mix := func(f, bk uint8) uint8 { return uint8((uint32(f)*a + uint32(bk)*(255-a)) / 255) }
			dst.SetNRGBA(x, y, color.NRGBA{mix(s.R, c.R), mix(s.G, c.G), mix(s.B, c.B), 255})
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, dst) != nil {
		return nil
	}
	return buf.Bytes()
}

// mostlyWhite indica um PNG cujos pixels visíveis são quase todos brancos.
func mostlyWhite(data []byte) bool {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	var vis, white int
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 64 {
				continue
			}
			vis++
			if c.R > 225 && c.G > 225 && c.B > 225 {
				white++
			}
		}
	}
	return vis > 0 && white*100 >= vis*85
}

// logoFiles lista as variantes (Logo.targetsize-32.png, Logo.scale-100.png...)
// da preferida para a menos indicada.
func logoFiles(declared string) []string {
	dir := filepath.Dir(declared)
	ext := filepath.Ext(declared)
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(declared), ext))
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	prefs := []string{".targetsize-32_altform-unplated", ".targetsize-32_altform-lightunplated", ".targetsize-32", ".targetsize-48_altform-unplated", ".targetsize-48", ".scale-100", ".scale-125", ".scale-150", ".scale-200", ""}
	type cand struct {
		path string
		rank int
	}
	var list []cand
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		if e.IsDir() || !strings.HasSuffix(n, strings.ToLower(ext)) || !strings.HasPrefix(n, base) {
			continue
		}
		q := strings.TrimSuffix(strings.TrimPrefix(n, base), strings.ToLower(ext))
		if strings.Contains(q, "contrast") || (q != "" && !strings.HasPrefix(q, ".")) {
			continue
		}
		rank := len(prefs)
		for i, p := range prefs {
			if q == p {
				rank = i
				break
			}
		}
		list = append(list, cand{filepath.Join(dir, e.Name()), rank})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].rank < list[j].rank })
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = c.path
	}
	return out
}
