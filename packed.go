package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
)

// unpack writes files to a folder inside parent and returns that folder. Its
// name depends on the contents, so a new version of Mixmate never has to replace
// a library that an old one is using. Files that are already right are kept.
func unpack(files fs.FS, parent string) (string, error) {
	contents := map[string][]byte{}
	sum := sha256.New()
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(files, name)
		contents[name] = data
		sum.Write([]byte(name))
		sum.Write(data)
		return err
	})
	if err != nil {
		return "", err
	}
	folder := filepath.Join(parent, "runtime-"+hex.EncodeToString(sum.Sum(nil))[:12])
	for name, data := range contents {
		path := filepath.Join(folder, filepath.FromSlash(name))
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		// Rename at the end, so a half-written file never gets the real name.
		if err := os.WriteFile(path+".tmp", data, 0o644); err != nil {
			return "", err
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			return "", err
		}
	}
	return folder, nil
}
