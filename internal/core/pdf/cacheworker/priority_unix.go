//go:build darwin || linux

package cacheworker

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func lowerPriority() {
	_ = unix.Setpriority(unix.PRIO_PROCESS, 0, 10)
}
