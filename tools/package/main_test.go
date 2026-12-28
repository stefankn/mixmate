package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUnzip(t *testing.T) {
	var packed bytes.Buffer
	w := zip.NewWriter(&packed)
	part, err := w.Create("Mixmate.exe")
	if err != nil {
		t.Fatal(err)
	}
	part.Write([]byte("program"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "test.zip")
	if err := os.WriteFile(archive, packed.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := unzip(archive, folder); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(folder, "Mixmate.exe"))
	if err != nil || string(got) != "program" {
		t.Fatalf("got %q, %v", got, err)
	}
}
