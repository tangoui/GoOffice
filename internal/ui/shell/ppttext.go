package shell

import (
	"slices"
	"strings"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
)

type pptTextPos struct{ Para, Offset int }
type pptTextEdit struct {
	id          int
	pos, anchor pptTextPos
	composition string
	compOffset  int
	checkpoint  bool
}

func (v *pptDocument) startText(id int, point slideview.Point, hit bool) bool {
	s, ok := v.view().Shape(id).(*pptx.SpShape)
	if !ok || s.Equation != nil {
		return false
	}
	pos := pptTextPos{}
	if s.Text != nil && len(s.Text.Paras) > 0 {
		pos.Para = len(s.Text.Paras) - 1
		pos.Offset = paraLength(s.Text.Paras[pos.Para])
	}
	v.edit = &pptTextEdit{id: id, pos: pos, anchor: pos}
	if hit {
		v.setTextCaret(point, false)
	}
	return true
}

func (v *pptDocument) editShape() *pptx.SpShape {
	if v.edit == nil || v.view() == nil {
		return nil
	}
	s, _ := v.view().Shape(v.edit.id).(*pptx.SpShape)
	return s
}

func paraLength(para dml.Para) int {
	n := 0
	for _, r := range para.Runs {
		if r.Kind == "br" {
			n++
		} else {
			n += utf8.RuneCountInString(r.Text)
		}
	}
	return n
}

func (v *pptDocument) textBox(s *pptx.SpShape, preview bool) slidepaint.TextBox {
	resolved := slidepaint.InheritPlaceholder(v.current(), s)
	body := resolved.Text
	if body == nil || len(body.Paras) == 0 {
		body = &dml.TextBody{Paras: []dml.Para{{}}}
	}
	if preview && v.edit.composition != "" {
		body = slideview.CloneText(body)
		a, b := v.edit.rangeOf()
		replacePPTText(body, a, b, v.edit.composition)
	}
	f := v.view().Frame(s.ID)
	const emu = slidepaint.EMUPerPoint
	return slidepaint.LayoutText(body, f.W/emu, f.H/emu, v.p.Theme, nil)
}

func (v *pptDocument) setTextCaret(point slideview.Point, shift bool) {
	s := v.editShape()
	if s == nil {
		return
	}
	f := v.view().Frame(s.ID)
	pt := f.Local(v.view().Local(point))
	box := v.textBox(s, false)
	x, y := pt.X/slidepaint.EMUPerPoint-box.X, pt.Y/slidepaint.EMUPerPoint-box.Y
	at := 0
	for i, p := range box.Paras {
		at = i
		if y < p.Y+p.Height {
			break
		}
	}
	p := box.Paras[at]
	v.edit.pos = pptTextPos{at, p.HitTest(x, y-p.Y)}
	if !shift {
		v.edit.anchor = v.edit.pos
	}
}

func (e *pptTextEdit) rangeOf() (pptTextPos, pptTextPos) {
	a, b := e.anchor, e.pos
	if a.Para > b.Para || a.Para == b.Para && a.Offset > b.Offset {
		return b, a
	}
	return a, b
}

func (v *pptDocument) beginTextChange() *dml.TextBody {
	s := v.editShape()
	if s == nil {
		return nil
	}
	if !v.edit.checkpoint {
		v.view().Checkpoint()
		v.edit.checkpoint = true
	}
	if s.Text == nil {
		s.Text = &dml.TextBody{}
	}
	if len(s.Text.Paras) == 0 {
		s.Text.Paras = []dml.Para{{}}
	}
	return s.Text
}

func (v *pptDocument) writeText(value string) bool {
	body := v.beginTextChange()
	if body == nil {
		return false
	}
	a, b := v.edit.rangeOf()
	v.edit.pos = replacePPTText(body, a, b, value)
	v.edit.anchor = v.edit.pos
	v.edit.composition = ""
	v.autofit(v.editShape())
	v.current().Touch()
	return true
}

func replacePPTText(body *dml.TextBody, a, b pptTextPos, newText string) pptTextPos {
	first, last := body.Paras[a.Para], body.Paras[b.Para]
	before, style := splitPPTRuns(first.Runs, a.Offset, true)
	after, _ := splitPPTRuns(last.Runs, b.Offset, false)
	parts := strings.Split(strings.ReplaceAll(newText, "\r\n", "\n"), "\n")
	replacement := make([]dml.Para, len(parts))
	for i, value := range parts {
		p := first
		p.Runs = nil
		if i > 0 {
			p = dml.Para{Align: first.Align, Level: first.Level, Bullet: first.Bullet, BulletKind: first.BulletKind}
		}
		if i == 0 {
			p.Runs = append(p.Runs, before...)
		}
		if value != "" {
			style.Text, style.Kind = value, "r"
			p.Runs = append(p.Runs, style)
		}
		if i == len(parts)-1 {
			p.Runs = append(p.Runs, after...)
		}
		replacement[i] = p
	}
	body.Paras = slices.Replace(body.Paras, a.Para, b.Para+1, replacement...)
	offset := utf8.RuneCountInString(parts[len(parts)-1])
	if len(parts) == 1 {
		offset += a.Offset
	}
	return pptTextPos{a.Para + len(parts) - 1, offset}
}

func splitPPTRuns(runs []dml.Run, offset int, before bool) ([]dml.Run, dml.Run) {
	var out []dml.Run
	var style dml.Run
	position := 0
	for i, r := range runs {
		chars := []rune(r.Text)
		if r.Kind == "br" {
			chars = []rune{'\n'}
		}
		cut := min(max(offset-position, 0), len(chars))
		if i == 0 || offset > position {
			style = r
		}
		if before && cut > 0 {
			if r.Kind != "br" {
				r.Text = string(chars[:cut])
			}
			out = append(out, r)
		}
		if !before && cut < len(chars) {
			if r.Kind != "br" {
				r.Text = string(chars[cut:])
			}
			out = append(out, r)
		}
		position += len(chars)
	}
	return out, style
}

func (v *pptDocument) editTextKey(key string, shift bool) bool {
	s := v.editShape()
	if s == nil {
		return false
	}
	e := v.edit
	var paras []dml.Para
	if s.Text != nil {
		paras = s.Text.Paras
	}
	if len(paras) == 0 {
		paras = []dml.Para{{}}
	}
	advance := func(p pptTextPos, reverse bool) pptTextPos {
		if reverse {
			if p.Offset > 0 {
				p.Offset--
			} else if p.Para > 0 {
				p.Para--
				p.Offset = paraLength(paras[p.Para])
			}
		} else if p.Offset < paraLength(paras[p.Para]) {
			p.Offset++
		} else if p.Para+1 < len(paras) {
			p.Para++
			p.Offset = 0
		}
		return p
	}
	switch key {
	case "Left", "Right":
		a, b := e.rangeOf()
		if a != b && !shift {
			e.pos = b
			if key == "Left" {
				e.pos = a
			}
		} else {
			e.pos = advance(e.pos, key == "Left")
		}
	case "Home":
		e.pos.Offset = 0
	case "End":
		e.pos.Offset = paraLength(paras[e.pos.Para])
	case "Up", "Down":
		box := v.textBox(s, false)
		current := box.Paras[e.pos.Para]
		caret := current.CaretRect(e.pos.Offset)
		y := current.Y + caret.Y
		if key == "Up" {
			y -= 1
		} else {
			y += caret.H + 1
		}
		e.pos = positionInBox(box, caret.X, y)
	case "Enter":
		return v.writeText("\n")
	case "Backspace", "Delete":
		if e.anchor == e.pos {
			e.anchor = advance(e.pos, key == "Backspace")
		}
		if e.anchor != e.pos {
			return v.writeText("")
		}
	case "Tab":
		body := v.beginTextChange()
		delta := 1
		if shift {
			delta = -1
		}
		p := &body.Paras[e.pos.Para]
		p.Level = min(8, max(0, p.Level+delta))
		v.current().Touch()
		return true
	case "Escape":
		v.edit = nil
		return false
	}
	if !shift {
		e.anchor = e.pos
	}
	return false
}

func positionInBox(box slidepaint.TextBox, x, y float64) pptTextPos {
	for i, b := range box.Paras {
		if y < b.Y+b.Height || i == len(box.Paras)-1 {
			return pptTextPos{i, b.HitTest(x, y-b.Y)}
		}
	}
	return pptTextPos{}
}

func (v *pptDocument) autofit(s *pptx.SpShape) {
	if s == nil || s.Text == nil {
		return
	}
	mode := s.Text.Fit
	if mode != "spAutoFit" && mode != "normAutofit" {
		return
	}
	f := v.view().Frame(s.ID)
	const emu = slidepaint.EMUPerPoint
	width, height := f.W/emu, f.H/emu
	body := s.Text
	const padding = 7.2
	measure := func() float64 { return slidepaint.LayoutText(body, width, height, v.p.Theme, nil).Height + padding }
	if mode == "spAutoFit" {
		if required := measure(); required > height {
			f.H = required * emu
			v.view().SetFrame(s.ID, f)
		}
		return
	}
	lo, hi := 1000, 100000
	body.FontScale = hi
	if measure() <= height {
		return
	}
	for lo < hi {
		mid := (lo + hi + 1) / 2
		body.FontScale = mid
		if measure() <= height {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	body.FontScale = lo
}

func pptCaret(box slidepaint.TextBox, pos pptTextPos) layout.Rect {
	p := box.Paras[min(pos.Para, len(box.Paras)-1)]
	r := p.CaretRect(pos.Offset)
	r.X += box.X
	r.Y += box.Y + p.Y
	return r
}
