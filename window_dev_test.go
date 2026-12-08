//go:build tango_dev

package main

import "testing"

func TestDevelopmentScreenshotSize(t *testing.T) {
	t.Setenv("GOOFFICE_WINDOW_SIZE", "1280x800")
	if width, height := startupSize(); width != 1280 || height != 800 {
		t.Errorf("startup size = %dx%d, want 1280x800", width, height)
	}
	t.Setenv("GOOFFICE_WINDOW_SIZE", "1x10")
	if width, height := startupSize(); width != 1400 || height != 900 {
		t.Errorf("invalid size yielded %dx%d instead of the default", width, height)
	}
}
