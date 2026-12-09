package cacheworker

import (
	"context"
	"os"
	"os/exec"
	"runtime"

	"gooffice/internal/core/pdf/engine"
)

const Argument = "--gooffice-warm-pdf-cache"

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
