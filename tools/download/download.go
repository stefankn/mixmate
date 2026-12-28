// Package download fetches files with a known checksum for the project's tools.
package download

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
	"net/http"
	"os"
	"path"
	"path/filepath"
)

// Asset is a file to download.
type Asset struct {
	URL, SHA256 string
	Member      string // file to take from the archive; empty if not an archive
	Dest        string
	Program     bool // make it executable
}

// Fetch downloads a, unless Dest already has the right contents.
func Fetch(a Asset) error {
	if a.Member == "" {
		if old, err := os.ReadFile(a.Dest); err == nil && checksum(old) == a.SHA256 {
			return nil
		}
	}
	resp, err := http.Get(a.URL)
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
	if got := checksum(data); got != a.SHA256 {
		return fmt.Errorf("checksum is %s, expected %s", got, a.SHA256)
	}
	if a.Member != "" {
		if data, err = extract(data, path.Ext(a.URL), a.Member); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(a.Dest), 0o755); err != nil {
		return err
	}
	fmt.Println("downloaded:", a.Dest)
	mode := os.FileMode(0o644)
	if a.Program {
		mode = 0o755
	}
	return os.WriteFile(a.Dest, data, mode)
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
