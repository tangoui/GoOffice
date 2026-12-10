package shell

import (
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
			if s.pptWindows.arrangePPT != nil {
				s.pptWindows.arrangePPT(tab, option.mode)
			} else if s.pptWindows.arrange != nil {
				s.pptWindows.arrange(tab)
			}
		}})
	}
	return items
}
