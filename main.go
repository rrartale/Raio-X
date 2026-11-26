package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const version = "2.0.0"

// A interface (React + Ant Design, gerada pelo Vite em frontend/dist) fica
// embutida no executável.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := application.New(application.Options{
		Name:        "Raio-X do Disco",
		Description: "Espaço em disco, programas instalados e limpeza segura",
		Services: []application.Service{
			application.NewService(NewApp()),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Raio-X do Disco",
		Width:            1360,
		Height:           880,
		MinWidth:         1080,
		MinHeight:        700,
		BackgroundColour: application.NewRGB(20, 22, 28),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
