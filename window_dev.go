//go:build tango_dev

package main

import (
	"os"
	"strconv"
	"strings"

	"gooffice/internal/shell"
	"gooffice/internal/theme"
	"gooffice/internal/workspace"
)

func startupSize() (int, int) {
	width, height, ok := strings.Cut(os.Getenv("GOOFFICE_WINDOW_SIZE"), "x")
	if ok {
		w, wErr := strconv.Atoi(width)
		h, hErr := strconv.Atoi(height)
		if wErr == nil && hErr == nil && w >= theme.MinWindowWidth && h >= theme.MinWindowHeight {
			return w, h
		}
	}
	return startupDefaultSize()
}

// The parity fixtures provide recents with reference timestamps. Open only
// their tabs so the regular startup path cannot replace those timestamps.
func openStartupPaths(ws *workspace.Workspace, s *shell.Shell, paths []string) {
	if os.Getenv("GOOFFICE_PARITY_FIXTURE") == "1" {
		for _, path := range paths {
			_, _ = ws.Open(path)
		}
		return
	}
	s.OpenPaths(paths)
}
