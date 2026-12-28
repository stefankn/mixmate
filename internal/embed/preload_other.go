//go:build !windows

package embed

func preload(string) error { return nil }
