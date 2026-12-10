package cacheworker

import (
	"context"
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

func Start(ctx context.Context, dir string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, executable, Argument, dir)
	configure(cmd)
	return cmd.Run()
}
