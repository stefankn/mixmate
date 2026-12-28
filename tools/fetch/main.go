// Command fetch downloads the model and ONNX Runtime for this computer into
// assets/. Run it from the project root: go run ./tools/fetch
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
)

// The runtime version must match the C headers in onnxruntime_go: v1.38.1 of
// the wrapper uses 1.31.0. Change both together.
const ortRelease = "https://github.com/microsoft/onnxruntime/releases/download/v1.31.0/"

type asset struct {
	url, sha256 string
	member      string // file to take from the archive; empty if not an archive
	dest        string
}

var model = asset{
	url:    "https://essentia.upf.edu/models/feature-extractors/discogs-effnet/discogs-effnet-bsdynamic-1.onnx",
	sha256: "a280825b334797cf677939db8cd5762c0392aedd0ca6415dbc1cd083f045e43c",
	dest:   "assets/models/discogs-effnet-bsdynamic-1.onnx",
}

var runtimes = map[string]asset{
	"darwin/arm64": {
		url:    ortRelease + "onnxruntime-osx-arm64-1.31.0.tgz",
		sha256: "1031b36dd3bdaa8d976a6130d9cf2a05e9be320b93ae804f8427b91dc3432afc",
		member: "libonnxruntime.1.31.0.dylib",
		dest:   "assets/onnxruntime/darwin-arm64/libonnxruntime.dylib",
	},
	"windows/amd64": {
		url:    ortRelease + "onnxruntime-win-x64-1.31.0.zip",
		sha256: "3958d8a44984160692c1b4ffd0de3cb48f8c39f9d34bb31e433db06e30b82195",
		member: "onnxruntime.dll",
		dest:   "assets/onnxruntime/windows-amd64/onnxruntime.dll",
	},
}

func main() {
	log.SetFlags(0)
	platform := runtime.GOOS + "/" + runtime.GOARCH
	ort, ok := runtimes[platform]
	if !ok {
		log.Fatalf("no ONNX Runtime configured for %s", platform)
	}
	for _, a := range []asset{model, ort} {
		if err := fetch(a); err != nil {
			log.Fatalf("%s: %v", a.dest, err)
		}
	}
}

func fetch(a asset) error {
	if a.member == "" {
		if old, err := os.ReadFile(a.dest); err == nil && checksum(old) == a.sha256 {
			fmt.Println("up to date:", a.dest)
			return nil
		}
	}
	resp, err := http.Get(a.url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if got := checksum(data); got != a.sha256 {
		return fmt.Errorf("checksum is %s, expected %s", got, a.sha256)
	}
	if a.member != "" {
		if data, err = extract(data, path.Ext(a.url), a.member); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(a.dest), 0o755); err != nil {
		return err
	}
	fmt.Println("downloaded:", a.dest)
	return os.WriteFile(a.dest, data, 0o644)
}

func checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// extract returns the regular file called member, in whichever folder it is.
func extract(archive []byte, ext, member string) ([]byte, error) {
	if ext == ".zip" {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if path.Base(f.Name) != member {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			return io.ReadAll(r)
		}
		return nil, fmt.Errorf("%s not found in archive", member)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("%s not found in archive", member)
		}
		if err != nil {
			return nil, err
		}
		// The debug symbols folder holds a file with the same name.
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == member && path.Base(path.Dir(h.Name)) == "lib" {
			return io.ReadAll(tr)
		}
	}
}
