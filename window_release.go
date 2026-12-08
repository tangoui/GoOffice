//go:build !tango_dev

package main

import (
	"gooffice/internal/shell"
	"gooffice/internal/workspace"
)

func startupSize() (int, int) {
	return startupDefaultSize()
}

func openStartupPaths(_ *workspace.Workspace, s *shell.Shell, paths []string) {
	s.OpenPaths(paths)
}
