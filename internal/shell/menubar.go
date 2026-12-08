package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"gooffice/internal/keys"
	"gooffice/internal/ribbon"
	"gooffice/internal/theme"
	"gooffice/internal/widget"
	"gooffice/internal/workspace"
)

func (s *Shell) drawMenuBar(c *ui.Context, d *workspace.Doc) {
	p, accent := s.palette(), s.accent()
	ui.Row(c, func() {
		fileButton := ui.Row(c, func() {
			s.symbol(c, "menu", 14, accent)
			label(c, "文件", 13.4, accent).Weight(text.Weight(600))
		}, layout.H(26), layout.PadVH(0, 9), layout.Gap(5), layout.Middle(), layout.Shrink(0)).Radius(5)
		if buttonHit(c, fileButton, "文件", false, p.KindSoft(d.Kind)).Clicked && s.fileMenu != nil {
			r := fileButton.Rect()
			s.fileMenu(c, geom.Pt(r.X, r.Y+r.H+4))
		}
		ui.Row(c, func() {
			for _, q := range []struct{ icon, label, shortcut string }{
				{"save", "保存", "⌘S"}, {"undo", "撤销", "⌘Z"}, {"redo", "恢复", "⌘⇧Z"}, {"print", "打印", "⌘P"},
			} {
				enabled, _, stage := s.reg.State(q.icon)
				box := ui.Row(c, func() { s.symbol(c, q.icon, 16, p.Ink2) },
					layout.Size(theme.QuickButtonSize, theme.QuickButtonSize), layout.Center(), layout.Middle()).Radius(5)
				hit := buttonHit(c, box, q.label, !enabled, p.Hover)
				s.controlTip(c, box, hit, q.label, q.shortcut, stage)
				if enabled && hit.Clicked {
					s.run(c, q.icon)
				}
			}
			ui.Div(c, layout.Size(1, 26), layout.Margin(geom.Insets{Left: 5})).Bg(p.Line)
		}, layout.PadSE(0, 6, 4), layout.Gap(1), layout.Shrink(0))
		ui.ScrollH(c, func() {
			for _, tab := range ribbon.For(d.Kind) {
				selected := d.RibbonTab == tab.Name
				ink := p.Ink2
				if selected {
					ink = accent
				}
				box := ui.Row(c, func() {
					t := label(c, tab.Name, 13.5, ink)
					if selected {
						t.Weight(text.Weight(600))
					}
				}, layout.H(theme.MenuBarHeight), layout.PadVH(0, 12), layout.Middle(), layout.Shrink(0)).
					Semantics(a11y.RoleTab, tab.Name)
				if selected {
					box.A11yState(a11y.Selected).PaintOver(func(l *paint.List, r geom.Rect) {
						l.Fill(geom.R(r.X+11, r.Y+r.H-3, r.W-22, 2), geom.Rad(2), accent)
					})
				}
				if hit := box.Focusable(input.CursorPointer); hit.Clicked {
					d.RibbonTab = tab.Name
					s.collapsed = hit.Clicks == 2
					c.Invalidate()
				}
			}
		}, layout.H(theme.MenuBarHeight), layout.Grow(1), layout.MinW(0)).Semantics(a11y.RoleTabList, "功能区选项卡")
		ui.Row(c, func() {
			label(c, "自动备份", 11, p.Ink3).Layout(layout.Margin(geom.Insets{Right: 4})).Disabled()
			searchWidth := float32(200)
			if c.Size().W <= 1100 {
				searchWidth = 150
			}
			searchBox := ui.Row(c, func() {
				s.symbol(c, "find", 14, p.Ink3)
				label(c, "查找命令、功能", 12.5, p.Ink3).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
				ui.Row(c, func() { label(c, keys.Label("⌘K", s.chrome), 10.9, p.Ink3).Code() },
					layout.PadVH(0, 4), layout.Shrink(0)).Bg(p.Panel).Border(1, p.Line).Radius(4)
			}, layout.Size(searchWidth, 26), layout.PadVH(0, 8), layout.Gap(6), layout.Middle()).Radius(6).Bg(p.Panel2)
			if buttonHit(c, searchBox, "查找命令、功能", false, p.Hover).Clicked && s.search != nil {
				s.search()
				c.Invalidate()
			}
			share := ui.Row(c, func() {
				s.symbol(c, "share", 14, accent)
				label(c, "分享", 12.5, accent).Weight(text.Weight(600))
			}, layout.H(26), layout.PadVH(0, 10), layout.Gap(5), layout.Middle()).Radius(6).Bg(p.KindSoft(d.Kind))
			hit := buttonHit(c, share, "分享", true, p.Hover)
			s.controlTip(c, share, hit, "分享", "", "M5")
		}, layout.Gap(6), layout.PadSE(0, 8, 0), layout.Middle(), layout.Shrink(0))
	}, layout.H(theme.MenuBarHeight), layout.PadVH(0, 8), layout.Gap(2), layout.Middle(), layout.Shrink(0)).Bg(p.Panel)
}

func (s *Shell) controlTip(c *ui.Context, box *ui.Box, hit ui.Interaction, title, shortcut, stage string) {
	if hit.Hovered && !widget.MenuOpen(c) {
		if shortcut == "" {
			shortcut = prototypeTips[title][0]
		}
		desc := widget.StageHint(stage)
		if desc == "" {
			desc = prototypeTips[title][1]
		}
		widget.TipAt(c, box.Rect(), title, shortcut, desc)
	}
}
