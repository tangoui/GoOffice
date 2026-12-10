package shell

import (
	"bytes"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
)

func (v *pptDocument) fraction(x, y, w, h float64) dml.Xfrm {
	return dml.Xfrm{OffX: int64(x * float64(v.p.SlideWEMU)), OffY: int64(y * float64(v.p.SlideHEMU)),
		ExtCX: int64(w * float64(v.p.SlideWEMU)), ExtCY: int64(h * float64(v.p.SlideHEMU))}
}
func pptRGB(hex string) dml.Color {
	return dml.Color{Kind: "srgbClr", Value: strings.TrimPrefix(hex, "#")}
}
func pptAccent() dml.Color { return dml.Color{Kind: "schemeClr", Value: "accent1"} }

func (v *pptDocument) insertShape(geometry string) bool {
	if v.current() == nil {
		return false
	}
	o := v.view()
	o.Checkpoint()
	frame := v.fraction(.38, .34, .24, .32)
	fill := dml.Paint{Kind: "solidFill", Color: pptAccent()}
	line := dml.Paint{}
	if geometry == "line" || geometry == "straightConnector1" || geometry == "bracePair" {
		frame = v.fraction(.38, .48, .24, .04)
		line = dml.Paint{Kind: "solidFill", Color: pptAccent(), WidthEMU: 25400}
		if geometry == "straightConnector1" {
			line.Tail = "triangle"
		}
		if geometry != "bracePair" {
			frame.ExtCY = 0
		}
		fill = dml.Paint{Kind: "noFill"}
	}
	o.Add(&pptx.SpShape{Name: i18n.T("ribbon.toolbar.shapes"), Geom: geometry, Xfrm: frame, Fill: fill, Line: line,
		Text: &dml.TextBody{Anchor: "ctr", Paras: []dml.Para{{Align: "ctr", Runs: []dml.Run{{Color: pptRGB("FFFFFF")}}}}}})
	return true
}

func (v *pptDocument) insertText(value string, art bool) bool {
	if v.current() == nil {
		return false
	}
	o := v.view()
	o.Checkpoint()
	r := dml.Run{Text: value, SizeHundredthPt: 2300, Color: pptRGB("334155")}
	f := v.fraction(.3, .42, .4, .12)
	para := dml.Para{Runs: []dml.Run{r}}
	if art {
		para.Align = "ctr"
		para.Runs[0].Bold = true
		para.Runs[0].SizeHundredthPt = 5800
		para.Runs[0].Color = pptAccent()
		f = v.fraction(.2, .4, .6, .16)
	}
	shape := &pptx.SpShape{Name: i18n.T("ribbon.toolbar.textBox"), Xfrm: f, Text: &dml.TextBody{Paras: []dml.Para{para}}}
	o.Add(shape)
	v.startText(shape.ID, slideview.Point{}, false)
	v.edit.checkpoint = true
	return true
}

func (v *pptDocument) insertTable(rows, cols int) bool {
	if rows < 1 || cols < 1 || rows > 50 || cols > 25 {
		return false
	}
	frame := v.fraction(.10, .24, .80, min(.66, float64(rows)*.09))
	table := &pptx.Table{FirstRow: true, Banded: true, ColumnWidthsEMU: make([]int64, cols)}
	for i := range table.ColumnWidthsEMU {
		table.ColumnWidthsEMU[i] = frame.ExtCX / int64(cols)
	}
	for y := range rows {
		row := pptx.TableRow{HeightEMU: frame.ExtCY / int64(rows)}
		for range cols {
			run := dml.Run{SizeHundredthPt: 1440}
			if y == 0 {
				run.Text, run.Bold, run.Color = i18n.T("shell.properties.title"), true, pptRGB("FFFFFF")
			}
			row.Cells = append(row.Cells, pptx.TableCell{Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{run}}}}, GridSpan: 1, RowSpan: 1})
		}
		table.Rows = append(table.Rows, row)
	}
	v.view().Checkpoint()
	v.view().Add(&pptx.GraphicFrame{Name: i18n.T("ribbon.toolbar.table"), Xfrm: frame, Table: table, URI: dml.Namespace + "/table"})
	return true
}

func (v *pptDocument) insertImage(data []byte) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 80_000_000 {
		return false
	}
	f := v.fraction(.3, .22, .4, .56)
	if aspect := float64(cfg.Width) / float64(cfg.Height); float64(f.ExtCX)/float64(f.ExtCY) > aspect {
		f.ExtCX = int64(float64(f.ExtCY) * aspect)
	} else {
		f.ExtCY = int64(float64(f.ExtCX) / aspect)
	}
	f.OffX = (v.p.SlideWEMU - f.ExtCX) / 2
	f.OffY = (v.p.SlideHEMU - f.ExtCY) / 2
	v.view().Checkpoint()
	pic, err := v.current().AddPicture(data, i18n.T("ribbon.toolbar.pictures"), f)
	if err != nil {
		return false
	}
	v.view().Selected = []int{pic.ID}
	return true
}

func (v *pptDocument) format(action, value string) bool {
	o := v.view()
	if o == nil || len(o.Selected) == 0 {
		return false
	}
	var shapes []*pptx.SpShape
	for _, id := range o.Selected {
		if s, ok := o.Shape(id).(*pptx.SpShape); ok {
			shapes = append(shapes, s)
		}
	}
	if len(shapes) == 0 {
		return false
	}
	o.Checkpoint()
	if v.edit != nil {
		v.edit.checkpoint = false
	}
	for _, s := range shapes {
		switch action {
		case "fill", "line":
			p := dml.Paint{Kind: "solidFill", Color: pptRGB(value)}
			switch value {
			case "none":
				p = dml.Paint{Kind: "noFill"}
			case "theme":
				p.Color = pptAccent()
			}
			if action == "fill" {
				s.Fill = p
			} else {
				p.WidthEMU = max(s.Line.WidthEMU, 19050)
				s.Line = p
			}
			continue
		}
		if s.Text == nil {
			s.Text = &dml.TextBody{Paras: []dml.Para{{}}}
		}
		switch action {
		case "anchor":
			s.Text.Anchor = value
		case "autofit":
			s.Text.Fit = value
			v.autofit(s)
		case "vertical":
			s.Text.Vertical = value
		}
		selectedText := v.edit != nil && v.edit.id == s.ID
		var a, b pptTextPos
		if selectedText {
			a, b = v.edit.rangeOf()
		}
		for i := range s.Text.Paras {
			if selectedText && (i < a.Para || i > b.Para) {
				continue
			}
			p := &s.Text.Paras[i]
			switch action {
			case "al":
				p.Align = map[string]string{"left": "l", "center": "ctr", "right": "r", "justify": "just"}[value]
			case "list":
				if p.BulletKind == "buChar" {
					p.BulletKind, p.Bullet = "buNone", ""
				} else {
					p.BulletKind, p.Bullet = "buChar", "•"
				}
			case "olist":
				if p.BulletKind == "buAutoNum" {
					p.BulletKind, p.Bullet = "buNone", ""
				} else {
					p.BulletKind, p.Bullet = "buAutoNum", "arabicPeriod"
				}
			case "indent":
				p.Level = min(8, p.Level+1)
			case "outdent":
				p.Level = max(0, p.Level-1)
			case "font", "size", "b", "i", "u", "s", "grow", "shrink", "color", "clear":
				if len(p.Runs) == 0 {
					p.Runs = []dml.Run{{}}
				}
				if selectedText && a != b {
					from, to := 0, paraLength(*p)
					if i == a.Para {
						from = a.Offset
					}
					if i == b.Para {
						to = b.Offset
					}
					left, _ := splitPPTRuns(p.Runs, from, true)
					right, _ := splitPPTRuns(p.Runs, to, false)
					middle, _ := splitPPTRuns(p.Runs, to, true)
					middle, _ = splitPPTRuns(middle, from, false)
					for k := range middle {
						pptStyleRun(&middle[k], action, value)
					}
					p.Runs = append(append(left, middle...), right...)
				} else {
					for j := range p.Runs {
						pptStyleRun(&p.Runs[j], action, value)
					}
				}
			}
		}
	}
	v.current().Touch()
	return true
}

func pptStyleRun(r *dml.Run, action, value string) {
	switch action {
	case "b":
		r.Bold = !r.Bold
	case "i":
		r.Italic = !r.Italic
	case "u":
		if r.Underline == "sng" {
			r.Underline = "none"
		} else {
			r.Underline = "sng"
		}
	case "s":
		if r.Strike == "sngStrike" {
			r.Strike = "noStrike"
		} else {
			r.Strike = "sngStrike"
		}
	case "font":
		r.Font = value
	case "size":
		if size, err := strconv.Atoi(value); err == nil && size >= 1 && size <= 400 {
			r.SizeHundredthPt = size * 100
		}
	case "grow", "shrink":
		size := r.SizeHundredthPt
		if size == 0 {
			size = 1800
		}
		factor := 1.15
		if action == "shrink" {
			factor = .87
		}
		r.SizeHundredthPt = int(math.Round(float64(size) * factor))
	case "color":
		if value == "theme" {
			r.Color = dml.Color{Kind: "schemeClr", Value: "tx1"}
		} else {
			r.Color = pptRGB(value)
		}
	case "clear":
		r.Bold, r.Italic, r.Font, r.SizeHundredthPt, r.Underline, r.Strike, r.Color = false, false, "", 0, "none", "noStrike", dml.Color{}
	}
}

type pptThemeStyle struct{ accent, ink, back, cover, end string }

var pptThemes = i18n.ByLocale(func() map[string]pptThemeStyle {
	return map[string]pptThemeStyle{
		i18n.T("ribbon.toolbar.brandBlue"):    {"1E4FD8", "0F2A6B", "FFFFFF", "0F2A6B", "0F172A"},
		i18n.T("ribbon.toolbar.minimalWhite"): {"334155", "0F172A", "FFFFFF", "F8FAFC", "F8FAFC"},
		i18n.T("ribbon.toolbar.midnight"):     {"60A5FA", "E2E8F0", "0F172A", "020617", "020617"},
		i18n.T("ribbon.toolbar.warmOrange"):   {"EA580C", "7C2D12", "FFFAF5", "7C2D12", "431407"},
	}
})

func (v *pptDocument) switchTheme(name string) bool {
	style, ok := pptThemes()[name]
	if !ok {
		return false
	}
	v.recordDeck()
	theme := &dml.Theme{Name: name, Colors: map[string]dml.Color{}}
	if old := v.p.Theme; old != nil {
		theme.MajorFont, theme.MinorFont = old.MajorFont, old.MinorFont
		for key, col := range old.Colors {
			theme.Colors[key] = col
		}
	}
	for key, col := range map[string]string{"accent1": style.accent, "dk1": style.ink, "lt1": style.back, "dk2": style.end, "lt2": style.cover} {
		theme.Colors[key] = pptRGB(col)
	}
	v.p.SetTheme(theme)
	for _, s := range v.p.Slides {
		delete(v.thumbs, s)
		v.versions[s]++
	}
	return true
}

func (v *pptDocument) resizeSlides(w, h int64) bool {
	if w < 914400 || w > 51206400 || h < 914400 || h > 51206400 || w == v.p.SlideWEMU && h == v.p.SlideHEMU {
		return false
	}
	v.recordDeck()
	sx, sy := float64(w)/float64(v.p.SlideWEMU), float64(h)/float64(v.p.SlideHEMU)
	for _, slide := range v.p.Slides {
		for _, shape := range slide.Shapes {
			if x := slideview.Xfrm(shape); x != nil {
				if s, ok := shape.(*pptx.SpShape); ok {
					*x = slidepaint.ShapeTransform(slide, v.p, s)
				}
				x.OffX, x.ExtCX = int64(float64(x.OffX)*sx), int64(float64(x.ExtCX)*sx)
				x.OffY, x.ExtCY = int64(float64(x.OffY)*sy), int64(float64(x.ExtCY)*sy)
			}
		}
		slide.Touch()
		v.versions[slide]++
	}
	v.p.SlideWEMU, v.p.SlideHEMU = w, h
	clear(v.thumbs)
	return true
}

func (v *pptDocument) applyLayout(template *pptx.Layout) bool {
	slide := v.current()
	if slide == nil || template == nil {
		return false
	}
	v.view().Checkpoint()
	slide.Layout = template
	for _, shape := range template.Shapes {
		ref, ok := shape.(*pptx.SpShape)
		if !ok || ref.Placeholder == nil {
			continue
		}
		ph := *ref.Placeholder
		i := slices.IndexFunc(slide.Shapes, func(x pptx.Shape) bool {
			s, ok := x.(*pptx.SpShape)
			return ok && s.Placeholder != nil && s.Placeholder.Index == ph.Index && s.Placeholder.Type == ph.Type
		})
		if i < 0 {
			slide.AddShape(&pptx.SpShape{Name: ref.Name, Placeholder: &ph, Text: &dml.TextBody{Paras: []dml.Para{{}}}})
		} else {
			slide.Shapes[i].(*pptx.SpShape).Xfrm = dml.Xfrm{}
		}
	}
	slide.Touch()
	return true
}

func (v *pptDocument) contextTabs() []string {
	o := v.view()
	if o == nil {
		return nil
	}
	var out []string
	add := func(name string) {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, id := range o.Selected {
		switch shaped := o.Shape(id).(type) {
		case *pptx.Pic:
			add("ribbon.tab.pictureTools")
		case *pptx.SpShape, *pptx.Group:
			add("ribbon.tab.drawingTools")
		case *pptx.GraphicFrame:
			if shaped.Table != nil {
				add("ribbon.tab.tableTools")
			} else if v.chartFrame(id) != nil {
				add("ribbon.tab.drawingTools")
			}
		}
	}
	if v.edit != nil {
		add("ribbon.tab.textTools")
	}
	return out
}
