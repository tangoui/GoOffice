package docview

import (
	"math"
	"slices"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func walkBoxes(boxes []layout.Box, x, y float64, visit func(layout.ParaBox)) {
	for _, b := range boxes {
		switch v := b.(type) {
		case layout.ParaBox:
			v.X, v.Y = v.X+x, v.Y+y
			if len(v.Path) > 0 {
				visit(v)
			}
		case layout.TableBox:
			for _, c := range v.Cells {
				walkBoxes(c.Content, x+v.Frame.X+c.Bounds.X, y+v.Frame.Y+c.Bounds.Y, visit)
			}
		}
	}
}

func (e *Editor) HitTest(page int, x, y float64) (Pos, bool) {
	l := e.VisibleLayout()
	if page < 0 || page >= len(l.Pages) {
		return Pos{}, false
	}
	var best Pos
	distance := math.Inf(1)
	walkBoxes(l.Pages[page].Body, 0, 0, func(p layout.ParaBox) {
		if len(p.Lines) == 0 {
			return
		}
		dx := max(0, p.X-x, x-p.X-p.Width)
		dy := max(0, p.Y-y, y-p.Y-p.Height)
		d := dx*dx + dy*dy
		if d < distance {
			best = Pos{p.Path, e.modelOffset(p, p.HitTest(x-p.X, y-p.Y))}
			distance = d
		}
	})
	return best, len(best.Path) != 0
}

func (e *Editor) VisualCaret(pos Pos) (page int, rect layout.Rect, line layout.Line, ok bool) {
	for i, p := range e.VisibleLayout().Pages {
		walkBoxes(p.Body, 0, 0, func(box layout.ParaBox) {
			if len(box.Lines) == 0 || !slices.Equal(pos.Path, box.Path) {
				return
			}
			offset := e.screenOffset(box, pos.Offset)
			if offset < box.Lines[0].Start {
				return
			}
			if ok && offset > box.Lines[len(box.Lines)-1].End {
				return
			}
			r := box.CaretRect(offset)
			for _, ln := range box.Lines {
				if ln.Y == r.Y {
					line = ln
					break
				}
			}
			r.X, r.Y = r.X+box.X, r.Y+box.Y
			page, rect, ok = i, r, true
		})
	}
	return
}

func (e *Editor) moveVisual(pos Pos, move Movement) Pos {
	page, rect, _, ok := e.VisualCaret(pos)
	if !ok {
		return pos
	}
	if !e.verticalMove {
		e.desiredX = rect.X
	}
	if move == PageUp || move == PageDown {
		target := page + 1
		if move == PageUp {
			target = page - 1
		}
		target = max(0, min(target, len(e.Layout.Pages)-1))
		if found, ok := e.HitTest(target, e.desiredX, rect.Y); ok {
			return found
		}
		return pos
	}
	direction := 1
	if move == Up {
		direction = -1
	}
	y := rect.Y + rect.H/2
	if found, ok := e.closestLine(page, y, direction); ok {
		return found
	}
	if found, ok := e.closestLine(page+direction, math.Inf(-direction), direction); ok {
		return found
	}
	return pos
}

func (e *Editor) closestLine(page int, y float64, direction int) (Pos, bool) {
	if page < 0 || page >= len(e.Layout.Pages) {
		return Pos{}, false
	}
	var pos Pos
	delta, horizontal := math.Inf(1), math.Inf(1)
	found := false
	walkBoxes(e.Layout.Pages[page].Body, 0, 0, func(box layout.ParaBox) {
		for _, line := range box.Lines {
			center := box.Y + line.Y + line.Height/2
			d := float64(direction) * (center - y)
			side := max(0, box.X-e.desiredX, e.desiredX-box.X-box.Width)
			if d > 0.01 && (!found || d < delta || d == delta && side < horizontal) {
				delta, horizontal, found = d, side, true
				pos = Pos{box.Path, e.modelOffset(box, box.HitTest(e.desiredX-box.X, line.Y+line.Height/2))}
			}
		}
	})
	return pos, found
}

func (e *Editor) modelOffset(box layout.ParaBox, offset int) int {
	if e.composition == nil && e.options.Revisions == layout.Original {
		return e.originalOffset(box.Path, offset, true)
	}
	if e.composition != nil || e.options.Revisions != layout.Markup {
		return offset
	}
	var inModel, inLayout int
	for _, run := range box.Runs {
		n := utf8.RuneCountInString(run.Text)
		if run.RevisionKind == "delete" {
			if offset <= inLayout+n {
				return inModel
			}
		} else {
			if offset <= inLayout+n {
				return inModel + max(0, offset-inLayout)
			}
			inModel += n
		}
		inLayout += n
	}
	return inModel
}

func (e *Editor) screenOffset(box layout.ParaBox, offset int) int {
	if e.composition == nil && e.options.Revisions == layout.Original {
		return e.originalOffset(box.Path, offset, false)
	}
	if e.composition != nil || e.options.Revisions != layout.Markup {
		return offset
	}
	var inModel, inLayout int
	for _, run := range box.Runs {
		n := utf8.RuneCountInString(run.Text)
		if run.RevisionKind != "delete" {
			if offset <= inModel+n {
				return inLayout + max(0, offset-inModel)
			}
			inModel += n
		}
		inLayout += n
	}
	return inLayout
}

func (e *Editor) originalOffset(path []int, offset int, toModel bool) int {
	p := e.Paragraph(Pos{Path: path})
	if p == nil {
		return offset
	}
	var source, target int
	result := -1
	var visit func([]docx.Inline)
	visit = func(inlines []docx.Inline) {
		for _, in := range inlines {
			if result >= 0 {
				return
			}
			model, original := inlineSize(in), inlineSize(in)
			switch item := in.(type) {
			case *docx.Ins:
				original = 0
			case *docx.Del:
				original = originalLength(item.Inlines)
			case *docx.Hyperlink:
				visit(item.Inlines)
				continue
			case *docx.Field:
				visit(item.Inlines)
				continue
			}
			from, to := model, original
			if toModel {
				from, to = original, model
			}
			if from > 0 && offset < source+from {
				result = target + min(to, max(0, offset-source))
				return
			}
			source += from
			target += to
		}
	}
	visit(p.Inlines)
	if result < 0 {
		return target
	}
	return result
}

func originalLength(inlines []docx.Inline) int {
	length := 0
	for _, in := range inlines {
		switch item := in.(type) {
		case *docx.Ins:
		case *docx.Del:
			length += originalLength(item.Inlines)
		case *docx.Hyperlink:
			length += originalLength(item.Inlines)
		case *docx.Field:
			length += originalLength(item.Inlines)
		default:
			length += inlineSize(in)
		}
	}
	return length
}

func (e *Editor) DisplayOffset(box layout.ParaBox, offset int) int {
	return e.screenOffset(box, offset)
}
