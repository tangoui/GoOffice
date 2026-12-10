//go:build !tango_dev

package main

import (
	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/shell"
)

func configureStartupCapture(_ *tango.Surface, _ *ui.Runner) {}

func startupSize() (int, int) {
	return startupDefaultSize()
}

func openStartupPaths(_ *workspace.Workspace, s *shell.Shell, paths []string) {
	s.OpenPaths(paths)
}
