package shell

import (
	"image/color"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/core/i18n"
	"gooffice/internal/core/kind"
	"gooffice/internal/ui/widget"
)

type paletteItem struct {
	group, title, detail, stage string
	icon, shortcut              string
	kind                        kind.Kind
	run                         func()
}

func (s *Shell) openPalette() {
	s.paletteOpen, s.paletteNew, s.paletteQuery, s.paletteIndex = true, true, "", 0
}

func (s *Shell) paletteItems() []paletteItem {
	var items []paletteItem
	query := strings.ToLower(strings.TrimSpace(s.paletteQuery))
	openPaths := map[string]bool{}
	for _, d := range s.ws.Docs() {
		if d.Path != "" {
			openPaths[d.Path] = true
		}
		if d.Kind != kind.Home && strings.Contains(strings.ToLower(d.DisplayTitle()), query) {
			items = append(items, paletteItem{group: i18n.T("palette.openFiles"), title: d.DisplayTitle(), kind: d.Kind, run: func() { s.ws.Activate(d.ID) }})
		}
	}
	for _, r := range s.st.Recents(kind.Home) {
		title := filepath.Base(r.Path)
		if !openPaths[r.Path] && strings.Contains(strings.ToLower(title), query) {
			items = append(items, paletteItem{group: i18n.T("home.recentFiles"), title: title, detail: displayDirectory(r.Path), kind: r.Kind,
				run: func() { s.openRecent(r.Path, r.Missing) }})
		}
	}
	if query == "" {
		for _, tool := range homeTools() {
			if tool.title == i18n.T("home.splitPdf") || tool.title == i18n.T("home.pdfToWord") {
				continue
			}
			items = append(items, paletteItem{group: i18n.T("palette.common"), title: tool.title, icon: tool.icon, stage: tool.stage})
		}
	}
	for _, cmd := range s.reg.Search(query) {
		if cmd.Label == "" || query == "" && (cmd.Stage != "" || cmd.ID == "palette") {
			continue
		}
		items = append(items, paletteItem{group: i18n.T("palette.common"), title: cmd.Label, detail: widget.StageHint(cmd.Stage), stage: cmd.Stage,
			icon: paletteCommandIcon(cmd.ID), shortcut: cmd.Shortcut,
			run: func() { _ = s.reg.Run(cmd.ID) }})
	}
	return items
}

func (s *Shell) drawPalette(c *ui.Context) {
	if !s.paletteOpen {
		return
	}
	p := s.palette()
	var panel *ui.Box
	mask := ui.Overlay(c, ui.OverlayOptions{Place: ui.ScreenFill}, func() {
		panel = ui.Column(c, func() {
			var changed, submitted bool
			ui.Row(c, func() {
				entry := ui.Input(c, &s.paletteQuery).Borderless().Bg(p.Panel).
					Placeholder(i18n.T("palette.findACommandOrFileTryMergeSignature")).A11yLabel(i18n.T("palette.findACommandOrFile")).
					Layout(layout.Grow(1))
				if s.paletteNew {
					entry.Focus()
					s.paletteNew = false
				}
				changed, submitted = entry.Changed(), entry.Submitted()
			}, layout.H(52), layout.Middle(), layout.PadVH(0, 8), layout.Shrink(0))
			if changed {
				s.paletteIndex = 0
			}
			items := s.paletteItems()
			s.paletteIndex = min(max(0, s.paletteIndex), max(0, len(items)-1))
			activate := func(i int) {
				if item := items[i]; item.stage == "" && item.run != nil {
					s.paletteOpen = false
					item.run()
					c.Invalidate()
				}
			}
			if submitted && len(items) != 0 {
				activate(s.paletteIndex)
			}
			ui.Div(c, layout.H(1)).Bg(p.Line)
			scroll := ui.Scroll(c, func() {
				group := ""
				for i, item := range items {
					if item.group != group {
						group = item.group
						label(c, group, 10.9, p.Ink3).Layout(layout.Margin(geom.Insets{Top: 9, Bottom: 3, Left: 16}))
					}
					box := ui.Row(c, func() {
						if item.kind == kind.Home {
							if item.icon != "" {
								s.symbol(c, item.icon, 16, p.Ink2)
							} else {
								ui.Div(c, layout.Size(16, 16), layout.Shrink(0))
							}
						} else {
							s.drawBadge(c, item.kind, 21, 18, 8.96)
						}
						label(c, item.title, 13.8, p.Ink).Ellipsis().Layout(layout.MinW(0))
						if item.detail != "" {
							label(c, item.detail, 12, p.Ink3).Ellipsis().Layout(layout.MinW(0))
						} else if item.stage != "" {
							label(c, widget.StageHint(item.stage), 12, p.Ink3)
						}
						if item.shortcut != "" {
							ui.Div(c, layout.Grow(1))
							label(c, item.shortcut, 12, p.Ink3)
						}
					}, layout.H(33), layout.Gap(10), layout.Middle(), layout.PadVH(0, 16))
					if i == s.paletteIndex {
						box.Bg(p.AccentSoft).A11yState(a11y.Selected)
					}
					if hit := buttonHit(c, box, item.title, item.stage != "", p.AccentSoft); hit.Clicked && item.stage == "" {
						activate(i)
					}
				}
				if len(items) == 0 {
					ui.Row(c, func() {
						label(c, i18n.T("palette.noResultsTryMergeSignatureSumOrBold"), 12.8, p.Ink3)
					},
						layout.H(55), layout.Center(), layout.Middle())
				}
			}, layout.MaxH(380), layout.Padding(geom.Insets{Bottom: 6}))
			_ = scroll
		}, layout.W(min(580, c.Size().W*.92)), layout.Self(layout.AlignCenter)).
			Bg(p.Panel).Border(1, p.Line).Radius(12).Clip().Semantics(a11y.RoleDialog, i18n.T("shell.commands.findACommand")).
			Shadow([]paint.Shadow{{Y: 24, Blur: 60, Spread: -20, Color: color.NRGBA{A: 115}}})
	}, layout.PadVH(80, 0)).Bg(color.NRGBA{R: 15, G: 20, B: 30, A: 82})
	c.TrapFocus(mask.ID())
	if c.EscapeAt(mask.ID()) || panel.Rect().W != 0 && c.PointerDownOutside(panel.Rect()) {
		s.paletteOpen = false
		c.Invalidate()
	}
}

// paletteCommandIcons gives registry commands the same icons the ribbon and
// menus use; commands without one leave the icon slot blank.
var paletteCommandIcons = map[string]string{
	"save": "save", "saveas": "saveas", "print": "print", "undo": "undo", "redo": "redo",
	"ai": "ai", "share": "share", "open": "open", "settings": "gear", "close": "close",
	"new": "new", "theme": "moon", "find": "find", "fr:find": "find", "pd:dual": "side",
	"pd:read": "read", "pd:export": "extract", "zoomto": "fit", "sign": "sign",
	"stamp": "stamp", "brush": "brush",
}

func paletteCommandIcon(id string) string { return paletteCommandIcons[id] }
