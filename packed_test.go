package main

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestUnpack(t *testing.T) {
	parent := t.TempDir()
	files := fstest.MapFS{"assets/a.dll": {Data: []byte("library")}, "assets/models/m": {Data: []byte("model")}}
	folder, err := unpack(files, parent)
	if err != nil {
		t.Fatal(err)
	}
	library := filepath.Join(folder, "assets", "a.dll")
	if err := os.WriteFile(library, []byte("lib"), 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := unpack(files, parent)
	if err != nil || again != folder {
		t.Fatalf("second time: %s, %v; want %s", again, err, folder)
	}
	if data, _ := os.ReadFile(library); string(data) != "library" {
		t.Errorf("a damaged file was kept: %q", data)
	}
	files["assets/a.dll"] = &fstest.MapFile{Data: []byte("newer library")}
	if newer, err := unpack(files, parent); err != nil || newer == folder {
		t.Errorf("a new version must get its own folder: %s, %v", newer, err)
	}
}
