package widget

import (
	"image/color"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"gooffice/internal/icons"
	"gooffice/internal/keys"
	"gooffice/internal/theme"
)

type MenuItem struct {
	Label, Icon, Shortcut, Stage         string
	Disabled, Checked, Header, Separator bool
	Swatch                               *color.NRGBA
	Sub                                  func() []MenuItem
	Run                                  func()
}

type menuPanel struct {
	items    []MenuItem
	selected int
	opener   int
	anchor   geom.Rect
	geometry geom.Rect
}

type popups struct {
	id       string
	layers   []menuPanel
	platform keys.Platform
	palette  theme.Palette
	accent   color.NRGBA
}

const popupsID ui.ID = 0xf2078f681846330a

func popupState(c *ui.Context) *popups {
	return ui.State(c, popupsID, func() popups {
		p := theme.Light()
		if c.Theme.Dark {
			p = theme.Dark()
		}
		return popups{platform: keys.Current(), palette: p, accent: p.Accent}
	})
}

func Configure(c *ui.Context, p theme.Palette, accent color.NRGBA, platform keys.Platform) {
	state := popupState(c)
	state.palette, state.accent, state.platform = p, accent, platform
}

func OpenMenu(c *ui.Context, id string, items []MenuItem, at geom.Point) {
	state := popupState(c)
	state.id = id
	state.layers = []menuPanel{{items: items, selected: -1, opener: -1, anchor: geom.R(at.X, at.Y-1, 1, 1)}}
	c.Invalidate()
}

func MenuOpen(c *ui.Context) bool {
	return len(popupState(c).layers) > 0
}

func CloseMenu(c *ui.Context) {
	popupState(c).layers = nil
	c.Invalidate()
}

func DrawPopups(c *ui.Context) {
	state := popupState(c)
	if len(state.layers) != 0 {
		rects := make([]geom.Rect, 0, len(state.layers))
		for _, panel := range state.layers {
			rects = append(rects, panel.geometry)
		}
		if rects[0].W != 0 && c.PointerDownOutside(rects...) {
			CloseMenu(c)
		}
	}
	for depth := 0; depth < len(state.layers); depth++ {
		ui.Key(c, state.id+"/"+string(rune(depth)), func() { drawMenu(c, state, depth) })
	}
	drawToast(c, state.palette)
}

func (it MenuItem) blocked() bool {
	return it.Disabled || it.Stage != "" || it.Header || it.Separator
}

func stepMenu(panel *menuPanel, direction int) {
	n := len(panel.items)
	at := panel.selected
	if at < 0 && direction < 0 {
		at = 0
	}
	for range n {
		at = (at + direction + n) % n
		if !panel.items[at].blocked() {
			panel.selected = at
			return
		}
	}
}

func enterMenu(c *ui.Context, state *popups, depth, index int, r geom.Rect, keyboard bool) {
	item := state.layers[depth].items[index]
	if item.Sub != nil {
		if depth+1 < len(state.layers) && state.layers[depth+1].opener == index {
			return
		}
		child := menuPanel{items: item.Sub(), selected: -1, opener: index, anchor: r}
		child.anchor.Y -= 5
		if keyboard {
			stepMenu(&child, 1)
		}
		state.layers = append(state.layers[:depth+1], child)
		c.Invalidate()
		return
	}
	if item.Run != nil {
		CloseMenu(c)
		item.Run()
	}
}

func drawMenu(c *ui.Context, state *popups, depth int) {
	panel := &state.layers[depth]
	p := state.palette
	width := float32(184) // .menu min-width
	for _, item := range panel.items {
		label := text.Measure(item.Label, c.TextStyle(13, text.Regular), c.TextOpts(text.Options{})).W
		shortcut := text.Measure(keys.Label(item.Shortcut, state.platform), c.TextStyle(11.5, text.Regular), c.TextOpts(text.Options{})).W
		if shortcut > 0 {
			shortcut += 22
		}
		if item.Sub != nil {
			shortcut += 20
		}
		width = max(width, 52+label+shortcut)
	}
	width = min(width, c.Size().W-12)
	opts := ui.OverlayOptions{Place: ui.BottomStart, AnchorRect: panel.anchor, Margin: 6}
	if depth > 0 {
		opts.Place, opts.Offset = ui.RightStart, 2
	}
	items := panel.items
	rows := make([]geom.Rect, len(items))
	var focus *ui.Box
	var hoveredTip func()
	parentHovered := false
	layer := ui.Overlay(c, opts, func() {
		focus = ui.Column(c, func() {
			for i, item := range items {
				switch {
				case item.Separator:
					ui.Div(c, layout.H(1), layout.Margin(geom.VH(4, 6))).Bg(p.Line)
				case item.Header:
					ui.Text(c, item.Label).Size(11).Color(p.Ink3).Layout(layout.Margin(geom.Insets{Top: 6, Bottom: 3, Left: 10}))
				default:
					row := menuRow(c, state, panel, i, item)
					r := row.Rect()
					rows[i] = r
					hit := row.Interact(input.CursorDefault)
					point, inside := c.Pointer()
					if inside && r.Contains(point) {
						parentHovered = true
					}
					if hit.Hovered {
						if item.Stage != "" {
							hoveredTip = func() { TipAt(c, r, item.Label, item.Shortcut, StageHint(item.Stage)) }
						}
						if !item.blocked() {
							if len(c.PointerEvents()) != 0 && panel.selected != i {
								panel.selected = i
								c.Invalidate()
							}
							if item.Sub != nil {
								enterMenu(c, state, depth, i, r, false)
							} else if depth+1 < len(state.layers) {
								state.layers = state.layers[:depth+1]
								c.Invalidate()
							}
						}
					}
					if !item.blocked() && hit.Clicked {
						enterMenu(c, state, depth, i, r, false)
					}
				}
			}
		}, layout.Pad(5), layout.W(width)).Semantics(a11y.RoleMenu, state.id)
		focus.Focusable(input.CursorDefault)
	}, layout.W(width)).Bg(p.Panel).Radius(9).Border(1, p.Line).Shadow(popupShadow(c.Theme.Dark))
	panel.geometry = layer.Rect()
	if hoveredTip != nil {
		hoveredTip()
	}
	if depth != len(state.layers)-1 {
		return
	}
	if c.Focused() != focus.ID() && !parentHovered {
		c.SetFocus(focus.ID())
	}
	c.ClaimEscape(focus.ID())
	for _, event := range c.KeysFor(focus.ID()) {
		if !event.Down {
			continue
		}
		switch event.Key {
		case input.KeyDown:
			stepMenu(panel, 1)
		case input.KeyUp:
			stepMenu(panel, -1)
		case input.KeyEscape, input.KeyLeft:
			if depth > 0 || event.Key == input.KeyEscape {
				state.layers = state.layers[:depth]
			}
		case input.KeyEnter, input.KeyRight:
			if i := panel.selected; i >= 0 && (event.Key == input.KeyEnter || items[i].Sub != nil) {
				enterMenu(c, state, depth, i, rows[i], true)
			}
		}
		c.Invalidate()
	}
}

func menuRow(c *ui.Context, state *popups, panel *menuPanel, index int, item MenuItem) *ui.Box {
	p := state.palette
	row := ui.Row(c, func() {
		lead := ui.Div(c, layout.Size(18, 16))
		switch {
		case item.Swatch != nil:
			lead.Paint(func(l *paint.List, r geom.Rect) {
				l.Fill(geom.R(r.X+2, r.Y+1, 14, 14), geom.Rad(3), *item.Swatch)
			})
		case item.Checked || item.Icon != "":
			name := item.Icon
			if item.Checked {
				name = "check"
			}
			lead.Paint(func(l *paint.List, r geom.Rect) {
				icons.Draw(l, name, geom.R(r.X+1.5, r.Y+.5, 15, 15), p.Ink2, state.accent, color.NRGBA{}, false)
			})
		}
		ui.Text(c, item.Label).Size(13).Color(p.Ink).Ellipsis().Layout(layout.Grow(1))
		if item.Shortcut != "" {
			ui.Text(c, keys.Label(item.Shortcut, state.platform)).Size(11.5).Color(p.Ink3).Code().NoWrap().
				Layout(layout.Margin(geom.Insets{Left: 14}))
		}
		if item.Sub != nil {
			ui.Text(c, "›").Size(15).Color(p.Ink3).Layout(layout.W(8))
		}
	}, layout.H(30), layout.Gap(8), layout.Middle(), layout.PadSE(0, 6, 10)).Radius(6)
	row.Semantics(a11y.RoleMenuItem, item.Label)
	if item.blocked() {
		row.A11yState(a11y.Disabled).Opacity(.4)
	}
	if item.Checked {
		row.A11yState(a11y.Checked)
	}
	if panel.selected == index {
		tint := state.accent
		tint.A = 31
		row.Bg(tint).A11yState(a11y.Selected)
	}
	return row
}

func popupShadow(dark bool) []paint.Shadow {
	alpha := uint8(64)
	if dark {
		alpha = 153
	}
	return []paint.Shadow{{Y: 10, Blur: 30, Spread: -8, Color: color.NRGBA{A: alpha}}}
}
