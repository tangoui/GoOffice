package capture

import (
	"context"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
)

func Desktop(ctx context.Context) (image.Image, error) {
	dir, err := os.MkdirTemp("", "gooffice-capture-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "screen.png")
	if err := exec.CommandContext(ctx, "/usr/sbin/screencapture", "-x", "-m", "-t", "png", path).Run(); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}
