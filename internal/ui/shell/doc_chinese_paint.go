package shell

import (
	"image/color"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func (p wordPainter) drawManuscriptGrid(page layout.Page, r geom.Rect, grid docx.ManuscriptGrid) {
	if (grid.Type != "lines" && grid.Type != "linesAndChars") || grid.LinePitch <= 0 {
		return
	}
	x := r.X + float32(page.Margins.Left)*p.scale
	y := r.Y + float32(page.Margins.Top)*p.scale
	right := r.Right() - float32(page.Margins.Right)*p.scale
	bottom := r.Bottom() - float32(page.Margins.Bottom)*p.scale
	row := max(1, float32(grid.LinePitch)*p.scale/20)
	ink := color.NRGBA{R: 150, G: 175, B: 159, A: 135}
	last := y
	for n := 0; n <= 150 && last <= bottom+.01; n++ {
		p.list.Line(geom.Pt(x, last), geom.Pt(right, last), .6, ink)
		last += row
	}
	if distance := float32(grid.CharacterPitch(11)) * p.scale; distance > 0 {
		for n := 0; n <= 150 && x+float32(n)*distance <= right+.01; n++ {
			at := x + float32(n)*distance
			p.list.Line(geom.Pt(at, y), geom.Pt(at, min(bottom, last-row)), .6, ink)
		}
	}
}

func (p wordPainter) drawWordTypography(span layout.Span, run layout.Run, x, baseline float32, ink color.NRGBA) {
	special := span.Typography
	width, size := float32(span.Width)*p.scale, float32(span.SizePt)*p.scale
	row := func(glyphs []layout.Glyph, fontSize, advance float64, y float32) {
		part := layout.Span{Glyphs: glyphs, SizePt: fontSize, Run: -1}
		drawWordGlyphs(p.list, part, run, 0, x+(width-float32(advance)*p.scale)/2, y, p.scale, ink)
	}
	if len(special.Bottom) != 0 {
		row(special.Top, special.Size, special.TopWidth, baseline-size*.42)
		row(special.Bottom, special.Size, special.BottomWidth, baseline+size*.10)
		p.drawCombineBrackets(special.Brackets, x, baseline-size, width, size, ink)
		return
	}
	base := span.Glyphs
	if span.Width != special.BaseWidth {
		base = append([]layout.Glyph(nil), base...)
		base[0].Advance -= span.Width - special.BaseWidth
	}
	row(base, span.SizePt, special.BaseWidth, baseline)
	if len(special.Top) != 0 {
		row(special.Top, special.Size, special.TopWidth, baseline-size*.96)
	}
	if special.Enclosure != "" {
		left, right := x+size*.02, x+width-size*.02
		top, bottom := baseline-size*.92, baseline+size*.18
		frame := geom.R(left, top, right-left, bottom-top)
		stroke := max(.65, size*.055)
		switch special.Enclosure {
		case "\u25cb":
			p.list.Stroke(frame, geom.Rad(frame.H/2), stroke, ink)
		case "\u25a1":
			p.list.Stroke(frame, geom.Rad(0), stroke, ink)
		default:
			mid := (left + right) / 2
			shape := new(paint.Path).MoveTo(mid, top)
			if special.Enclosure == "\u25b3" {
				shape.LineTo(right, bottom).LineTo(left, bottom)
			} else {
				shape.LineTo(right, (top+bottom)/2).LineTo(mid, bottom).LineTo(left, (top+bottom)/2)
			}
			p.list.StrokePath(shape.Close(), paint.StrokeStyle{Width: stroke}, ink)
		}
	}
}

func (p wordPainter) drawCombineBrackets(brackets string, x, y, width, height float32, ink color.NRGBA) {
	if brackets == "" || brackets == "none" {
		return
	}
	left, right := x+height*.1, x+width-height*.1
	top, bottom := y+height*.15, y+height*1.15
	gap := height * .14
	stroke := max(.65, height*.05)
	for _, side := range []struct{ x, dir float32 }{{left, 1}, {right, -1}} {
		path := new(paint.Path).MoveTo(side.x+side.dir*gap, top)
		switch brackets {
		case "round":
			path.QuadTo(side.x-side.dir*gap, (top+bottom)/2, side.x+side.dir*gap, bottom)
		case "angle":
			path.LineTo(side.x, (top+bottom)/2).LineTo(side.x+side.dir*gap, bottom)
		default:
			path.LineTo(side.x, top).LineTo(side.x, bottom).LineTo(side.x+side.dir*gap, bottom)
		}
		p.list.StrokePath(path, paint.StrokeStyle{Width: stroke}, ink)
	}
}
