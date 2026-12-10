package docx

import (
	"maps"
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Document) writeParaProps(parent *xmlx.Node, p ParaProps) xmlx.Node {
	n := d.node(parent, "pPr")
	n.Attr = append(n.Attr, p.Raw...)
	add := func(name, value string) { n.Children = append(n.Children, d.val(&n, name, value)) }
	if p.StyleID != "" {
		add("pStyle", p.StyleID)
	}
	if p.KeepNext {
		n.Children = append(n.Children, d.node(&n, "keepNext"))
	}
	if p.DropCap == "drop" || p.DropCap == "margin" {
		frame := d.node(&n, "framePr")
		d.attr(&frame, "dropCap", p.DropCap)
		d.attr(&frame, "lines", strconv.Itoa(max(1, p.DropCapLines)))
		d.attr(&frame, "wrap", "around")
		d.attr(&frame, "vAnchor", "text")
		d.attr(&frame, "hAnchor", "text")
		d.attr(&frame, "hSpace", "80")
		n.Children = append(n.Children, frame)
	}
	if p.PageBreakBefore {
		n.Children = append(n.Children, d.node(&n, "pageBreakBefore"))
	}
	if p.WidowControl != nil {
		add("widowControl", strconv.FormatBool(*p.WidowControl))
	}
	if p.NumID != 0 {
		num := d.node(&n, "numPr")
		num.Children = []xmlx.Node{d.val(&num, "ilvl", strconv.Itoa(p.NumLevel)), d.val(&num, "numId", strconv.Itoa(p.NumID))}
		n.Children = append(n.Children, num)
	}
	if p.SuppressLineNumbers {
		n.Children = append(n.Children, d.node(&n, "suppressLineNumbers"))
	}
	if len(p.Borders) != 0 {
		n.Children = append(n.Children, d.writeBorders(&n, "pBdr", p.Borders))
	}
	if p.Shading != "" {
		shading := d.val(&n, "shd", "clear")
		d.attr(&shading, "fill", p.Shading)
		n.Children = append(n.Children, shading)
	}
	if p.SnapToGrid != nil {
		add("snapToGrid", strconv.FormatBool(*p.SnapToGrid))
	}
	if len(p.TabStopsTwips) > 0 {
		tabs := d.node(&n, "tabs")
		for _, pos := range p.TabStopsTwips {
			tab := d.node(&tabs, "tab")
			d.attr(&tab, "val", "left")
			d.attr(&tab, "pos", strconv.Itoa(pos))
			tabs.Children = append(tabs.Children, tab)
		}
		n.Children = append(n.Children, tabs)
	}
	if p.SpacingBeforeSet || p.SpacingAfterSet || p.SpacingBeforeTwips != 0 || p.SpacingAfterTwips != 0 || p.Line != 0 || p.LineRule != "" {
		spacing := d.node(&n, "spacing")
		if p.SpacingBeforeSet || p.SpacingBeforeTwips != 0 {
			d.attr(&spacing, "before", strconv.Itoa(p.SpacingBeforeTwips))
		}
		if p.SpacingAfterSet || p.SpacingAfterTwips != 0 {
			d.attr(&spacing, "after", strconv.Itoa(p.SpacingAfterTwips))
		}
		if p.Line != 0 {
			d.attr(&spacing, "line", strconv.Itoa(p.Line))
		}
		if p.LineRule != "" {
			d.attr(&spacing, "lineRule", string(p.LineRule))
		}
		n.Children = append(n.Children, spacing)
	}
	if p.IndentLeftTwips != 0 || p.IndentRightTwips != 0 || p.IndentFirstTwips != 0 {
		ind := d.node(&n, "ind")
		d.attr(&ind, "left", strconv.Itoa(p.IndentLeftTwips))
		d.attr(&ind, "right", strconv.Itoa(p.IndentRightTwips))
		if p.IndentFirstTwips >= 0 {
			d.attr(&ind, "firstLine", strconv.Itoa(p.IndentFirstTwips))
		} else {
			d.attr(&ind, "hanging", strconv.Itoa(-p.IndentFirstTwips))
		}
		n.Children = append(n.Children, ind)
	}
	if p.Align != "" {
		add("jc", string(p.Align))
	}
	if p.OutlineSet || p.OutlineLevel > 0 {
		add("outlineLvl", strconv.Itoa(p.OutlineLevel))
	}
	return n
}

var runPropOrder = []string{"rStyle", "rFonts", "b", "bCs", "i", "iCs", "caps", "smallCaps", "strike", "dstrike",
	"outline", "shadow", "emboss", "imprint", "noProof", "snapToGrid", "vanish", "webHidden", "color", "spacing", "w",
	"kern", "position", "sz", "szCs", "highlight", "u", "effect", "bdr", "shd", "fitText", "vertAlign", "rtl", "cs", "em", "lang", "eastAsianLayout", "specVanish", "oMath", "rPrChange"}

func (d *Document) writeRunProps(parent, original *xmlx.Node, before, props RunProps) xmlx.Node {
	n := originalOr(original, d.node(parent, "rPr"))
	ns := d.words.word
	patch := func(name, attr, value string) {
		old := n.Child(ns, name)
		if old == nil && value == "" {
			return
		}
		item := originalOr(old, d.node(&n, name))
		if value != "" {
			d.attr(&item, attr, value)
		} else {
			item.DelAttr(ns, attr)
		}
		if old != nil {
			if len(item.Attr) != 0 || len(item.Children) != 0 {
				replaceChild(&n, old, item)
			} else {
				for i := range n.Children {
					if &n.Children[i] == old {
						n.Children = slices.Delete(slices.Clone(n.Children), i, i+1)
						break
					}
				}
			}
			return
		}
		i := len(n.Children)
		rank := slices.Index(runPropOrder, name)
		for j, other := range n.Children {
			if other.Namespace() == ns && slices.Index(runPropOrder, other.Name.Local) > rank {
				i = j
				break
			}
		}
		n.Children = slices.Insert(slices.Clone(n.Children), i, item)
	}
	if before.StyleID != props.StyleID {
		patch("rStyle", "val", props.StyleID)
	}
	if before.FontASCII != props.FontASCII {
		patch("rFonts", "ascii", props.FontASCII)
	}
	if before.FontASCIITheme != props.FontASCIITheme {
		patch("rFonts", "asciiTheme", props.FontASCIITheme)
	}
	if before.FontEastAsia != props.FontEastAsia {
		patch("rFonts", "eastAsia", props.FontEastAsia)
	}
	if before.FontEastAsiaTheme != props.FontEastAsiaTheme {
		patch("rFonts", "eastAsiaTheme", props.FontEastAsiaTheme)
	}
	for _, toggle := range []struct {
		name                string
		before, after       bool
		beforeOff, afterOff bool
	}{
		{"b", before.Bold, props.Bold, before.BoldOff, props.BoldOff},
		{"i", before.Italic, props.Italic, before.ItalicOff, props.ItalicOff},
		{"smallCaps", before.SmallCaps, props.SmallCaps, before.SmallCapsOff, props.SmallCapsOff},
		{"strike", before.Strike, props.Strike, before.StrikeOff, props.StrikeOff},
		{"vanish", before.Hidden, props.Hidden, before.HiddenOff, props.HiddenOff},
	} {
		if toggle.before != toggle.after || toggle.beforeOff != toggle.afterOff {
			value := ""
			if toggle.after {
				value = "1"
			} else if toggle.afterOff {
				value = "0"
			}
			patch(toggle.name, "val", value)
		}
	}
	if before.Color != props.Color {
		patch("color", "val", props.Color)
	}
	if before.ColorTheme != props.ColorTheme {
		patch("color", "themeColor", props.ColorTheme)
	}
	if before.SizeHalfPt != props.SizeHalfPt {
		value := ""
		if props.SizeHalfPt > 0 {
			value = strconv.Itoa(props.SizeHalfPt)
		}
		patch("sz", "val", value)
	}
	if before.Combine != props.Combine {
		value := ""
		if props.Combine {
			value = "1"
		}
		patch("eastAsianLayout", "combine", value)
	}
	if before.CombineBrackets != props.CombineBrackets {
		patch("eastAsianLayout", "combineBrackets", props.CombineBrackets)
	}
	if before.SpacingTwips != props.SpacingTwips {
		patch("spacing", "val", strconv.Itoa(props.SpacingTwips))
	}
	if before.Highlight != props.Highlight {
		patch("highlight", "val", props.Highlight)
	}
	if before.Underline != props.Underline {
		value := props.Underline
		if value == "" {
			value = "none"
		}
		patch("u", "val", value)
	}
	if before.Emphasis != props.Emphasis {
		patch("em", "val", props.Emphasis)
	}
	if before.VertAlign != props.VertAlign {
		patch("vertAlign", "val", props.VertAlign)
	}
	if before.Language != props.Language {
		patch("lang", "val", props.Language)
	}
	return n
}

// Preserve extension elements and unknown attributes on modeled properties.
func (d *Document) mergeParagraphXML(old *xmlx.Node, updated xmlx.Node) xmlx.Node {
	ns := d.words.word
	out := *old
	var next []xmlx.Node
	for _, child := range old.Children {
		if child.Namespace() != ns || !slices.Contains(paraPropNames, child.Name.Local) {
			next = append(next, child)
			continue
		}
		replacement := updated.Child(ns, child.Name.Local)
		if child.Name.Local == "framePr" && replacement == nil && child.Get(ns, "dropCap") == "" {
			next = append(next, child)
			continue
		}
		if child.Name.Local == "shd" || child.Name.Local == "pBdr" {
			unchanged := child.Name.Local == "shd" && replacement.Get(ns, "fill") == child.Get(ns, "fill") ||
				child.Name.Local == "pBdr" && maps.Equal(d.readBorders(replacement), d.readBorders(&child))
			if unchanged {
				if replacement == nil {
					next = append(next, child)
				} else {
					*replacement = child
				}
			}
			continue
		}
		if replacement == nil {
			continue
		}
		for _, attr := range child.Attr {
			if attr.Name.Space != "w" || !slices.Contains(paraKnownAttrs, attr.Name.Local) {
				replacement.Attr = append(replacement.Attr, attr)
			}
		}
	}
	out.Children = append(updated.Children, next...)
	return out
}

var paraPropNames = []string{"pStyle", "keepNext", "framePr", "pageBreakBefore", "widowControl", "numPr", "suppressLineNumbers", "pBdr", "shd", "snapToGrid", "tabs", "spacing", "ind", "jc", "outlineLvl"}
var paraKnownAttrs = []string{"val", "before", "after", "line", "lineRule", "left", "right", "firstLine", "hanging", "start", "end", "dropCap", "lines", "wrap", "vAnchor", "hAnchor", "hSpace"}
