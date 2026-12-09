//go:build tango_dev

package shell

import (
	"os"

	"gooffice/internal/core/pptmedia"
)

func pptMediaBundle() (pptmedia.Bundle, error) {
	bundle, err := pptmedia.Installed()
	if path := os.Getenv("GOOFFICE_TEST_FFMPEG"); path != "" {
		bundle.FFmpeg = path
	}
	if path := os.Getenv("GOOFFICE_TEST_LIBMPV"); path != "" {
		bundle.LibMPV = path
	}
	return bundle, err
}
