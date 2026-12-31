// Mixmate shows which tracks in a music folder fit together in a megamix.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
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
	"github.com/stefankn/mixmate/internal/update"
)

//go:embed all:frontend
var frontend embed.FS

//go:embed wails.json
var settings []byte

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
	app := &App{analyzer: loadAnalyzer, reveal: reveal, about: about()}
	folder, err := os.UserConfigDir()
	if err != nil {
		folder = "."
	}
	database := filepath.Join(folder, "Mixmate", "library.db")
	window, state := readWindow(database), options.Normal
	if window.Maximised {
		state = options.Maximised
	}
	watching, stopWatching := context.WithCancel(context.Background())
	defer stopWatching()
	err = wails.Run(&options.App{
		Title:     "Mixmate",
		Width:     window.Width,
		Height:    window.Height,
		MinWidth:  leastWidth,
		MinHeight: leastHeight,

		WindowStartState: state,

		AssetServer: &assetserver.Options{Assets: pages, Handler: http.HandlerFunc(app.serveAudio)},
		OnStartup: func(ctx context.Context) {
			restoreWindow(ctx, window)
			app.emit = func() { runtime.EventsEmit(ctx, "changed") }
			app.pick = func(title string) (string, error) {
				return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: title})
			}
			app.open(database)
			go app.watchUpdates(watching, func(ctx context.Context) (update.Release, error) {
				return update.Latest(ctx, update.API, app.about.Version)
			}, updateInterval)
		},
		OnBeforeClose: func(ctx context.Context) (prevent bool) {
			app.saveWindow(ctx)
			return false
		},
		OnShutdown: func(context.Context) {
			stopWatching()
			app.close()
		},
		Bind: []any{app},
		// A preview starts after its file has loaded, which no longer counts as
		// a response to the click.
		Mac: &mac.Options{Preferences: &mac.Preferences{EnableAutoplayWithoutUserAction: mac.Enabled}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// about reads the version that tools/package put in wails.json, and the licences
// that it put next to the model.
func about() About {
	var app struct {
		Info struct{ ProductVersion string }
	}
	if err := json.Unmarshal(settings, &app); err != nil {
		log.Print(err)
	}
	a := About{Version: app.Info.ProductVersion}
	if a.Version == "0.0.0" {
		a.Version = ""
	}
	if assets, err := findAssets(); err == nil {
		text, _ := os.ReadFile(filepath.Join(assets, "licenses.txt")) // not there during development
		a.Licenses = string(text)
	}
	return a
}

// check looks for the licences and runs the models on silence, without opening a
// window.
func check() error {
	if about().Licenses == "" {
		return errors.New("the licences are missing")
	}
	loaded, voice, err := loadModels()
	if err != nil {
		return err
	}
	defer loaded.Close()
	defer voice.Close()
	patches, err := loaded.Patches(make([]float32, 3*16000))
	if err != nil {
		return err
	}
	if _, err := voice.Vocals(patches); err != nil {
		return err
	}
	fmt.Printf("the models work: %d patches\n", len(patches))
	return nil
}

// loadAnalyzer opens the models, which takes a moment, so it only happens when
// there is something to analyse.
func loadAnalyzer() (library.Analyzer, error) {
	loaded, voice, err := loadModels()
	if err != nil {
		return nil, err
	}
	return library.WithModel(loaded, voice), nil
}

func loadModels() (*model.Model, *model.Voice, error) {
	assets, err := findAssets()
	if err != nil {
		return nil, nil, err
	}
	return model.LoadBoth(assets)
}

func findAssets() (string, error) {
	assets, err := packedAssets()
	if err == nil && assets == "" {
		assets = assetsFolder()
	}
	return assets, err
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
