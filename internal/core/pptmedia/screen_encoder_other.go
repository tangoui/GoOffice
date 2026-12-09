//go:build !windows

package pptmedia

import "os/exec"

func configureScreenEncoder(*exec.Cmd) {}
