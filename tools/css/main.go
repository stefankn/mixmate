// Command css builds frontend/style.css from styles/app.css with Tailwind CSS
// and DaisyUI, which it downloads into assets/css the first time. It needs no
// npm: Tailwind is a standalone program and DaisyUI one file.
//
// Run it with: go run ./tools/css
package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/stefankn/mixmate/tools/download"
)

const tailwindRelease = "https://github.com/tailwindlabs/tailwindcss/releases/download/v4.3.5/"

var tailwind = map[string]download.Asset{
	"darwin/arm64": {
		URL:    tailwindRelease + "tailwindcss-macos-arm64",
		SHA256: "f3f4f5d1727e2b693b8f1c9a1492b5dd87008c86ea286bee1589cb458e6235fc",
		Dest:   "assets/css/tailwindcss", Program: true,
	},
	"windows/amd64": {
		URL:    tailwindRelease + "tailwindcss-windows-x64.exe",
		SHA256: "2803583268c53f4713e89943e211081fddb186c0a4a7d07b5c342c6ae853ec95",
		Dest:   "assets/css/tailwindcss.exe", Program: true,
	},
}

var daisyUI = download.Asset{
	URL:    "https://github.com/saadeghi/daisyui/releases/download/v5.8.3/daisyui.mjs",
	SHA256: "b1e758e7a719ca213ec51b2ebcc58678dd5b79a845b2853cb8a7426b53680762",
	Dest:   "assets/css/daisyui.mjs",
}

func main() {
	log.SetFlags(0)
	if err := toProjectRoot(); err != nil {
		log.Fatal(err)
	}
	program, ok := tailwind[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		log.Fatalf("no Tailwind CSS configured for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	for _, a := range []download.Asset{program, daisyUI} {
		if err := download.Fetch(a); err != nil {
			log.Fatalf("%s: %v", a.Dest, err)
		}
	}
	path, err := filepath.Abs(program.Dest)
	if err != nil {
		log.Fatal(err)
	}
	cmd := exec.Command(path, "--input", "styles/app.css", "--output", "frontend/style.css", "--minify")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatal("Tailwind CSS: ", err)
	}
}

// toProjectRoot goes up to the folder with go.mod, because Wails runs this from
// frontend/.
func toProjectRoot() error {
	for {
		if _, err := os.Stat("go.mod"); err == nil {
			return nil
		}
		before, err := os.Getwd()
		if err != nil {
			return err
		}
		if err := os.Chdir(".."); err != nil {
			return err
		}
		if after, err := os.Getwd(); err != nil || after == before {
			return errors.New("run this inside the Mixmate project")
		}
	}
}
