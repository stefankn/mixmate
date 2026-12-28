//go:build !windows || !packaged

package main

// packedAssets returns nothing: here the model and ONNX Runtime are separate files.
func packedAssets() (string, error) { return "", nil }
