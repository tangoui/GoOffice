package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/theme"
	"slices"
)

const ribbonIconsOnlyKey ui.ID = 0x6a42d38f91b10a7a

func ribbonIconsOnly(c *ui.Context) *bool {
	return ui.State(c, ribbonIconsOnlyKey, func() bool { return false })
}

func ribbonLabelWidth(c *ui.Context, value string) float32 {
	return text.Measure(value, c.TextStyle(interfaceTextSize(c, 12), text.Regular), c.TextOpts(text.Options{NoWrap: true})).W
}

func ribbonBigWidth(c *ui.Context, it ribbon.Item) (width, padding float32) {
	padding = 14
	if it.Dropdown {
		padding += 10
	}
	if it.Icon != "" && *ribbonIconsOnly(c) {
		return 42, 42
	}
	return min(132, max(theme.RibbonBigWidth, ribbonLabelWidth(c, it.Label)+padding)), padding
}

func ribbonSmallWidth(c *ui.Context, it ribbon.Item) (width, labelCap float32) {
	labelCap = 98
	chrome := float32(16 + 5 + 7 + 6)
	if it.Dropdown {
		labelCap -= 13
		chrome += 13
	}
	if it.Icon != "" && *ribbonIconsOnly(c) {
		return chrome, 0
	}
	return chrome + min(labelCap, ribbonLabelWidth(c, it.Label)), labelCap
}

func (s *Shell) ribbonItemWidth(c *ui.Context, k kind.Kind, it ribbon.Item) float32 {
	switch it.Kind {
	case ribbon.Big:
		w, _ := ribbonBigWidth(c, it)
		return w
	case ribbon.Small:
		w, _ := ribbonSmallWidth(c, it)
		return w
	case ribbon.Tiny:
		if it.Dropdown || k == kind.DOC && it.Action == "exec:underline" && s.wordReady() {
			return 36
		}
		return 24
	case ribbon.Select:
		return float32(it.Width) + 3
	case ribbon.Launcher:
		return 12
	case ribbon.Separator:
		return 17
	case ribbon.Gallery:
		return float32(len(it.Gallery)*71 + 22)
	case ribbon.Row:
		return s.ribbonRowWidth(c, k, it.Children, 2)
	case ribbon.Stack:
		var width float32
		for _, child := range it.Children {
			width = max(width, s.ribbonItemWidth(c, k, child))
		}
		return width
	}
	return 0
}

func (s *Shell) ribbonRowWidth(c *ui.Context, k kind.Kind, items []ribbon.Item, gap float32) float32 {
	width := gap * float32(max(0, len(items)-1))
	for _, it := range items {
		width += s.ribbonItemWidth(c, k, it)
	}
	return width
}

// ribbonFit keeps each stack intact and removes a separator when it becomes
// the last visible item of a row.
func (s *Shell) ribbonFit(c *ui.Context, k kind.Kind, items []ribbon.Item, width float32) int {
	var used float32
	for i, it := range items {
		if i > 0 {
			used++
		}
		used += s.ribbonItemWidth(c, k, it)
		if used > width {
			for i > 0 && items[i-1].Kind == ribbon.Separator {
				i--
			}
			return i
		}
	}
	return len(items)
}

func (s *Shell) drawRibbonOverflow(c *ui.Context, k kind.Kind, items []ribbon.Item, name string, width float32) {
	p := s.palette()
	button := ui.Column(c, func() {
		chevron(c, p.Ink)
		label(c, fitLabel(c, name, width-8, 12), 12, p.Ink)
	}, layout.Size(width, 72), layout.Center(), layout.Middle(), layout.Gap(8), layout.Shrink(0)).Radius(5)
	hit := buttonHit(c, button, name, false, p.Hover)
	open := ui.State(c, button.ID(), func() bool { return false })
	wasOpen := *open
	s.controlTip(c, button, hit, name, "", "")
	if s.ribbonKeyControl(c, button, hit, true, false) {
		*open = !*open
		c.Invalidate()
	}
	button.A11yState(a11y.Expandable | a11y.HasPopup)
	if !*open {
		return
	}
	button.A11yState(a11y.Expanded)
	maxWidth := c.Size().W - 38
	start := len(s.ribbonKeys.commands)
	panel := ui.Overlay(c, ui.OverlayOptions{Anchor: button.ID(), Place: ui.BottomEnd, Offset: 4}, func() {
		ui.Column(c, func() {
			row := 0
			for len(items) > 0 {
				if items[0].Kind == ribbon.Separator {
					items = items[1:]
					continue
				}
				end := max(1, s.ribbonFit(c, k, items, maxWidth))
				ui.Key(c, row, func() {
					ui.Row(c, func() { s.drawRibbonItems(c, k, items[:end]) },
						layout.Gap(1), layout.Middle(), layout.Shrink(0))
				})
				items = items[end:]
				row++
			}
		}, layout.Gap(6), layout.NoStretch())
	}, layout.Pad(9)).Bg(p.Panel).Radius(8).Border(1, p.Line).Semantics(a11y.RoleDialog, name)
	if !wasOpen && len(s.ribbonKeys.commands) > start {
		c.SetFocus(s.ribbonKeys.commands[start])
		c.Invalidate()
	}
	if c.Dismissed(panel.ID(), button.ID()) {
		*open = false
		if slices.Contains(s.ribbonKeys.commands[start:], c.Focused()) {
			c.SetFocus(button.ID())
		}
		c.Invalidate()
	}
}
