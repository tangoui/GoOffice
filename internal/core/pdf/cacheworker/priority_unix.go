//go:build darwin || linux

package cacheworker

import (
	"os/exec"

	"golang.org/x/sys/unix"
)

func configure(*exec.Cmd) {}

func lowerPriority() {
	_ = unix.Setpriority(unix.PRIO_PROCESS, 0, 10)
}
