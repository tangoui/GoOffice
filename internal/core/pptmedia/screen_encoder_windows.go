package pptmedia

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureScreenEncoder(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
