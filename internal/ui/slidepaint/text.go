package slidepaint

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/fontfallback"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/ooxml/xmlx"
	"onepage-office/internal/ui/documentfont"
	"onepage-office/internal/ui/layout"

	"github.com/tangoui/tango/ui/text"
)

const EMUPerPoint = 12700

type TextBox struct {
	Paras               []layout.ParaBox
	X, Y, Width, Height float64
}

func InheritPlaceholder(slide *pptx.Slide, shape *pptx.SpShape) *pptx.SpShape {
	if shape.Placeholder == nil || slide.Layout == nil {
		return shape
	}
	l := matchingPlaceholder(slide.Layout.Shapes, shape.Placeholder, true)
	var m *pptx.SpShape
	if slide.Layout.Master != nil {
		ph := shape.Placeholder
		if l != nil {
			ph = l.Placeholder
		}
		m = matchingPlaceholder(slide.Layout.Master.Shapes, ph, false)
	}
	resolved := *shape
	for _, template := range []*pptx.SpShape{l, m} {
		if template == nil {
			continue
		}
		if resolved.Xfrm.ExtCX == 0 && resolved.Xfrm.ExtCY == 0 {
			resolved.Xfrm = template.Xfrm
		}
		if resolved.Geom == "" {
			resolved.Geom = template.Geom
		}
		if resolved.Fill.Kind == "" {
			resolved.Fill = template.Fill
		}
		if resolved.Line.Kind == "" {
			resolved.Line = template.Line
		}
	}
	if shape.Text != nil {
		body := *shape.Text
		body.Paras = slices.Clone(body.Paras)
		for _, template := range []*pptx.SpShape{l, m} {
			if template == nil || template.Text == nil {
				continue
			}
			body.InheritBodyProperties(template.Text)
			if body.Anchor == "" {
				body.Anchor = template.Text.Anchor
			}
			if body.Vertical == "" {
				body.Vertical = template.Text.Vertical
			}
			if body.Fit == "" {
				body.Fit, body.FontScale = template.Text.Fit, template.Text.FontScale
				body.LineSpacingReduction = template.Text.LineSpacingReduction
			}
		}
		for i, para := range body.Paras {
			para.Runs = slices.Clone(para.Runs)
			def := paraDefault(shape.Text, para)
			if para.Align == "" {
				para.Align = paragraphListLevel(shape.Text, para.Level).Get("", "algn")
			}
			for _, template := range []*pptx.SpShape{l, m} {
				if template == nil || template.Text == nil {
					continue
				}
				if len(template.Text.Paras) > 0 {
					ref := template.Text.Paras[min(i, len(template.Text.Paras)-1)]
					if para.Align == "" {
						para.Align = ref.Align
						if para.Align == "" {
							para.Align = paragraphListLevel(template.Text, para.Level).Get("", "algn")
						}
					}
					def = mergeRun(def, paraDefault(template.Text, ref))
					if len(ref.Runs) > 0 {
						def = mergeRun(def, ref.Runs[0])
					}
				} else {
					def = mergeRun(def, paraDefault(template.Text, para))
				}
			}
			masterStyle := slide.Layout.Master.TextLevelStyle(shape.Placeholder.Type, para.Level)
			ns := drawingNS(masterStyle)
			if para.Align == "" {
				para.Align = masterStyle.Get("", "algn")
			}
			def = mergeRun(def, dml.ReadRunProps(masterStyle.Child(ns, "defRPr"), ns))
			for j, run := range para.Runs {
				if def.Font == "" && (shape.Placeholder.Type == "title" || shape.Placeholder.Type == "ctrTitle") {
					def.Font = "+mj-lt"
				}
				para.Runs[j] = mergeRun(run, def)
			}
			body.Paras[i] = para
		}
		resolved.Text = &body
	}
	return &resolved
}

func matchingPlaceholder(shapes []pptx.Shape, ph *pptx.PH, byIndex bool) *pptx.SpShape {
	var fallback *pptx.SpShape
	for _, candidate := range shapes {
		s, ok := candidate.(*pptx.SpShape)
		if !ok || s.Placeholder == nil {
			continue
		}
		ref := s.Placeholder
		if ref.Type == ph.Type || ref.Type == "title" && ph.Type == "ctrTitle" {
			if !byIndex || ref.Index == ph.Index {
				return s
			}
			fallback = s
		} else if byIndex && ref.Index == ph.Index && ph.Index > 0 && fallback == nil {
			fallback = s
		}
	}
	return fallback
}

func drawingNS(n *xmlx.Node) string {
	if n != nil {
		for _, child := range n.Children {
			if child.Namespace() == dml.StrictNamespace {
				return dml.StrictNamespace
			}
		}
	}
	return dml.Namespace
}

func paragraphListLevel(body *dml.TextBody, level int) *xmlx.Node {
	source := body.Source()
	ns := drawingNS(source)
	return source.Child(ns, "lstStyle").Child(ns, fmt.Sprintf("lvl%dpPr", level+1))
}

func paraDefault(body *dml.TextBody, p dml.Para) dml.Run {
	source := body.Source()
	ns := drawingNS(source)
	props := p.Source().Child(ns, "pPr")
	level := paragraphListLevel(body, p.Level)
	local := dml.ReadRunProps(props.Child(ns, "defRPr"), ns)
	local = mergeRun(local, dml.ReadRunProps(level.Child(ns, "defRPr"), ns))
	return mergeRun(local, dml.ReadRunProps(p.Source().Child(ns, "endParaRPr"), ns))
}

func mergeRun(run, base dml.Run) dml.Run {
	if run.Font == "" {
		run.Font = base.Font
	}
	if run.EastAsiaFont == "" {
		run.EastAsiaFont = base.EastAsiaFont
	}
	if run.Language == "" {
		run.Language = base.Language
	}
	if run.SizeHundredthPt == 0 {
		run.SizeHundredthPt = base.SizeHundredthPt
	}
	if !run.SpacingSet && run.Spacing == 0 {
		run.Spacing, run.SpacingSet = base.Spacing, base.SpacingSet
	}
	if !run.Bold && !run.Explicit("b") {
		run.Bold = base.Bold
	}
	if !run.Italic && !run.Explicit("i") {
		run.Italic = base.Italic
	}
	if run.Underline == "" {
		run.Underline = base.Underline
	}
	if run.Color.Kind == "" {
		run.Color = base.Color
	}
	return run
}

func LayoutText(body *dml.TextBody, width, height float64, theme *dml.Theme, sh layout.Shaper) TextBox {
	return layoutText(body, width, height, theme, nil, sh)
}

func layoutText(body *dml.TextBody, width, height float64, theme *dml.Theme, mapping ColorMap, sh layout.Shaper) TextBox {
	if body == nil {
		return TextBox{}
	}
	if sh == nil {
		sh = TangoShaper{}
	}
	props := body.BodyProperties()
	inset := func(name string, defaultValue float64) float64 {
		if value := props.Get("", name); value != "" {
			n, _ := strconv.ParseFloat(value, 64)
			return n / EMUPerPoint
		}
		return defaultValue
	}
	tx, ty := inset("lIns", 7.2), inset("tIns", 3.6)
	w := max(1, width-tx-inset("rIns", 7.2))
	h := max(1, height-ty-inset("bIns", 3.6))
	fontScale := 1.0
	if body.Fit == "normAutofit" && body.FontScale > 0 {
		fontScale = max(.01, float64(body.FontScale)/100000)
	}
	box := TextBox{X: tx, Y: ty, Width: w}
	for i, para := range body.Paras {
		p := layoutParaInput(body, para, i, fontScale, theme, mapping)
		p.Props.NoWrap = props.Get("", "wrap") == "none"
		b := layout.LayoutPara(p, w, sh)
		b.Y = box.Height
		box.Height += b.Height
		box.Paras = append(box.Paras, b)
	}
	switch body.Anchor {
	case "ctr":
		box.Y += max(0, h-box.Height) / 2
	case "b":
		box.Y += max(0, h-box.Height)
	}
	return box
}

func layoutParaInput(body *dml.TextBody, para dml.Para, i int, scale float64, theme *dml.Theme, mapping ColorMap) layout.Para {
	var p layout.Para
	ns := drawingNS(body.Source())
	props, level := para.Source().Child(ns, "pPr"), paragraphListLevel(body, para.Level)
	property := func(name string) string {
		if value := props.Get("", name); value != "" {
			return value
		}
		return level.Get("", name)
	}
	measure := func(name string) float64 {
		value, _ := strconv.ParseFloat(property(name), 64)
		return value / EMUPerPoint
	}
	spacingProp := func(name string) *xmlx.Node {
		if spacing := props.Child(ns, name); spacing != nil {
			return spacing
		}
		return level.Child(ns, name)
	}
	align := para.Align
	if align == "" {
		align = level.Get("", "algn")
	}
	switch align {
	case "ctr":
		p.Props.Align = layout.AlignCenter
	case "r":
		p.Props.Align = layout.AlignRight
	case "just", "dist":
		p.Props.Align = layout.AlignJustify
	}
	p.Props.LeftIndent = measure("marL")
	p.Props.RightIndent = measure("marR")
	p.Props.FirstIndent = measure("indent")
	p.Props.SpaceBefore = float64(spacingProp("spcBef").Child(ns, "spcPts").Int("", "val")) / 100
	p.Props.SpaceAfter = float64(spacingProp("spcAft").Child(ns, "spcPts").Int("", "val")) / 100
	spacing := spacingProp("lnSpc")
	if pct := spacing.Child(ns, "spcPct").Get("", "val"); pct != "" {
		p.Props.LineRule, p.Props.LineSpacing = layout.LineMultiple, percentage(pct)
	} else if n := spacing.Child(ns, "spcPts").Int("", "val"); n > 0 {
		p.Props.LineRule, p.Props.LineSpacing = layout.LineExact, float64(n)/100
	}
	if body.Fit == "normAutofit" && body.LineSpacingReduction > 0 && p.Props.LineRule != layout.LineExact {
		spacing := p.Props.LineSpacing
		if p.Props.LineRule == "" {
			spacing = 1
		}
		p.Props.LineRule = layout.LineMultiple
		p.Props.LineSpacing = max(.01, spacing-float64(body.LineSpacingReduction)/100000)
	}
	if para.BulletKind == "buChar" {
		p.Props.ListLabel = para.Bullet
	}
	if para.BulletKind == "buAutoNum" {
		p.Props.ListLabel = strconv.Itoa(i+1) + "."
	}
	if p.Props.ListLabel != "" && p.Props.LeftIndent == 0 {
		p.Props.LeftIndent, p.Props.FirstIndent = 14+float64(para.Level)*18, -14
	}
	def := paraDefault(body, para)
	runs := para.Runs
	if len(runs) == 0 {
		runs = []dml.Run{{}}
	}
	for _, r := range runs {
		r = mergeRun(r, def)
		if r.Kind == "br" {
			r.Text = "\n"
		}
		if r.SizeHundredthPt == 0 {
			r.SizeHundredthPt = 1800
		}
		if r.Color.Kind == "" {
			r.Color = dml.Color{Kind: "schemeClr", Value: "tx1"}
		}
		col := ResolveColor(r.Color, theme, mapping)
		run := layout.Run{Font: layout.FontSpec{Family: fontFamily(r.Font, theme), Bold: r.Bold, Italic: r.Italic},
			SizePt: float64(r.SizeHundredthPt) / 100 * scale, LetterSpacing: float64(r.Spacing) / 100 * scale,
			Color: fmt.Sprintf("%02x%02x%02x%02x", col.R, col.G, col.B, col.A), Underline: r.Underline, Strike: r.Strike != "" && r.Strike != "noStrike"}
		p.Runs = appendScriptRuns(p.Runs, run, r, theme)
	}
	return p
}

func appendScriptRuns(out []layout.Run, run layout.Run, source dml.Run, theme *dml.Theme) []layout.Run {
	script := fontfallback.ScriptFor([]rune(source.Text), source.EastAsiaFont)
	if script == fontfallback.Western {
		run.Text = source.Text
		return append(out, run)
	}
	switch lang := strings.ToLower(source.Language); {
	case lang == "zh-tw" || lang == "zh-hk" || lang == "zh-mo" || strings.HasPrefix(lang, "zh-hant"):
		script = fontfallback.TraditionalChinese
	case strings.HasPrefix(lang, "ja"):
		script = fontfallback.Japanese
	case strings.HasPrefix(lang, "ko"):
		script = fontfallback.Korean
	}
	eastAsian := eastAsianFont(source, theme, script)
	if eastAsian == "" || eastAsian == run.Font.Family {
		run.Text = source.Text
		return append(out, run)
	}
	western := run.Font.Family
	start, previous := 0, false
	for i, r := range source.Text {
		isEastAsian := fontfallback.EastAsian(r)
		if i > start && isEastAsian != previous {
			run.Text = source.Text[start:i]
			out = append(out, run)
			start = i
		}
		previous = isEastAsian
		run.Font.Family = western
		if isEastAsian {
			run.Font.Family = eastAsian
		}
	}
	run.Text = source.Text[start:]
	return append(out, run)
}

func eastAsianFont(run dml.Run, theme *dml.Theme, script fontfallback.Script) string {
	name := run.EastAsiaFont
	major := strings.HasPrefix(name, "+mj-") || name == "" && strings.HasPrefix(run.Font, "+mj-")
	if name != "" && !major && !strings.HasPrefix(name, "+mn-") {
		return name
	}
	if theme == nil || name == "" && run.Font != "" && !strings.HasPrefix(run.Font, "+m") {
		return ""
	}
	generic, scripts := theme.MinorEastAsia, theme.MinorScriptFonts
	if major {
		generic, scripts = theme.MajorEastAsia, theme.MajorScriptFonts
	}
	if generic != "" {
		return generic
	}
	return scripts[[...]string{"", "Hans", "Hant", "Jpan", "Hang"}[script]]
}

func fontFamily(name string, theme *dml.Theme) string {
	if theme != nil {
		switch name {
		case "+mj-lt", "+mj-ea", "+mj-cs":
			name = theme.MajorFont
		case "", "+mn-lt", "+mn-ea", "+mn-cs":
			name = theme.MinorFont
		}
	}
	return name
}

type TangoShaper struct{ OnReplace func() }

func textStyle(font layout.FontSpec, size float64, runes []rune) (text.Style, bool) {
	style := text.Style{FontFamily: font.Family, Size: float32(size), Italic: font.Italic}
	if font.Bold {
		style.Weight = text.Bold
	}
	script := fontfallback.ScriptFor(runes, font.Family)
	if font.Family == "" && script == fontfallback.Western {
		return style, false
	}
	return documentfont.Resolve(style, script, false)
}

func (TangoShaper) MetricsForText(value string, font layout.FontSpec, size float64) (ascent, descent float64) {
	if strings.TrimSpace(value) == "" {
		value = "Hg"
	}
	style, _ := textStyle(font, size, []rune(value))
	shaped := text.Shape(value, style, text.Options{NoWrap: true})
	seen := make(map[*text.Face]bool)
	for _, glyph := range shaped.Glyphs {
		if face, ok := glyph.Src.(*text.Face); ok && !seen[face] {
			seen[face] = true
			a, d := face.Metrics(style.Size)
			ascent = max(ascent, float64(a))
			descent = max(descent, float64(d))
		}
	}
	if ascent+descent <= 0 {
		return size * .8, size * .2
	}
	return ascent, descent
}

func (s TangoShaper) Shape(runes []rune, font layout.FontSpec, size float64) []layout.Glyph {
	style, replaced := textStyle(font, size, runes)
	if replaced && s.OnReplace != nil {
		s.OnReplace()
	}
	shaped := text.Shape(string(runes), style, text.Options{NoWrap: true})
	offsets := []int{0}
	for _, at := range shaped.GlyphCluster {
		if at > 0 && int(at) < len(runes) {
			offsets = append(offsets, int(at))
		}
	}
	slices.Sort(offsets)
	offsets = append(slices.Compact(offsets), len(runes))
	out := make([]layout.Glyph, 0, len(offsets)-1)
	for i, start := range offsets[:len(offsets)-1] {
		end := offsets[i+1]
		if start >= end {
			continue
		}
		a, _, _ := shaped.Caret(start)
		b, _, _ := shaped.Caret(end)
		out = append(out, layout.Glyph{Rune: runes[start], Cluster: start, Advance: math.Abs(float64(b - a))})
	}
	return out
}
