//go:build packaged

package main

import (
	"embed"
	"os"
	"path/filepath"
)

// The Windows app is a single file, so the models, libraries and licences are inside it.
// tools/package puts them in place and sets the build tag.
//
//go:embed assets/licenses.txt assets/models/discogs-effnet-bsdynamic-1.onnx assets/models/voice_instrumental-discogs-effnet-1.onnx assets/onnxruntime/windows-amd64/*.dll
var packed embed.FS

// packedAssets writes the packed files to the user's local app data.
func packedAssets() (string, error) {
	parent, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	folder, err := unpack(packed, filepath.Join(parent, "Mixmate"))
	return filepath.Join(folder, "assets"), err
}
