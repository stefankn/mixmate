// Command package builds Mixmate for this computer and puts it in a zip file in
// dist/, together with the models and ONNX Runtime. Run it from the project root:
// go run ./tools/package
//
// The Mac app is signed if MACOS_SIGN_IDENTITY is set, and notarised by Apple if
// MACOS_NOTARY_KEY_FILE, MACOS_NOTARY_KEY_ID and MACOS_NOTARY_ISSUER_ID are too.
package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const (
	model    = "assets/models/discogs-effnet-bsdynamic-1.onnx"
	voice    = "assets/models/voice_instrumental-discogs-effnet-1.onnx"
	macLib   = "assets/onnxruntime/darwin-arm64/libonnxruntime.dylib"
	winLibs  = "assets/onnxruntime/windows-amd64"
	settings = "wails.json"
)

func main() {
	log.SetFlags(0)
	version := flag.String("version", "", "version number, such as 0.1.0; empty for a test package")
	flag.Parse()
	if err := run(*version); err != nil {
		log.Fatal(err)
	}
}

func run(version string) error {
	if err := command("go", "run", "./tools/fetch", "-missing"); err != nil {
		return err
	}
	label := "test"
	if version != "" {
		label = version
		restore, err := setVersion(version)
		if err != nil {
			return err
		}
		defer restore()
	}
	if err := os.MkdirAll("dist", 0o755); err != nil {
		return err
	}
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return packageMac("dist/Mixmate-" + label + "-macos.zip")
	case "windows/amd64":
		return packageWindows("dist/Mixmate-" + label + "-windows.zip")
	}
	return fmt.Errorf("Mixmate is not made for %s/%s", runtime.GOOS, runtime.GOARCH)
}

// setVersion changes the version in wails.json, the only place where Wails
// looks for it, and returns a function that puts the file back.
func setVersion(version string) (restore func(), err error) {
	// Windows refuses to start an app with anything but numbers in its manifest.
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(version) {
		return nil, fmt.Errorf("version %q does not look like 0.1.0", version)
	}
	old, err := os.ReadFile(settings)
	if err != nil {
		return nil, err
	}
	field := regexp.MustCompile(`("productVersion": )"[^"]*"`)
	if !field.Match(old) {
		return nil, errors.New("no productVersion in " + settings)
	}
	changed := field.ReplaceAll(old, []byte(`${1}"`+version+`"`))
	return func() { os.WriteFile(settings, old, 0o644) }, os.WriteFile(settings, changed, 0o644)
}

// build runs the Wails version that is in go.mod.
func build(tags ...string) error {
	wails, err := output("go", "list", "-m", "-f", "{{.Version}}", "github.com/wailsapp/wails/v2")
	if err != nil {
		return err
	}
	args := []string{"run", "github.com/wailsapp/wails/v2/cmd/wails@" + wails, "build", "-skipbindings", "-trimpath"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	return command("go", args...)
}

func packageMac(out string) error {
	const app = "build/bin/Mixmate.app"
	// Start clean, so no file of an earlier package stays behind.
	if err := os.RemoveAll(app); err != nil {
		return err
	}
	if err := build(); err != nil {
		return err
	}
	resources := filepath.Join(app, "Contents", "Resources")
	for _, name := range []string{model, voice, macLib} {
		if err := copyFile(filepath.Join(resources, name), name); err != nil {
			return err
		}
	}
	text, err := licenses("assets/onnxruntime/darwin-arm64")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(resources, "assets", "licenses.txt"), text, 0o644); err != nil {
		return err
	}

	identity := os.Getenv("MACOS_SIGN_IDENTITY")
	sign := []string{"--force", "--sign", "-"} // "-" is no real signature, but Apple Silicon wants one
	if identity != "" {
		sign = []string{"--force", "--timestamp", "--options", "runtime", "--sign", identity}
	}
	// From the inside out: the app's signature covers the library's.
	for _, path := range []string{filepath.Join(resources, macLib), app} {
		if err := command("codesign", append(sign, path)...); err != nil {
			return err
		}
	}
	if err := command("codesign", "--verify", "--deep", "--strict", app); err != nil {
		return err
	}
	if err := zipMac(app, out); err != nil {
		return err
	}
	if key := os.Getenv("MACOS_NOTARY_KEY_FILE"); identity != "" && key != "" {
		// submit also succeeds when Apple refuses the app; stapler then fails.
		if err := command("xcrun", "notarytool", "submit", out, "--wait", "--timeout", "20m", "--key", key,
			"--key-id", os.Getenv("MACOS_NOTARY_KEY_ID"), "--issuer", os.Getenv("MACOS_NOTARY_ISSUER_ID")); err != nil {
			return err
		}
		// Attach Apple's approval, so that the app also opens without internet.
		if err := command("xcrun", "stapler", "staple", app); err != nil {
			return err
		}
		if err := command("spctl", "--assess", "--type", "execute", "--verbose", app); err != nil {
			return err
		}
		if err := zipMac(app, out); err != nil {
			return err
		}
	}
	return check(out, "Mixmate.app/Contents/MacOS/Mixmate")
}

func zipMac(app, out string) error {
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	return command("ditto", "-c", "-k", "--keepParent", app, out)
}

func packageWindows(out string) error {
	if err := copyVisualC(); err != nil {
		return err
	}
	text, err := licenses(winLibs)
	if err != nil {
		return err
	}
	// The build puts this file in the app, for the About window.
	if err := os.WriteFile("assets/licenses.txt", text, 0o644); err != nil {
		return err
	}
	if err := build("packaged"); err != nil {
		return err
	}
	exe, err := os.ReadFile("build/bin/Mixmate.exe")
	if err != nil {
		return err
	}
	var packed bytes.Buffer
	w := zip.NewWriter(&packed)
	for _, f := range []struct {
		name string
		data []byte
	}{{"Mixmate.exe", exe}, {"licenses.txt", text}} {
		part, err := w.Create(f.name)
		if err != nil {
			return err
		}
		if _, err := part.Write(f.data); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	if err := os.WriteFile(out, packed.Bytes(), 0o644); err != nil {
		return err
	}
	return check(out, "Mixmate.exe")
}

// copyVisualC puts the Visual C++ libraries that ONNX Runtime needs next to it.
// Visual Studio has them in a folder that is meant for passing them on.
func copyVisualC() error {
	for _, name := range []string{"msvcp140.dll", "msvcp140_1.dll", "vcruntime140.dll", "vcruntime140_1.dll"} {
		found, err := filepath.Glob(`C:\Program Files*\Microsoft Visual Studio\*\*\VC\Redist\MSVC\*\x64\Microsoft.VC*.CRT\` + name)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return errors.New(name + " not found; install the C++ tools of Visual Studio")
		}
		from := found[len(found)-1] // the paths are sorted, so this is the newest
		fmt.Println("using", from)
		if err := copyFile(filepath.Join(winLibs, name), from); err != nil {
			return err
		}
	}
	return nil
}

// check unpacks the zip file outside the project, where the app can only find
// its own files, and lets the app try its models.
func check(archive, program string) error {
	folder, err := os.MkdirTemp("", "mixmate-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	if runtime.GOOS == "darwin" {
		err = command("ditto", "-x", "-k", archive, folder)
	} else {
		err = unzip(archive, folder)
	}
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(folder, filepath.FromSlash(program)), "-check")
	cmd.Dir = folder
	said, err := cmd.CombinedOutput()
	fmt.Printf("%s", said)
	if err != nil {
		return fmt.Errorf("the packaged app does not work: %w", err)
	}
	info, err := os.Stat(archive)
	if err != nil {
		return err
	}
	fmt.Printf("made %s (%d MB)\n", archive, info.Size()/1_000_000)
	return nil
}

// unzip does without tar, because the one that comes with Git can't read zip files.
func unzip(archive, folder string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	return os.CopyFS(folder, r)
}

const modelLicense = `The models discogs-effnet-bsdynamic-1 and voice_instrumental-discogs-effnet-1 are
by the Music Technology Group of Universitat Pompeu Fabra, Barcelona:
https://essentia.upf.edu/models.html
They are included unchanged, for non-commercial use only. The website gives the
licence as CC BY-NC-SA 4.0 (https://creativecommons.org/licenses/by-nc-sa/4.0/),
the licence file next to the models as CC BY-NC-ND 4.0
(https://creativecommons.org/licenses/by-nc-nd/4.0/).

Alonso-Jiménez, P., Serra, X., & Bogdanov, D. (2022). Music Representation
Learning Based on Editorial Metadata from Discogs. ISMIR 2022.
`

// licenses collects the licences of everything that is in the package.
func licenses(ort string) ([]byte, error) {
	var out bytes.Buffer
	add := func(name string, text []byte) {
		fmt.Fprintf(&out, "%s\n%s\n\n%s\n\n", name, strings.Repeat("=", len(name)),
			strings.TrimSpace(strings.ReplaceAll(string(text), "\r\n", "\n")))
	}
	add("Sound models", []byte(modelLicense))

	// Go itself has the same licence text as its x/sys module.
	sys, err := output("go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/sys")
	if err != nil {
		return nil, err
	}
	for _, f := range [][2]string{
		{"ONNX Runtime", ort + "/LICENSE"},
		{"ONNX Runtime: third-party notices", ort + "/ThirdPartyNotices.txt"},
		{"Lucide icons", "frontend/lucide-license.txt"},
		{"Go", filepath.Join(sys, "LICENSE")},
	} {
		text, err := os.ReadFile(f[1])
		if err != nil {
			return nil, err
		}
		add(f[0], text)
	}
	add("Tailwind CSS and DaisyUI", []byte("Copyright (c) Tailwind Labs, Inc.\nCopyright (c) 2020 Pouya Saadeghi\n\n"+mit))

	modules, err := output("go", "list", "-deps", "-tags", "desktop,production",
		"-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Dir}}{{end}}{{end}}", ".")
	if err != nil {
		return nil, err
	}
	file := regexp.MustCompile(`(?i)^(un)?licen[cs]e|^copying|^notice|^third.party`)
	seen := map[string]bool{}
	for line := range strings.Lines(modules) {
		module, folder, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || seen[module] {
			continue
		}
		seen[module] = true
		entries, err := os.ReadDir(folder)
		if err != nil {
			return nil, err
		}
		found := false
		for _, e := range entries {
			if e.IsDir() || !file.MatchString(e.Name()) {
				continue
			}
			text, err := os.ReadFile(filepath.Join(folder, e.Name()))
			if err != nil {
				return nil, err
			}
			add(module+": "+e.Name(), text)
			found = true
		}
		if !found {
			return nil, errors.New("no licence found for " + module)
		}
	}
	return out.Bytes(), nil
}

const mit = `Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
the Software, and to permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.`

func copyFile(to, from string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func command(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func output(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return strings.TrimSpace(string(out)), nil
}
