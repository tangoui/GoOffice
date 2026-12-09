//go:build !darwin

package capture

import (
	"context"
	"errors"
	"image"

	"github.com/kbinani/screenshot"
)

func Desktop(ctx context.Context) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bounds := screenshot.GetDisplayBounds(0)
	if bounds.Empty() || int64(bounds.Dx())*int64(bounds.Dy()) > 50_000_000 {
		return nil, errors.New("capture: primary display is unavailable")
	}
	return screenshot.CaptureRect(bounds)
}
