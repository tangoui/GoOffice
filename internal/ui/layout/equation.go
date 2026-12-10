package layout

import (
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/xmlx"
)

type MathLabel struct {
	Text              string
	X, Baseline, Size float64
}

type MathRule struct{ X, Y, Width float64 }

type MathBox struct {
	Width, Ascent, Descent float64
	Labels                 []MathLabel
	Rules                  []MathRule
}

func LayoutEquation(eq *docx.Equation, sh Shaper, font FontSpec, size float64) MathBox {
	ns := eq.Node.Namespace()
	return mathNode(&eq.Node, ns, sh, font, size, 0)
}

func mathNode(node *xmlx.Node, ns string, sh Shaper, font FontSpec, size float64, depth int) MathBox {
	if node == nil || node.Kind != xmlx.Element || node.Namespace() != ns || depth > 64 {
		return MathBox{}
	}
	child := func(name string, ratio float64) MathBox {
		return mathNode(node.Child(ns, name), ns, sh, font, size*ratio, depth+1)
	}
	switch node.Name.Local {
	case "t":
		return mathLabel(node.Content(), sh, font, size)
	case "f":
		num, den := child("num", .84), child("den", .84)
		gap, ruleY := size*.12, -size*.25
		width := max(num.Width, den.Width) + size*.30
		var out MathBox
		out.add(num, (width-num.Width)/2, ruleY-gap-num.Descent)
		out.add(den, (width-den.Width)/2, ruleY+gap+den.Ascent)
		out.Width = width
		out.Rules = append(out.Rules, MathRule{0, ruleY, width})
		return out
	case "rad":
		content, degree := child("e", 1), child("deg", .6)
		sign := mathLabel("√", sh, font, size)
		var out MathBox
		out.add(degree, 0, -size*.6)
		out.add(sign, degree.Width, 0)
		out.add(content, out.Width, 0)
		out.Rules = append(out.Rules, MathRule{degree.Width + sign.Width, -max(content.Ascent, .8*size), content.Width})
		return out
	case "sSub", "sSup", "sSubSup":
		base, sub, sup := child("e", 1), child("sub", .66), child("sup", .66)
		out := MathBox{}
		out.add(base, 0, 0)
		out.add(sub, base.Width, size*.25)
		out.add(sup, base.Width, -size*.54)
		return out
	case "nary":
		ch := node.Child(ns, "naryPr").Child(ns, "chr").Get(ns, "val")
		if ch == "" {
			ch = "∑"
		}
		op, sub, sup := mathLabel(ch, sh, font, size*1.15), child("sub", .63), child("sup", .63)
		width := max(op.Width, sub.Width, sup.Width)
		var out MathBox
		out.add(op, (width-op.Width)/2, 0)
		out.add(sup, (width-sup.Width)/2, -op.Ascent-sup.Descent)
		out.add(sub, (width-sub.Width)/2, op.Descent+sub.Ascent)
		out.add(child("e", 1), width+size*.16, 0)
		return out
	}
	var row MathBox
	for i := range node.Children {
		row.add(mathNode(&node.Children[i], ns, sh, font, size, depth+1), row.Width, 0)
	}
	return row
}

func mathLabel(s string, sh Shaper, font FontSpec, size float64) MathBox {
	var width float64
	for _, glyph := range sh.Shape([]rune(s), font, size) {
		width += max(0, glyph.Advance)
	}
	return MathBox{Width: width, Ascent: .8 * size, Descent: .2 * size, Labels: []MathLabel{{Text: s, Size: size}}}
}

func (b *MathBox) add(other MathBox, x, y float64) {
	for _, label := range other.Labels {
		label.X += x
		label.Baseline += y
		b.Labels = append(b.Labels, label)
	}
	for _, rule := range other.Rules {
		rule.X += x
		rule.Y += y
		b.Rules = append(b.Rules, rule)
	}
	b.Width = max(b.Width, x+other.Width)
	b.Ascent = max(b.Ascent, other.Ascent-y)
	b.Descent = max(b.Descent, other.Descent+y)
}
