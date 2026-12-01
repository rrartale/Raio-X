package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Tamanho padrão e mínimo da janela principal.
const (
	winWidth     = 1360
	winHeight    = 880
	winMinWidth  = 1080
	winMinHeight = 700
)

// windowState é o tamanho e a posição da janela guardados ao fechar
// (em pixels independentes de escala, como o Wails usa).
type windowState struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

// windowStateFile fica junto dos outros dados do app.
func windowStateFile() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "RaioXDoDisco", "janela.json")
}

func loadWindowState(path string) (windowState, bool) {
	var st windowState
	if path == "" {
		return st, false
	}
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &st) != nil {
		return st, false
	}
	return st, st.Width > 0 && st.Height > 0
}

func saveWindowState(path string, st windowState) {
	if path == "" || st.Width <= 0 || st.Height <= 0 {
		return
	}
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	tmp := path + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, path)
	}
}

// fitWindowState devolve onde a janela deve abrir: o tamanho guardado, mas
// nunca menor que o mínimo nem maior que a área da tela, e só numa posição em
// que boa parte da barra de título fique visível em alguma tela (um monitor
// que foi desligado não pode esconder a janela). ok=false: usar o padrão.
func fitWindowState(st windowState, screens []application.Rect) (windowState, bool) {
	if st.Width <= 0 || st.Height <= 0 || len(screens) == 0 {
		return st, false
	}
	st.Width = max(st.Width, winMinWidth)
	st.Height = max(st.Height, winMinHeight)
	for _, s := range screens {
		// faixa da barra de título: 40 px de altura
		ix := min(st.X+st.Width, s.X+s.Width) - max(st.X, s.X)
		iy := min(st.Y+40, s.Y+s.Height) - max(st.Y, s.Y)
		if ix >= 200 && iy >= 20 {
			st.Width = min(st.Width, max(s.Width, winMinWidth))
			st.Height = min(st.Height, max(s.Height, winMinHeight))
			return st, true
		}
	}
	return st, false
}

// rememberWindow devolve a janela à posição da última vez e guarda o tamanho
// e a posição quando ela é fechada. Enquanto estiver maximizada, vale o último
// tamanho normal (é para ele que a janela volta ao sair do maximizado).
func rememberWindow(app *application.App, w *application.WebviewWindow, path string) {
	var mu sync.Mutex
	saved, has := loadWindowState(path)
	normal := saved

	track := func(*application.WindowEvent) {
		if w.IsMinimised() || w.IsMaximised() || w.IsFullscreen() {
			return
		}
		b := w.Bounds()
		mu.Lock()
		normal = windowState{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
		mu.Unlock()
	}
	w.OnWindowEvent(events.Common.WindowDidMove, track)
	w.OnWindowEvent(events.Common.WindowDidResize, track)

	w.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		track(nil)
		mu.Lock()
		st := normal
		mu.Unlock()
		st.Maximised = w.IsMaximised()
		saveWindowState(path, st)
	})

	if !has {
		return
	}
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		var areas []application.Rect
		for _, s := range app.Screen.GetAll() {
			areas = append(areas, s.WorkArea)
		}
		st, ok := fitWindowState(saved, areas)
		if !ok {
			return
		}
		mu.Lock()
		normal = windowState{X: st.X, Y: st.Y, Width: st.Width, Height: st.Height}
		mu.Unlock()
		w.SetBounds(application.Rect{X: st.X, Y: st.Y, Width: st.Width, Height: st.Height})
		if st.Maximised {
			// Maximizar só depois que a janela aparece: antes disso, o Windows
			// esquece o tamanho normal e, ao sair do maximizado, a janela
			// voltaria ao tamanho padrão.
			var once sync.Once
			var off func()
			off = w.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
				once.Do(func() {
					go func() {
						if off != nil {
							off()
						}
						w.SetBounds(application.Rect{X: st.X, Y: st.Y, Width: st.Width, Height: st.Height})
						w.Maximise()
					}()
				})
			})
		}
	})
}

// bringToFront traz a janela para a frente quando o usuário tenta abrir o
// Raio-X de novo (ele só roda uma vez por vez).
func bringToFront(w *application.WebviewWindow) {
	if w.IsMinimised() {
		w.UnMinimise()
	}
	w.Show()
	w.Focus()
}
