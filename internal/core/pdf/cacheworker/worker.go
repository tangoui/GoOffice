package cacheworker

import (
	"os"
	"os/exec"
	"runtime"

	"onepage-office/internal/core/pdf/engine"
)

const Argument = "--onepage-office-warm-pdf-cache"

func Run(dir string) error {
	runtime.GOMAXPROCS(1)
	lowerPriority()
	return engine.WarmCompilationCache(dir)
}

// Start runs the low-priority worker independently of the UI session.
// A normal app exit can leave the worker publishing the cache for relaunch.
func Start(dir string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(executable, Argument, dir)
	configure(cmd)
	return cmd.Run()
}
