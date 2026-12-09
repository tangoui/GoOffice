//go:build !windows && !darwin && !linux

package cacheworker

import "os/exec"

func configure(*exec.Cmd) {}
func lowerPriority()      {}
