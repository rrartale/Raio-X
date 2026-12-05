package main

import (
	"embed"
	"log"
	"os"

	"raiox/internal/core"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// version é a versão publicada. O build-windows.ps1 -Version troca este valor
// (-ldflags -X) para gerar uma versão candidata sem mexer no código.
var version = "3.0.14"

// Preenchidos pelo build-windows.ps1 (-ldflags -X) com o commit do Git.
var (
	gitCommit     string
	gitCommitTime string
	gitDirty      string
)

// A interface (React + Ant Design, gerada pelo Vite em frontend/dist) fica
// embutida no executável.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Depois de uma atualização, a versão nova espera a anterior fechar antes
	// de abrir (o Raio-X só abre uma vez).
	core.WaitForPrevious(os.Args[1:])
	// Instalado pelo instalador e atualizado pelo Sobre: a versão em
	// Configurações › Aplicativos acompanha a do executável.
	if exe, err := os.Executable(); err == nil {
		core.SyncInstalledVersion(exe, version)
	}
	var win *application.WebviewWindow
	app := application.New(application.Options{
		Name:        "Raio-X do Disco",
		Description: "Espaço em disco, programas instalados e limpeza segura",
		// Abrir o Raio-X de novo só traz para a frente a janela que já está
		// aberta: duas cópias poderiam mexer nos mesmos arquivos ao mesmo tempo.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.rrartale.raiox-do-disco",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if win != nil {
					bringToFront(win)
				}
			},
		},
		Services: []application.Service{
			application.NewService(NewApp()),
		},
		Assets: application.AssetOptions{
			Handler: compressedAssets(assets, "frontend/dist"),
		},
	})

	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Raio-X do Disco",
		Width:            winWidth,
		Height:           winHeight,
		MinWidth:         winMinWidth,
		MinHeight:        winMinHeight,
		BackgroundColour: application.NewRGB(20, 22, 28),
		URL:              "/",
	})
	rememberWindow(app, win, windowStateFile())

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
