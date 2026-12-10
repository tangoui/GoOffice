package dml

import (
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
)

type TextBody struct {
	Paras                []Para
	Raw                  []xmlx.Node
	Fit                  string // noAutofit, normAutofit or spAutoFit.
	FontScale            int    // Hundred-thousandths, used by normAutofit.
	LineSpacingReduction int    // Hundred-thousandths, used by normAutofit.
	Vertical             string
	Anchor               string // t, ctr or b.
	source               *xmlx.Node
	bodyProps            *xmlx.Node
}

type Para struct {
	Align      string
	Level      int
	Bullet     string
	BulletKind string // buChar, buAutoNum, buNone or buBlip.
	Runs       []Run
	Raw        []xmlx.Node
	source     *xmlx.Node
}

type Run struct {
	Text, Font         string
	EastAsiaFont       string
	Language           string
	SizeHundredthPt    int
	Spacing            int // Hundredths of a point.
	SpacingSet         bool
	Bold, Italic       bool
	Underline          string
	Strike             string
	Color              Color
	Kind               string // r, br or fld.
	FieldID, FieldType string
	source             *xmlx.Node
}

func ReadText(n *xmlx.Node, ns string) *TextBody {
	if n == nil {
		return nil
	}
	out := &TextBody{source: n}
	props := n.Child(ns, "bodyPr")
	out.Anchor = props.Get("", "anchor")
	out.Vertical = props.Get("", "vert")
	out.Fit, out.FontScale, out.LineSpacingReduction = readTextFit(props, ns)
	for i := range n.Children {
		child := &n.Children[i]
		if child.Is(ns, "p") {
			out.Paras = append(out.Paras, readPara(child, ns))
		} else if child.Kind == xmlx.Element && !child.Is(ns, "bodyPr") && !child.Is(ns, "lstStyle") {
			out.Raw = append(out.Raw, *child)
		}
	}
	return out
}

func readTextFit(props *xmlx.Node, ns string) (string, int, int) {
	for _, mode := range []string{"noAutofit", "normAutofit", "spAutoFit"} {
		if fit := props.Child(ns, mode); fit != nil {
			return mode, textFitPercentage(fit.Get("", "fontScale")), textFitPercentage(fit.Get("", "lnSpcReduction"))
		}
	}
	return "", 0, 0
}

func textFitPercentage(value string) int {
	if percent, ok := strings.CutSuffix(value, "%"); ok {
		n, _ := strconv.ParseFloat(percent, 64)
		return int(n * 1000)
	}
	n, _ := strconv.Atoi(value)
	return n
}

func readPara(n *xmlx.Node, ns string) Para {
	props := n.Child(ns, "pPr")
	out := Para{Align: props.Get("", "algn"), Level: props.Int("", "lvl"), source: n}
	if bullet := findBullet(props, ns); bullet != nil {
		out.BulletKind = bullet.Name.Local
		out.Bullet = bullet.Get("", "char")
		if out.BulletKind == "buAutoNum" {
			out.Bullet = bullet.Get("", "type")
		}
	}
	for i := range n.Children {
		child := &n.Children[i]
		if isTextRun(child, ns) {
			out.Runs = append(out.Runs, readRun(child, ns))
		} else if child.Kind == xmlx.Element && !child.Is(ns, "pPr") && !child.Is(ns, "endParaRPr") {
			out.Raw = append(out.Raw, *child)
		}
	}
	return out
}

func findBullet(props *xmlx.Node, ns string) *xmlx.Node {
	if props == nil {
		return nil
	}
	for _, tag := range []string{"buChar", "buAutoNum", "buNone", "buBlip"} {
		if n := props.Child(ns, tag); n != nil {
			return n
		}
	}
	return nil
}

func isTextRun(n *xmlx.Node, ns string) bool {
	return n.Is(ns, "r") || n.Is(ns, "br") || n.Is(ns, "fld")
}

func readRun(n *xmlx.Node, ns string) Run {
	if n == nil {
		return Run{}
	}
	out := ReadRunProps(n.Child(ns, "rPr"), ns)
	out.Kind, out.Text, out.source = n.Name.Local, n.Child(ns, "t").Content(), n
	if out.Kind == "fld" {
		out.FieldID, out.FieldType = n.Get("", "id"), n.Get("", "type")
	}
	return out
}

func ReadRunProps(p *xmlx.Node, ns string) Run {
	return Run{Font: p.Child(ns, "latin").Get("", "typeface"), EastAsiaFont: p.Child(ns, "ea").Get("", "typeface"), Language: p.Get("", "lang"),
		SizeHundredthPt: p.Int("", "sz"), Spacing: p.Int("", "spc"), SpacingSet: p.Get("", "spc") != "",
		Bold: Flag(p.Get("", "b")), Italic: Flag(p.Get("", "i")), Underline: p.Get("", "u"), Strike: p.Get("", "strike"),
		Color: ReadColor(p.Child(ns, "solidFill"), ns)}
}

func (b *TextBody) Source() *xmlx.Node {
	if b == nil {
		return nil
	}
	return b.source
}

func (b *TextBody) BodyProperties() *xmlx.Node {
	if b == nil || b.bodyProps == nil {
		source := b.Source()
		if props := source.Child(Namespace, "bodyPr"); props != nil {
			return props
		}
		return source.Child(StrictNamespace, "bodyPr")
	}
	return b.bodyProps
}

// InheritBodyProperties fills absent body properties on a rendering copy.
func (b *TextBody) InheritBodyProperties(base *TextBody) {
	from := base.BodyProperties()
	if from == nil {
		return
	}
	if b.BodyProperties() == nil {
		b.bodyProps = from
		return
	}
	props := *b.BodyProperties()
	for _, key := range []string{"lIns", "tIns", "rIns", "bIns", "wrap"} {
		if value := from.Get("", key); value != "" && props.Get("", key) == "" {
			props.SetAttr("", "", key, value)
		}
	}
	b.bodyProps = &props
}

func (p Para) Source() *xmlx.Node { return p.source }
func (r Run) Explicit(attr string) bool {
	if r.source == nil {
		return false
	}
	return r.source.Child(r.source.Namespace(), "rPr").Get("", attr) != ""
}

// PlainText joins paragraphs with line breaks and includes field results.
func (b *TextBody) PlainText() string {
	if b == nil {
		return ""
	}
	var out strings.Builder
	for i, p := range b.Paras {
		if i != 0 {
			out.WriteByte('\n')
		}
		for _, r := range p.Runs {
			if r.Kind == "br" {
				out.WriteByte('\n')
			} else {
				out.WriteString(r.Text)
			}
		}
	}
	return out.String()
}

func WriteText(n *xmlx.Node, ns string, text *TextBody) xmlx.Node {
	root := *n
	if text.source == nil && root.Child(ns, "bodyPr") == nil {
		root.Children = append(slices.Clone(root.Children), xmlx.NewElement(&root, ns, "a", "bodyPr"))
	}
	props := root.Child(ns, "bodyPr")
	mode, scale, reduction := readTextFit(props, ns)
	if text.Fit != mode || text.FontScale != scale || text.LineSpacingReduction != reduction || text.Anchor != props.Get("", "anchor") || text.Vertical != props.Get("", "vert") {
		fresh := Element(&root, props, ns, "a", "bodyPr")
		SetString(&fresh, "anchor", props.Get("", "anchor"), text.Anchor)
		SetString(&fresh, "vert", props.Get("", "vert"), text.Vertical)
		if mode != "" {
			RemoveChild(&fresh, fresh.Child(ns, mode))
		}
		if slices.Contains([]string{"noAutofit", "normAutofit", "spAutoFit"}, text.Fit) {
			fit := Element(&fresh, props.Child(ns, text.Fit), ns, "a", text.Fit)
			if text.Fit == "normAutofit" {
				SetInt(&fit, "fontScale", int64(scale), int64(text.FontScale))
				SetInt(&fit, "lnSpcReduction", int64(reduction), int64(text.LineSpacingReduction))
			}
			InsertBefore(&fresh, fit, func(n *xmlx.Node) bool {
				return n.Is(ns, "scene3d") || n.Is(ns, "sp3d") || n.Is(ns, "flatTx") || n.Is(ns, "extLst")
			})
		}
		ReplaceChild(&root, props, fresh)
	}
	items := make([]xmlx.Node, 0, max(1, len(text.Paras)))
	for _, para := range text.Paras {
		items = append(items, writePara(&root, ns, para))
	}
	if len(items) == 0 {
		items = append(items, xmlx.NewElement(&root, ns, "a", "p"))
	}
	return ReplaceElements(&root, func(n *xmlx.Node) bool { return n.Is(ns, "p") }, items)
}

func writePara(parent *xmlx.Node, ns string, para Para) xmlx.Node {
	n := Element(parent, para.source, ns, "a", "p")
	before := Para{}
	if para.source != nil {
		before = readPara(para.source, ns)
	}
	if before.Align != para.Align || before.Level != para.Level || before.Bullet != para.Bullet || before.BulletKind != para.BulletKind {
		orig := n.Child(ns, "pPr")
		p := Element(&n, orig, ns, "a", "pPr")
		SetString(&p, "algn", before.Align, para.Align)
		SetInt(&p, "lvl", int64(before.Level), int64(para.Level))
		tag := para.BulletKind
		if tag == "" && para.Bullet != "" {
			tag = "buChar"
		}
		old := findBullet(&p, ns)
		if tag == "" {
			RemoveChild(&p, old)
		} else if slices.Contains([]string{"buChar", "buAutoNum", "buNone", "buBlip"}, tag) {
			src := old
			if src != nil && src.Name.Local != tag {
				src = nil
			}
			bullet := Element(&p, src, ns, "a", tag)
			switch tag {
			case "buChar":
				SetString(&bullet, "char", bullet.Get("", "char"), para.Bullet)
			case "buAutoNum":
				SetString(&bullet, "type", bullet.Get("", "type"), para.Bullet)
			}
			if old != nil {
				ReplaceChild(&p, old, bullet)
			} else {
				InsertBefore(&p, bullet, func(n *xmlx.Node) bool { return n.Is(ns, "tabLst") || n.Is(ns, "defRPr") || n.Is(ns, "extLst") })
			}
		}
		if orig == nil {
			n.Children = append([]xmlx.Node{p}, n.Children...)
		} else {
			ReplaceChild(&n, orig, p)
		}
	}
	runs := make([]xmlx.Node, 0, len(para.Runs))
	for _, run := range para.Runs {
		runs = append(runs, writeRun(&n, ns, run))
	}
	hasRun := slices.ContainsFunc(n.Children, func(n xmlx.Node) bool { return isTextRun(&n, ns) })
	if !hasRun {
		if end := n.Child(ns, "endParaRPr"); end != nil && len(runs) > 0 {
			out := &n
			InsertBefore(out, runs[0], func(x *xmlx.Node) bool { return x.Is(ns, "endParaRPr") })
			runs = runs[1:]
			// Place each additional run before the paragraph end properties.
			for _, run := range runs {
				InsertBefore(out, run, func(x *xmlx.Node) bool { return x.Is(ns, "endParaRPr") })
			}
			return n
		}
	}
	return ReplaceElements(&n, func(n *xmlx.Node) bool { return isTextRun(n, ns) }, runs)
}

func writeRun(parent *xmlx.Node, ns string, run Run) xmlx.Node {
	tag := run.Kind
	if tag != "br" && tag != "fld" {
		tag = "r"
	}
	n := Element(parent, run.source, ns, "a", tag)
	n.Name.Local = tag
	before := readRun(run.source, ns)
	if tag == "fld" {
		SetString(&n, "id", before.FieldID, run.FieldID)
		SetString(&n, "type", before.FieldType, run.FieldType)
	}
	if before.Font != run.Font || before.EastAsiaFont != run.EastAsiaFont || before.Language != run.Language ||
		before.Spacing != run.Spacing || before.SpacingSet != run.SpacingSet ||
		before.SizeHundredthPt != run.SizeHundredthPt || before.Bold != run.Bold ||
		before.Italic != run.Italic || before.Underline != run.Underline || before.Strike != run.Strike || before.Color != run.Color {
		old := n.Child(ns, "rPr")
		p := Element(&n, old, ns, "a", "rPr")
		SetInt(&p, "sz", int64(before.SizeHundredthPt), int64(run.SizeHundredthPt))
		SetBool(&p, "b", before.Bold, run.Bold)
		SetBool(&p, "i", before.Italic, run.Italic)
		SetString(&p, "u", before.Underline, run.Underline)
		SetString(&p, "strike", before.Strike, run.Strike)
		SetString(&p, "lang", before.Language, run.Language)
		if before.Spacing != run.Spacing || before.SpacingSet != run.SpacingSet {
			if run.SpacingSet || run.Spacing != 0 {
				p.SetAttr("", "", "spc", strconv.Itoa(run.Spacing))
			} else {
				p.DelAttr("", "spc")
			}
		}
		if before.Color != run.Color {
			fill := n.Child(ns, "rPr").Child(ns, "solidFill")
			WritePaint(&p, ns, Paint{Color: run.Color})
			if fill == nil && p.Child(ns, "solidFill") != nil {
				// Fill precedes fonts and the remaining run properties.
				value := *p.Child(ns, "solidFill")
				RemoveChild(&p, p.Child(ns, "solidFill"))
				InsertBefore(&p, value, func(n *xmlx.Node) bool { return n.Kind == xmlx.Element && !n.Is(ns, "ln") })
			}
		}
		setFont := func(tag, before, after string) {
			if before == after {
				return
			}
			font := p.Child(ns, tag)
			fresh := Element(&p, font, ns, "a", tag)
			SetString(&fresh, "typeface", before, after)
			if after == "" {
				RemoveChild(&p, font)
			} else if font != nil {
				ReplaceChild(&p, font, fresh)
			} else {
				InsertBefore(&p, fresh, func(n *xmlx.Node) bool {
					return tag == "latin" && n.Is(ns, "ea") || n.Is(ns, "cs") || n.Is(ns, "sym") || n.Is(ns, "hlinkClick") || n.Is(ns, "hlinkMouseOver") || n.Is(ns, "extLst")
				})
			}
		}
		setFont("latin", before.Font, run.Font)
		setFont("ea", before.EastAsiaFont, run.EastAsiaFont)
		if old != nil {
			ReplaceChild(&n, old, p)
		} else {
			n.Children = append([]xmlx.Node{p}, n.Children...)
		}
	}
	text := n.Child(ns, "t")
	if tag != "br" && (text == nil || run.Text != before.Text) {
		child := Element(&n, text, ns, "a", "t")
		child.SetText(run.Text)
		if strings.TrimSpace(run.Text) != run.Text {
			child.SetAttr(xmlx.XMLNamespace, "xml", "space", "preserve")
		}
		ReplaceChild(&n, text, child)
	}
	return n
}
