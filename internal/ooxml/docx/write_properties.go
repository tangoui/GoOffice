package docx

import (
	"slices"
	"strconv"

	"gooffice/internal/ooxml/xmlx"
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
	if p.PageBreakBefore {
		n.Children = append(n.Children, d.node(&n, "pageBreakBefore"))
	}
	if p.NumID != 0 {
		num := d.node(&n, "numPr")
		num.Children = []xmlx.Node{d.val(&num, "ilvl", strconv.Itoa(p.NumLevel)), d.val(&num, "numId", strconv.Itoa(p.NumID))}
		n.Children = append(n.Children, num)
	}
	if p.SpacingBeforeTwips != 0 || p.SpacingAfterTwips != 0 || p.Line != 0 || p.LineRule != "" {
		spacing := d.node(&n, "spacing")
		d.attr(&spacing, "before", strconv.Itoa(p.SpacingBeforeTwips))
		d.attr(&spacing, "after", strconv.Itoa(p.SpacingAfterTwips))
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
	if p.OutlineLevel > 0 {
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
	if before.FontEastAsia != props.FontEastAsia {
		patch("rFonts", "eastAsia", props.FontEastAsia)
	}
	for _, toggle := range []struct {
		name          string
		before, after bool
	}{
		{"b", before.Bold, props.Bold}, {"i", before.Italic, props.Italic}, {"strike", before.Strike, props.Strike},
	} {
		if toggle.before != toggle.after {
			value := "0"
			if toggle.after {
				value = "1"
			}
			patch(toggle.name, "val", value)
		}
	}
	if before.Color != props.Color {
		patch("color", "val", props.Color)
	}
	if before.SizeHalfPt != props.SizeHalfPt {
		value := ""
		if props.SizeHalfPt > 0 {
			value = strconv.Itoa(props.SizeHalfPt)
		}
		patch("sz", "val", value)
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
	if before.VertAlign != props.VertAlign {
		patch("vertAlign", "val", props.VertAlign)
	}
	return n
}
