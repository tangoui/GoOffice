package widget

import (
	"sync"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/ui/theme"
)

var toastMessage struct {
	sync.Mutex
	text string
	sent time.Time
}

func Toast(msg string) {
	toastMessage.Lock()
	toastMessage.text = msg
	toastMessage.sent = time.Now()
	toastMessage.Unlock()
}

func drawToast(c *ui.Context, p theme.Palette) {
	toastMessage.Lock()
	msg, sent := toastMessage.text, toastMessage.sent
	toastMessage.Unlock()
	elapsed := time.Since(sent)
	if msg == "" || elapsed >= 2200*time.Millisecond {
		return
	}
	c.WakeAt(c.Now().Add(2200*time.Millisecond - elapsed))
	ui.Overlay(c, ui.OverlayOptions{Place: ui.Top, AnchorRect: geom.R(c.Size().W/2, c.Size().H-46, 1, 1)}, func() {
		ui.Row(c, func() {
			ui.Div(c, layout.Size(7, 7)).Bg(p.OK).Radius(4)
			ui.Text(c, msg).Color(p.Panel).Size(13.1).Ellipsis()
		}, layout.Middle(), layout.Gap(8), layout.PadVH(8, 14)).Semantics(a11y.RoleStatus, msg)
	}, layout.MaxW(c.Size().W*.9)).Bg(p.Ink).Radius(8)
}
