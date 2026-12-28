package embed

import "golang.org/x/sys/windows"

// preload loads ONNX Runtime so that Windows also looks for the Visual C++
// libraries next to it. Not every PC has those, so the packaged app brings them.
func preload(libPath string) error {
	_, err := windows.LoadLibraryEx(libPath, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
	return err
}
