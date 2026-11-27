package core

import (
	"context"
	"encoding/base64"
	"image"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"testing"
)

// Gera uma folha com os ícones reais para conferência visual (só com RAIOX_ICON_SHEET).
func TestIconSheet(t *testing.T) {
	out := os.Getenv("RAIOX_ICON_SHEET")
	if out == "" {
		t.Skip("defina RAIOX_ICON_SHEET para gerar a folha")
	}
	res := ListInstalledApps(context.Background())
	sheet := image.NewNRGBA(image.Rect(0, 0, 40*16, 40*8))
	n := 0
	for _, a := range res.Apps {
		if a.System || n >= 128 {
			continue
		}
		ic := AppIcon(a)
		if ic == "" {
			continue
		}
		b, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(ic, "data:image/png;base64,"))
		img, err := png.Decode(strings.NewReader(string(b)))
		if err != nil {
			t.Errorf("%s: %v", a.Name, err)
			continue
		}
		x, y := (n%16)*40+4, (n/16)*40+4
		draw.Draw(sheet, image.Rect(x, y, x+32, y+32), img, img.Bounds().Min, draw.Over)
		n++
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_ = png.Encode(f, sheet)
}
