package main

import (
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestFitWindowState(t *testing.T) {
	one := []application.Rect{{X: 0, Y: 0, Width: 1920, Height: 1040}}
	two := append(one, application.Rect{X: 1920, Y: 0, Width: 2560, Height: 1400})

	cases := []struct {
		name    string
		st      windowState
		screens []application.Rect
		ok      bool
		want    windowState
	}{
		{"cabe na tela", windowState{X: 100, Y: 50, Width: 1400, Height: 900}, one, true,
			windowState{X: 100, Y: 50, Width: 1400, Height: 900}},
		{"menor que o mínimo sobe para o mínimo", windowState{X: 10, Y: 10, Width: 500, Height: 300}, one, true,
			windowState{X: 10, Y: 10, Width: winMinWidth, Height: winMinHeight}},
		{"maior que a tela encolhe", windowState{X: 0, Y: 0, Width: 4000, Height: 3000}, one, true,
			windowState{X: 0, Y: 0, Width: 1920, Height: 1040}},
		{"no segundo monitor", windowState{X: 2100, Y: 100, Width: 1500, Height: 1000}, two, true,
			windowState{X: 2100, Y: 100, Width: 1500, Height: 1000}},
		{"monitor desligado: volta ao padrão", windowState{X: 2100, Y: 100, Width: 1500, Height: 1000}, one, false, windowState{}},
		{"barra de título acima da tela", windowState{X: 100, Y: -500, Width: 1400, Height: 900}, one, false, windowState{}},
		{"sem telas", windowState{X: 0, Y: 0, Width: 1400, Height: 900}, nil, false, windowState{}},
		{"vazio", windowState{}, one, false, windowState{}},
	}
	for _, c := range cases {
		got, ok := fitWindowState(c.st, c.screens)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s: got %+v ok=%v, want %+v ok=%v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestWindowStateFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "janela.json")
	if _, ok := loadWindowState(p); ok {
		t.Fatal("arquivo inexistente não pode valer")
	}
	st := windowState{X: -8, Y: 20, Width: 1500, Height: 950, Maximised: true}
	saveWindowState(p, st)
	got, ok := loadWindowState(p)
	if !ok || got != st {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
	saveWindowState(p, windowState{}) // tamanho zero não sobrescreve
	if got, _ := loadWindowState(p); got != st {
		t.Fatalf("estado zerado sobrescreveu: %+v", got)
	}
}
