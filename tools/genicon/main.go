// genicon desenha o ícone do Raio-X do Disco (o mesmo desenho do logotipo SVG
// da interface) e grava build/appicon.png (1024 px) e build/windows/icon.ico.
//
//	go run ./tools/genicon
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

type rgba struct{ r, g, b, a float64 } // pré-multiplicado

func over(dst rgba, c [3]float64, a float64) rgba {
	return rgba{c[0]*a + dst.r*(1-a), c[1]*a + dst.g*(1-a), c[2]*a + dst.b*(1-a), a + dst.a*(1-a)}
}

func hex(h uint32) [3]float64 {
	return [3]float64{float64(h>>16&255) / 255, float64(h>>8&255) / 255, float64(h&255) / 255}
}

func lerp(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func roundRect(x, y, x0, y0, x1, y1, r float64) bool {
	cx := math.Max(x0+r, math.Min(x, x1-r))
	cy := math.Max(y0+r, math.Min(y, y1-r))
	return x >= x0 && x <= x1 && y >= y0 && y <= y1 && (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
}

func segDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	ex, ey := ax+t*dx-px, ay+t*dy-py
	return math.Sqrt(ex*ex + ey*ey)
}

// sample devolve a cor em coordenadas 0..64 (como o SVG).
func sample(x, y float64, small bool) rgba {
	var c rgba
	if !roundRect(x, y, 2, 2, 62, 62, 14) {
		return c
	}
	t := ((x - 2) + (y - 2)) / 120
	c = over(c, lerp(hex(0x1f3b8f), hex(0x0b1a45), t), 1)
	ring := hex(0x9fb4ff)
	d := math.Hypot(x-32, y-32)
	sw := 1.0
	if small {
		sw = 1.6 // traços mais grossos nos tamanhos pequenos
	}
	if math.Abs(d-20) <= 1.25*sw {
		c = over(c, ring, .9)
	}
	if math.Abs(d-13.5) <= 1.0*sw {
		c = over(c, ring, .6)
	}
	if !small && math.Abs(d-7) <= 1.0 {
		c = over(c, ring, .45)
	}
	if d <= 2.6*sw {
		c = over(c, [3]float64{1, 1, 1}, 1)
	}
	if roundRect(x, y, 6, 29, 58, 35, 3) {
		u := (x - 6) / 52
		a := 1 - math.Abs(u-.5)*2
		a = math.Pow(math.Max(0, a), .8)
		col := lerp(hex(0x36e3ff), hex(0x7ff3ff), a)
		c = over(c, col, a)
	}
	if segDist(x, y, 44, 44, 54, 54) <= 1.6*sw {
		c = over(c, hex(0xffcf5a), 1)
	}
	return c
}

func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ss := 4
	if size <= 64 {
		ss = 8
	}
	small := size <= 32
	scale := 64.0 / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var acc rgba
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+.5)/float64(ss)) * scale
					y := (float64(py) + (float64(sy)+.5)/float64(ss)) * scale
					s := sample(x, y, small)
					acc.r += s.r
					acc.g += s.g
					acc.b += s.b
					acc.a += s.a
				}
			}
			n := float64(ss * ss)
			a := acc.a / n
			if a <= 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(acc.r / n / a * 255)), G: uint8(math.Round(acc.g / n / a * 255)),
				B: uint8(math.Round(acc.b / n / a * 255)), A: uint8(math.Round(a * 255)),
			})
		}
	}
	return img
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	must(os.MkdirAll(filepath.Join("build", "windows"), 0o755))
	f, err := os.Create(filepath.Join("build", "appicon.png"))
	must(err)
	must(png.Encode(f, render(1024)))
	f.Close()

	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	var images [][]byte
	for _, s := range sizes {
		var b bytes.Buffer
		must(png.Encode(&b, render(s)))
		images = append(images, b.Bytes())
	}
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		w := byte(s)
		if s >= 256 {
			w = 0
		}
		ico.Write([]byte{w, w, 0, 0})
		binary.Write(&ico, binary.LittleEndian, []uint16{1, 32})
		binary.Write(&ico, binary.LittleEndian, []uint32{uint32(len(images[i])), uint32(offset)})
		offset += len(images[i])
	}
	for _, b := range images {
		ico.Write(b)
	}
	must(os.WriteFile(filepath.Join("build", "windows", "icon.ico"), ico.Bytes(), 0o644))
}
