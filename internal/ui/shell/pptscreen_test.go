package shell

import (
	"context"
	"errors"
	"testing"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/screencap"
)

func TestScreenRecordingRetriesAfterMinimizing(t *testing.T) {
	var calls int
	minimized := false
	record := func(_ context.Context, opts screencap.Options, _ func(screencap.Frame) error) error {
		calls++
		if calls == 1 && opts.ExcludeOwnWindows && !minimized {
			return screencap.ErrUnsupported
		}
		if calls == 2 && !opts.ExcludeOwnWindows && minimized && opts.DisplayID == "right" && opts.IncludeCursor {
			return nil
		}
		return errors.New("unexpected capture attempt")
	}
	err := recordWithWindowExclusion(t.Context(), record, screencap.Options{
		DisplayID: "right", IncludeCursor: true, ExcludeOwnWindows: true,
	}, func(context.Context) error { minimized = true; return nil }, func(screencap.Frame) error { return nil })
	if err != nil || calls != 2 {
		t.Fatalf("capture attempts %d, error %v", calls, err)
	}
}

func TestRestoringMinimizedWindowStopsRecording(t *testing.T) {
	for _, event := range []string{"state", "focus"} {
		t.Run(event, func(t *testing.T) {
			stopped := false
			d := pptScreenCapture{stop: func() { stopped = true }, minimizing: make(chan struct{})}
			d.windowFocused()
			if stopped {
				t.Fatal("stopped before the window was minimized")
			}
			if event == "state" {
				d.windowState(tango.StateMinimized)
				d.windowState(tango.StateMaximized)
			} else {
				d.windowBlurred()
				d.windowFocused()
			}
			if !stopped {
				t.Fatal("restoring GoOffice did not stop capture")
			}
		})
	}
}
