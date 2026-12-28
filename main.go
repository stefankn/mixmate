// Mixmate shows which tracks in a music folder fit together in a megamix.
package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	model "github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/library"
)

//go:embed all:frontend
var frontend embed.FS

func main() {
	// tools/package uses this to try a finished package.
	if len(os.Args) == 2 && os.Args[1] == "-check" {
		if err := check(); err != nil {
			log.Fatal(err)
		}
		return
	}
	pages, err := fs.Sub(frontend, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	app := &App{analyzer: loadAnalyzer, reveal: reveal}
	err = wails.Run(&options.App{
		Title:       "Mixmate",
		Width:       1100,
		Height:      760,
		MinWidth:    640,
		MinHeight:   480,
		AssetServer: &assetserver.Options{Assets: pages, Handler: http.HandlerFunc(app.serveAudio)},
		OnStartup: func(ctx context.Context) {
			app.emit = func() { runtime.EventsEmit(ctx, "changed") }
			app.pick = func(title string) (string, error) {
				return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: title})
			}
			folder, err := os.UserConfigDir()
			if err != nil {
				folder = "."
			}
			app.open(filepath.Join(folder, "Mixmate", "library.db"))
		},
		OnShutdown: func(context.Context) { app.close() },
		Bind:       []any{app},
		// A preview starts after its file has loaded, which no longer counts as
		// a response to the click.
		Mac: &mac.Options{Preferences: &mac.Preferences{EnableAutoplayWithoutUserAction: mac.Enabled}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// check runs the model on silence, without opening a window.
func check() error {
	loaded, err := loadModel()
	if err != nil {
		return err
	}
	defer loaded.Close()
	patches, err := loaded.Patches(make([]float32, 3*16000))
	if err != nil {
		return err
	}
	fmt.Printf("the model works: %d patches\n", len(patches))
	return nil
}

// loadAnalyzer opens the model, which takes a moment, so it only happens when
// there is something to analyse.
func loadAnalyzer() (library.Analyzer, error) {
	loaded, err := loadModel()
	if err != nil {
		return nil, err
	}
	return library.WithModel(loaded), nil
}

func loadModel() (*model.Model, error) {
	assets, err := packedAssets()
	if err != nil {
		return nil, err
	}
	if assets == "" {
		assets = assetsFolder()
	}
	return model.Load(filepath.Join(assets, filepath.FromSlash(model.RuntimeFile())),
		filepath.Join(assets, "models", model.ModelName+".onnx"))
}

// assetsFolder finds the model and ONNX Runtime. A packaged Mac app has them in
// its Resources; during development they are in the project folder, above the
// built app.
func assetsFolder() string {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(dir, "..", "Resources", "assets"))
		for range 7 {
			candidates = append(candidates, filepath.Join(dir, "assets"))
			dir = filepath.Dir(dir)
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "models", model.ModelName+".onnx")); err == nil {
			return c
		}
	}
	if abs, err := filepath.Abs("assets"); err == nil {
		return abs
	}
	return "assets"
}
