package main

import (
	"os/exec"
	"syscall"
)

// Explorer needs its own quoting, and reports failure even when it works.
func reveal(path string) error {
	cmd := exec.Command("explorer")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer /select,"` + path + `"`}
	return cmd.Start()
}
