//go:build windows || darwin

package main

import (
	"context"
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend
var assets embed.FS

func main() {
	a := NewApp()
	err := wails.Run(&options.App{
		Title:            "Coop Pokémon X/Y",
		Width:            760,
		Height:           720,
		MinWidth:         640,
		MinHeight:        560,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 238, G: 242, B: 246, A: 255},
		OnStartup: func(ctx context.Context) {
			a.ctx = ctx
			a.emit = func(ev string, data ...any) { wr.EventsEmit(ctx, ev, data...) }
			a.setClip = func(s string) error { return wr.ClipboardSetText(ctx, s) }
			a.pickFile = func() (string, error) {
				return wr.OpenFileDialog(ctx, wr.OpenDialogOptions{
					Title:   "Votre Pokémon X ou Y (le fichier ouvert dans Azahar)",
					Filters: []wr.FileFilter{{DisplayName: "Jeu 3DS (*.3ds, *.cci, *.cxi)", Pattern: "*.3ds;*.cci;*.cxi"}},
				})
			}
			runFiles := []wr.FileFilter{{DisplayName: "Soul Link (*.json)", Pattern: "*.json"}}
			a.saveRun = func(name string) (string, error) {
				return wr.SaveFileDialog(ctx, wr.SaveDialogOptions{Title: "Enregistrer le Soul Link", DefaultFilename: name, Filters: runFiles})
			}
			a.pickRun = func() (string, error) {
				return wr.OpenFileDialog(ctx, wr.OpenDialogOptions{Title: "Soul Link à reprendre", Filters: runFiles})
			}
		},
		OnShutdown: func(context.Context) { a.Arreter() },
		Bind:       []any{a},
	})
	if err != nil {
		log.Fatal(err)
	}
}
