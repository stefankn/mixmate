// Command logo makes the app icons for macOS and Windows from
// frontend/logo.svg. Run it from the project root after changing the logo:
// go run ./tools/logo
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

const (
	source = "frontend/logo.svg"
	// Wails turns this into the icon of the Mac app.
	macIcon = "build/appicon.png"
	// Without this file Wails would use the Mac icon, which has a wide margin.
	windowsIcon = "build/windows/icon.ico"
)

func main() {
	log.SetFlags(0)
	// Mac icons fill 824 of 1024 pixels, so they look as large as their neighbours.
	if err := write(macIcon, draw(1024, 100)); err != nil {
		log.Fatal(err)
	}
	var pictures [][]byte
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	for _, size := range sizes {
		pictures = append(pictures, draw(size, 0))
	}
	if err := write(windowsIcon, ico(sizes, pictures)); err != nil {
		log.Fatal(err)
	}
}

// draw returns the logo as a square PNG with a transparent margin.
func draw(size, margin int) []byte {
	logo, err := oksvg.ReadIcon(source, oksvg.StrictErrorMode)
	if err != nil {
		log.Fatal(err)
	}
	picture := image.NewRGBA(image.Rect(0, 0, size, size))
	inside := float64(size - 2*margin)
	logo.SetTarget(float64(margin), float64(margin), inside, inside)
	scanner := rasterx.NewScannerGV(size, size, picture, picture.Bounds())
	logo.Draw(rasterx.NewDasher(size, size, scanner), 1)
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		log.Fatal(err)
	}
	return out.Bytes()
}

// ico packs PNG pictures into a Windows icon.
func ico(sizes []int, pictures [][]byte) []byte {
	const header, entry = 6, 16
	var out bytes.Buffer
	put := func(v any) { binary.Write(&out, binary.LittleEndian, v) }
	put([]uint16{0, 1, uint16(len(sizes))}) // reserved, icon, number of pictures
	offset := header + entry*len(sizes)
	for i, size := range sizes {
		side := uint8(size) // 256 becomes 0, which is how the format writes it
		put([]uint8{side, side, 0, 0})
		put([]uint16{1, 32}) // colour planes, bits per pixel
		put([]uint32{uint32(len(pictures[i])), uint32(offset)})
		offset += len(pictures[i])
	}
	for _, p := range pictures {
		out.Write(p)
	}
	return out.Bytes()
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
