package shell

import (
	"fmt"
	"strconv"

	"github.com/tangoui/tango/sys/permission"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/sys/screencap"
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

type desktopCapture struct {
	displays     func() ([]screen.Display, error)
	check        func() (permission.Status, error)
	request      func() (permission.Status, error)
	openSettings func() error
}

func (d desktopCapture) authorize() error {
	if d.check == nil {
		return nil
	}
	status, err := d.check()
	if err == nil && status == permission.NotDetermined {
		status, err = d.request()
	}
	if err != nil {
		return err
	}
	if status != permission.Granted {
		return screencap.ErrPermissionDenied
	}
	return nil
}

func displayOptions(displays []screen.Display) []ui.Option {
	options := make([]ui.Option, 0, len(displays))
	for i, display := range displays {
		title := i18n.T("capture.displayOption", "number", i+1,
			"size", strconv.Itoa(display.Bounds.Width)+" × "+strconv.Itoa(display.Bounds.Height))
		if display.Primary {
			title = i18n.T("capture.primaryDisplay", "display", title)
		}
		options = append(options, ui.Option{Value: display.ID, Label: title})
	}
	return options
}

func (s *Shell) drawScreenPermissionSettings(c *ui.Context) {
	if open := s.desktop.openSettings; open != nil && ui.Button(c, i18n.T("capture.openSettings")).Clicked() {
		if err := open(); err != nil {
			widget.Toast(fmt.Sprintf(i18n.T("capture.actionError"), err))
		}
	}
}
