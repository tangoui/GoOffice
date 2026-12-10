package layout

import (
	"strings"

	"onepage-office/internal/core/ooxml/docx"
)

// EffectiveRunProps resolves the paragraph style and the character style.
func EffectiveRunProps(d *docx.Document, p *docx.Paragraph, direct docx.RunProps) docx.RunProps {
	context := wordContext{doc: d}
	_, base := context.styles(p)
	return context.runStyle(base, direct)
}

func (w wordContext) styles(p *docx.Paragraph) (docx.ParaProps, docx.RunProps) {
	props := docx.ParaProps{OutlineLevel: -1}
	var run docx.RunProps
	if styles := w.doc.Styles; styles != nil {
		props, run = styles.Paragraph, styles.Run
		id := p.Props.StyleID
		if id == "" {
			id = styles.DefaultParagraph
		}
		for _, style := range styleChain(styles, id) {
			props = mergeParagraph(props, style.Paragraph)
			run = mergeRun(run, style.Run)
		}
	}
	if id := p.Props.NumID; id != 0 {
		props = mergeParagraph(props, w.doc.Numbering.Level(id, p.Props.NumLevel).Paragraph)
	}
	props = mergeParagraph(props, p.Props)
	return props, run
}

func (w wordContext) runStyle(base, direct docx.RunProps) docx.RunProps {
	for _, style := range styleChain(w.doc.Styles, direct.StyleID) {
		base = mergeRun(base, style.Run)
	}
	return w.resolveTheme(mergeRun(base, direct))
}

func (w wordContext) resolveTheme(props docx.RunProps) docx.RunProps {
	theme := w.doc.SmartArtTheme()
	if theme == nil {
		return props
	}
	if props.FontASCIITheme != "" || props.FontASCII == "" {
		face := theme.MinorFont
		if strings.HasPrefix(props.FontASCIITheme, "major") {
			face = theme.MajorFont
		}
		if face != "" {
			props.FontASCII = face
		}
	}
	if props.FontEastAsiaTheme != "" || props.FontEastAsia == "" {
		face := theme.MinorEastAsia
		if strings.HasPrefix(props.FontEastAsiaTheme, "major") {
			face = theme.MajorEastAsia
		}
		if face != "" {
			props.FontEastAsia = face
		}
	}
	key := props.ColorTheme
	switch key {
	case "dark1":
		key = "dk1"
	case "light1":
		key = "lt1"
	case "dark2":
		key = "dk2"
	case "light2":
		key = "lt2"
	case "hyperlink":
		key = "hlink"
	case "followedHyperlink":
		key = "folHlink"
	}
	color := theme.Colors[key]
	switch color.Kind {
	case "srgbClr":
		props.Color = color.Value
	case "sysClr":
		props.Color = color.Fallback
	}
	return props
}

func styleChain(styles *docx.Styles, id string) []docx.Style {
	var chain []docx.Style
	if styles == nil {
		return chain
	}
	seen := map[string]bool{}
	for id != "" && !seen[id] {
		style, ok := styles.ByID[id]
		if !ok {
			break
		}
		chain = append(chain, style)
		seen[id] = true
		id = style.BasedOn
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

func mergeParagraph(base, next docx.ParaProps) docx.ParaProps {
	if next.StyleID != "" {
		base.StyleID = next.StyleID
	}
	if next.Align != "" {
		base.Align = next.Align
	}
	if next.IndentLeftTwips != 0 {
		base.IndentLeftTwips = next.IndentLeftTwips
	}
	if next.IndentRightTwips != 0 {
		base.IndentRightTwips = next.IndentRightTwips
	}
	if next.IndentFirstTwips != 0 {
		base.IndentFirstTwips = next.IndentFirstTwips
	}
	if next.SpacingBeforeSet || next.SpacingBeforeTwips != 0 {
		base.SpacingBeforeTwips = next.SpacingBeforeTwips
	}
	if next.SpacingAfterSet || next.SpacingAfterTwips != 0 {
		base.SpacingAfterTwips = next.SpacingAfterTwips
	}
	if next.Line != 0 || next.LineRule != "" {
		base.Line, base.LineRule = next.Line, next.LineRule
	}
	if next.NumID != 0 {
		base.NumID, base.NumLevel = next.NumID, next.NumLevel
	}
	if next.OutlineSet || next.OutlineLevel > 0 {
		base.OutlineLevel, base.OutlineSet = next.OutlineLevel, true
	}
	if next.TabStopsTwips != nil {
		base.TabStopsTwips = next.TabStopsTwips
	}
	if next.WidowControl != nil {
		base.WidowControl = next.WidowControl
	}
	if next.SnapToGrid != nil {
		base.SnapToGrid = next.SnapToGrid
	}
	if next.Shading != "" {
		base.Shading = next.Shading
	}
	if next.Borders != nil {
		base.Borders = next.Borders
	}
	base.SuppressLineNumbers = base.SuppressLineNumbers || next.SuppressLineNumbers
	base.KeepNext = base.KeepNext || next.KeepNext
	base.PageBreakBefore = base.PageBreakBefore || next.PageBreakBefore
	return base
}

func mergeRun(base, next docx.RunProps) docx.RunProps {
	if next.FontASCII != "" || next.FontASCIITheme != "" {
		base.FontASCII, base.FontASCIITheme = next.FontASCII, next.FontASCIITheme
	}
	if next.FontEastAsia != "" || next.FontEastAsiaTheme != "" {
		base.FontEastAsia, base.FontEastAsiaTheme = next.FontEastAsia, next.FontEastAsiaTheme
	}
	if next.SizeHalfPt > 0 {
		base.SizeHalfPt = next.SizeHalfPt
	}
	if next.SpacingTwips != 0 {
		base.SpacingTwips = next.SpacingTwips
	}
	if next.Color != "" || next.ColorTheme != "" {
		base.Color, base.ColorTheme = next.Color, next.ColorTheme
	}
	if next.Underline != "" {
		base.Underline = next.Underline
	}
	if next.Highlight != "" {
		base.Highlight = next.Highlight
	}
	if next.Language != "" {
		base.Language = next.Language
	}
	if next.VertAlign != "" {
		base.VertAlign = next.VertAlign
	}
	base.Bold = !next.BoldOff && (base.Bold || next.Bold)
	base.Italic = !next.ItalicOff && (base.Italic || next.Italic)
	base.Strike = !next.StrikeOff && (base.Strike || next.Strike)
	base.SmallCaps = !next.SmallCapsOff && (base.SmallCaps || next.SmallCaps)
	base.Hidden = !next.HiddenOff && (base.Hidden || next.Hidden)
	if next.Emphasis != "" {
		base.Emphasis = next.Emphasis
	}
	return base
}
