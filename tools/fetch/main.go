// Command fetch downloads the models and ONNX Runtime for this computer into
// assets/. Run it from the project root: go run ./tools/fetch
package main

import (
	"flag"
	"log"
	"runtime"

	"github.com/stefankn/mixmate/tools/download"
)

// The runtime version must match the C headers in onnxruntime_go: v1.38.1 of
// the wrapper uses 1.31.0. Change both together.
const ortRelease = "https://github.com/microsoft/onnxruntime/releases/download/v1.31.0/"

var model = download.Asset{
	URL:    "https://essentia.upf.edu/models/feature-extractors/discogs-effnet/discogs-effnet-bsdynamic-1.onnx",
	SHA256: "a280825b334797cf677939db8cd5762c0392aedd0ca6415dbc1cd083f045e43c",
	Dest:   "assets/models/discogs-effnet-bsdynamic-1.onnx",
}

// voice recognises vocals in the output of model.
var voice = download.Asset{
	URL:    "https://essentia.upf.edu/models/classification-heads/voice_instrumental/voice_instrumental-discogs-effnet-1.onnx",
	SHA256: "20155e4c439714b0c45c08644b73c8e12d9dccb173bd4ab9934bf1e5aee837ca",
	Dest:   "assets/models/voice_instrumental-discogs-effnet-1.onnx",
}

var runtimes = map[string]download.Asset{
	"darwin/arm64": {
		URL:    ortRelease + "onnxruntime-osx-arm64-1.31.0.tgz",
		SHA256: "1031b36dd3bdaa8d976a6130d9cf2a05e9be320b93ae804f8427b91dc3432afc",
		Member: "libonnxruntime.1.31.0.dylib",
		Dest:   "assets/onnxruntime/darwin-arm64/libonnxruntime.dylib",
		Also:   licenses("assets/onnxruntime/darwin-arm64/"),
	},
	"windows/amd64": {
		URL:    ortRelease + "onnxruntime-win-x64-1.31.0.zip",
		SHA256: "3958d8a44984160692c1b4ffd0de3cb48f8c39f9d34bb31e433db06e30b82195",
		Member: "onnxruntime.dll",
		Dest:   "assets/onnxruntime/windows-amd64/onnxruntime.dll",
		Also:   licenses("assets/onnxruntime/windows-amd64/"),
	},
}

// licenses must be passed on with ONNX Runtime; see tools/package.
func licenses(folder string) map[string]string {
	return map[string]string{"LICENSE": folder + "LICENSE", "ThirdPartyNotices.txt": folder + "ThirdPartyNotices.txt"}
}

func main() {
	log.SetFlags(0)
	missing := flag.Bool("missing", false, "only download files that are not there yet")
	flag.Parse()
	platform := runtime.GOOS + "/" + runtime.GOARCH
	ort, ok := runtimes[platform]
	if !ok {
		log.Fatalf("no ONNX Runtime configured for %s", platform)
	}
	for _, a := range []download.Asset{model, voice, ort} {
		if *missing && download.Present(a) {
			continue
		}
		if err := download.Fetch(a); err != nil {
			log.Fatalf("%s: %v", a.Dest, err)
		}
	}
}
