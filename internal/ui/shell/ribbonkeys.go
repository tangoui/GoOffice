package shell

import (
	"fmt"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/core/kind"
	"gooffice/internal/ui/slidepaint"
)

type ribbonKeyState struct {
	altPending               bool
	shown, tabPrefix         bool
	firstDigit               byte
	tabs, commands           []ui.ID
	execute                  ui.ID
	tabScroll, commandScroll ui.ID
}

func (s *Shell) captureRibbonKey(key input.KeyEvent) bool {
	state := &s.ribbonKeys
	if key.Key == input.KeyAltLeft || key.Key == input.KeyAltRight {
		if key.Down {
			if !key.Repeat {
				state.altPending = key.Mods&^input.ModAlt == 0
			}
		} else if state.altPending {
			state.altPending = false
			s.queuedKeys = append(s.queuedKeys, key)
			return true
		}
		return false
	}
	if key.Down {
		state.altPending = false
	}
	if key.Key == input.KeyF6 && key.Mods == 0 {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	if !state.shown || key.Mods != 0 {
		return false
	}
	if _, digit := ribbonDigit(key.Key); digit || key.Key == input.KeyT || key.Key == input.KeyEscape || key.Key == input.KeyTab {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return key.Key != input.KeyTab
	}
	return false
}

func (s *Shell) handleRibbonKey(c *ui.Context, key input.KeyEvent) bool {
	state := &s.ribbonKeys
	switch key.Key {
	case input.KeyF6:
		switch s.ws.Active().Kind {
		case kind.DOC, kind.XLS, kind.PPT, kind.PDF, kind.Flow, kind.Mind:
			state.shown = true
			s.collapsed = false
			if len(state.tabs) != 0 && c.Focused() != state.tabs[0] {
				c.SetFocus(state.tabs[0])
			} else if len(state.commands) != 0 {
				c.SetFocus(state.commands[0])
			}
			c.Invalidate()
		}
		return true
	case input.KeyAltLeft, input.KeyAltRight:
		switch s.ws.Active().Kind {
		case kind.DOC, kind.XLS, kind.PPT, kind.PDF, kind.Flow, kind.Mind:
			state.shown = !state.shown
			if state.shown {
				s.collapsed = false
			}
			state.firstDigit, state.tabPrefix = 0, false
			c.Invalidate()
		}
		return true
	case input.KeyEscape, input.KeyTab:
		if state.shown {
			state.shown = false
			c.Invalidate()
			return key.Key == input.KeyEscape
		}
	case input.KeyT:
		if state.shown {
			state.tabPrefix, state.firstDigit = true, 0
			c.Invalidate()
			return true
		}
	default:
		if digit, ok := ribbonDigit(key.Key); state.shown && ok {
			if state.firstDigit == 0 {
				state.firstDigit = digit
				return true
			}
			index := int(state.firstDigit-'0')*10 + int(digit-'0') - 1
			controls := state.commands
			if state.tabPrefix {
				controls = state.tabs
			}
			if index >= 0 && index < len(controls) {
				state.execute = controls[index]
				c.SetFocus(state.execute)
				state.shown = state.tabPrefix
			}
			state.tabPrefix, state.firstDigit = false, 0
			c.Invalidate()
			return true
		}
	}
	return false
}

func ribbonDigit(key input.Key) (byte, bool) {
	character := key.Rune()
	return byte(character), character >= '0' && character <= '9'
}

func (s *Shell) ribbonKeyControl(c *ui.Context, box *ui.Box, hit ui.Interaction, enabled, tab bool) bool {
	state := &s.ribbonKeys
	if hit.FocusVisible {
		box.Border(2, popupFocusColor(c))
	}
	if !enabled {
		return hit.Clicked
	}
	targets, scroll := &state.commands, state.commandScroll
	if tab {
		targets, scroll = &state.tabs, state.tabScroll
	}
	*targets = append(*targets, box.ID())
	if (hit.FocusVisible || state.execute == box.ID()) && scroll != 0 {
		c.ScrollIntoView(scroll, box.ID())
	}
	if state.shown {
		hint := fmt.Sprintf("%02d", len(*targets))
		if tab {
			hint = "T" + hint
		}
		box.A11y(func(node *a11y.Node) { node.Shortcut = hint })
		p := s.palette()
		box.PaintOver(func(list *paint.List, r geom.Rect) {
			width := float32(20)
			if tab {
				width += 7
			}
			badge := geom.R(r.X+(r.W-width)/2, r.Bottom()-13, width, 13)
			list.Fill(badge, geom.Rad(3), p.Ink)
			slidepaint.DrawText(list, slidepaint.TextSpan{Text: hint, Origin: geom.Pt(badge.X+4, badge.Y+10), Size: 10, Color: p.Panel})
		})
	}
	return hit.Clicked || state.execute == box.ID()
}
