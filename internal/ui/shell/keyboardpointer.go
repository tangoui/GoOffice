package shell

import (
	"image/color"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

type keyboardPointer struct {
	send              func(input.Event)
	enabled, dragging bool
	position          geom.Point
	size              geom.Size
	start             geom.Point
}

func (p *keyboardPointer) captures(key input.KeyEvent) bool {
	if key.Key == input.KeyF8 && key.Mods == input.ModCtrl|input.ModShift {
		return p.send != nil
	}
	if !p.enabled || key.Mods&(input.ModCtrl|input.ModAlt|input.ModMeta) != 0 {
		return false
	}
	switch key.Key {
	case input.KeyEscape, input.KeyUp, input.KeyDown, input.KeyLeft, input.KeyRight, input.KeySpace,
		input.KeyEnter, input.KeyF10, input.KeyPageUp, input.KeyPageDown:
		return true
	}
	return false
}

func (p *keyboardPointer) handle(key input.KeyEvent) {
	if key.Key == input.KeyF8 || key.Key == input.KeyEscape {
		if key.Repeat {
			return
		}
		if p.enabled {
			if p.dragging {
				p.send(input.Pointer{Kind: input.Release, Pos: p.position})
			}
			p.enabled, p.dragging = false, false
		} else if key.Key == input.KeyF8 {
			p.enabled = true
			p.position = p.start
			widget.Toast(i18n.T("accessibility.keyboardPointerHint"))
		}
		return
	}
	event := input.Pointer{Kind: input.Move, Pos: p.position, Mods: key.Mods}
	step := float32(12)
	if key.Mods.Has(input.ModShift) {
		step = 2
	}
	switch key.Key {
	case input.KeyUp:
		event.Pos.Y -= step
	case input.KeyDown:
		event.Pos.Y += step
	case input.KeyLeft:
		event.Pos.X -= step
	case input.KeyRight:
		event.Pos.X += step
	case input.KeySpace:
		if key.Repeat {
			return
		}
		if p.dragging {
			event.Kind = input.Release
		} else {
			event.Kind = input.Press
		}
		p.dragging = !p.dragging
	case input.KeyEnter, input.KeyF10:
		if key.Repeat || p.dragging {
			return
		}
		if key.Key == input.KeyF10 {
			event.Button = input.ButtonRight
		}
		event.Kind = input.Press
		event.Clicks = 1
		p.send(event)
		event.Kind = input.Release
	case input.KeyPageUp, input.KeyPageDown:
		dy := float32(180)
		if key.Key == input.KeyPageUp {
			dy = -dy
		}
		p.send(input.Scroll{Pos: p.position, DY: dy})
		return
	}
	event.Pos.X = min(max(0, event.Pos.X), p.size.W-1)
	event.Pos.Y = min(max(0, event.Pos.Y), p.size.H-1)
	p.position = event.Pos
	p.send(event)
}

func (p *keyboardPointer) paint(list *paint.List, _ geom.Rect) {
	if !p.enabled {
		return
	}
	at := p.position
	for _, stroke := range []struct {
		width float32
		ink   color.NRGBA
	}{
		{4, color.NRGBA{A: 255}},
		{2, color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
	} {
		list.Line(geom.Pt(at.X-8, at.Y), geom.Pt(at.X+8, at.Y), stroke.width, stroke.ink)
		list.Line(geom.Pt(at.X, at.Y-8), geom.Pt(at.X, at.Y+8), stroke.width, stroke.ink)
	}
}
