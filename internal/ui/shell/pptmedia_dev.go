//go:build tango_dev

package shell

import (
	"os"
	"strconv"
	"strings"

	"onepage-office/internal/core/pptmedia"
)

func pptBackgroundShow() (width, height int, background bool) {
	background = os.Getenv("TANGO_LAUNCH_BACKGROUND") == "1"
	w, h, _ := strings.Cut(os.Getenv("ONEPAGE_WINDOW_SIZE"), "x")
	width, _ = strconv.Atoi(w)
	height, _ = strconv.Atoi(h)
	return
}

func pptMediaBundle() (pptmedia.Bundle, error) {
	bundle, err := pptmedia.Installed()
	if path := os.Getenv("ONEPAGE_TEST_FFMPEG"); path != "" {
		bundle.FFmpeg = path
	}
	if path := os.Getenv("ONEPAGE_TEST_LIBMPV"); path != "" {
		bundle.LibMPV = path
	}
	return bundle, err
}
