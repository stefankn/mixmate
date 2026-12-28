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
	"strings"
)

// Asset is a file to download.
type Asset struct {
	URL, SHA256 string
	Member      string // file to take from the archive; empty if not an archive
	Dest        string
	Also        map[string]string // more files from the archive, with their destinations
	Program     bool              // make it executable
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
	for member, dest := range a.Also {
		more, err := extract(data, path.Ext(a.URL), member)
		if err != nil {
			return err
		}
		if err := write(dest, more, 0o644); err != nil {
			return err
		}
	}
	if a.Member != "" {
		if data, err = extract(data, path.Ext(a.URL), a.Member); err != nil {
			return err
		}
	}
	mode := os.FileMode(0o644)
	if a.Program {
		mode = 0o755
	}
	return write(a.Dest, data, mode)
}

func write(dest string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	fmt.Println("downloaded:", dest)
	return os.WriteFile(dest, data, mode)
}

// Present reports whether all files of a are there. It does not compare them.
func Present(a Asset) bool {
	for _, dest := range a.Also {
		if _, err := os.Stat(dest); err != nil {
			return false
		}
	}
	_, err := os.Stat(a.Dest)
	return err == nil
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
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == member && !strings.Contains(h.Name, ".dSYM/") {
			return io.ReadAll(tr)
		}
	}
}
