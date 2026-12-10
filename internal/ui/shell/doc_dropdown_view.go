package shell

import (
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordNavigationMenu(c *ui.Context) []widget.MenuItem {
	v := s.activeDocument()
	show := s.flags["docSide"]
	return []widget.MenuItem{
		{Label: i18n.T("doc.dropdown.placeLeft"), Checked: show && !v.outlineOnRight, Run: func() {
			s.flags["docSide"], v.outlineOnRight = true, false
			c.Invalidate()
		}},
		{Label: i18n.T("doc.dropdown.placeRight"), Checked: show && v.outlineOnRight, Run: func() {
			s.flags["docSide"], v.outlineOnRight = true, true
			c.Invalidate()
		}},
		{Label: i18n.T("doc.dropdown.hidePane"), Checked: !show, Run: func() {
			s.flags["docSide"] = false
			c.Invalidate()
		}},
	}
}

func (s *Shell) wordArrangeWindowMenu() []widget.MenuItem {
	tab := s.ws.Active()
	var items []widget.MenuItem
	for _, option := range []struct{ mode, title string }{
		{"horizontal", "doc.dropdown.tileHorizontal"},
		{"vertical", "doc.dropdown.tileVertical"},
		{"cascade", "doc.dropdown.cascade"},
	} {
		items = append(items, widget.MenuItem{Label: i18n.T(option.title), Run: func() {
			if s.pptWindows.arrangeMode != nil {
				s.pptWindows.arrangeMode(tab, option.mode)
			} else if s.pptWindows.arrange != nil {
				s.pptWindows.arrange(tab)
			}
		}})
	}
	return items
}

func windowTiles(area screen.Rect, count int, mode string) []screen.Rect {
	if mode == "" || count <= 0 || area.Width <= 0 || area.Height <= 0 {
		return pptWindowTiles(area, count)
	}
	result := make([]screen.Rect, count)
	for i := range result {
		rect := area
		switch mode {
		case "horizontal":
			rect.Y += i * area.Height / count
			rect.Height = (i+1)*area.Height/count - i*area.Height/count
		case "vertical":
			rect.X += i * area.Width / count
			rect.Width = (i+1)*area.Width/count - i*area.Width/count
		case "cascade":
			step := min(32, min(area.Width, area.Height)/max(1, 2*count))
			rect.X += step * i
			rect.Y += step * i
			rect.Width -= step * (count - 1)
			rect.Height -= step * (count - 1)
		}
		result[i] = rect
	}
	return result
}
