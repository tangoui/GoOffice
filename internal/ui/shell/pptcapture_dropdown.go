package shell

import (
	"context"
	"image"
	"runtime"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/sys/screencap"

	"onepage-office/internal/core/capture"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) bindPPTCapture(app *tango.App, surface *tango.Surface) {
	s.capture.pptSource = func(ctx context.Context, display string, window, exclude bool) (image.Image, error) {
		options := screencap.Options{DisplayID: display, ExcludeOwnWindows: exclude}
		if window {
			bounds := surface.Bounds()
			monitor, err := screen.At(app, bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2)
			if err != nil {
				return nil, err
			}
			x, y := bounds.X-monitor.Bounds.X, bounds.Y-monitor.Bounds.Y
			options.DisplayID = monitor.ID
			options.Region = image.Rect(x, y, x+bounds.Width, y+bounds.Height)
		}
		frame, err := screencap.Snapshot(ctx, app, options)
		if err != nil {
			return nil, err
		}
		return capture.Bitmap(frame), nil
	}
}

func (s *Shell) pptCaptureMenu(title string) []widget.MenuItem {
	item := func(caption, mode string) widget.MenuItem {
		return widget.MenuItem{Label: i18n.T(caption), Icon: "crop", Disabled: s.capture.source == nil, Run: func() { s.openCapturePreset(mode) }}
	}
	hide := widget.MenuItem{Label: i18n.T("slides.dropdown.capture.exclude"), Checked: s.capture.pptExclude, Disabled: runtime.GOOS == "linux" || s.capture.pptSource == nil,
		Run: func() { s.capture.pptExclude = !s.capture.pptExclude }}
	ocr := item("slides.dropdown.capture.ocr", "ocr")
	if title == ocr.Label {
		return []widget.MenuItem{ocr, hide}
	}
	return []widget.MenuItem{
		item("slides.dropdown.capture.rectangle", "rectangle"),
		item("slides.dropdown.capture.ellipse", "ellipse"),
		item("slides.dropdown.capture.rounded", "rounded"),
		item("slides.dropdown.capture.polygon", "polygon"),
		ocr,
		{Separator: true},
		item("capture.takeScreenshot", "rectangle"),
		hide,
		{Separator: true},
		item("slides.dropdown.capture.window", "window"),
	}
}
