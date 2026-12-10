package docx

import (
	"errors"
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
)

type Watermark struct {
	Text, Color string
	Diagonal    bool
}

const watermarkID = "OnePageWatermark"

func (d *Document) Watermark(section, bodyBlock int) Watermark {
	if bodyBlock >= 0 && bodyBlock < len(d.Body) {
		if w := watermarkIn(d.Body[bodyBlock : bodyBlock+1]); w.Text != "" {
			return w
		}
	}
	if section >= 0 && section < len(d.Sections) {
		for i := section; i >= 0; i-- {
			if id := d.Sections[i].HeaderRefs["default"]; id != "" {
				return watermarkIn(d.Headers[id])
			}
		}
	}
	return Watermark{}
}

func watermarkIn(blocks []Block) Watermark {
	for _, block := range blocks {
		if p, ok := block.(*Paragraph); ok {
			for _, inline := range p.Inlines {
				if n := watermarkShape(inline); n != nil {
					return Watermark{Text: n.Child(vml, "textpath").Get("", "string"),
						Color:    strings.TrimPrefix(n.Get("", "fillcolor"), "#"),
						Diagonal: strings.Contains(n.Get("", "style"), "rotation:315")}
				}
			}
		}
	}
	return Watermark{}
}

func watermarkShape(inline Inline) *xmlx.Node {
	if raw, ok := inline.(*RawInline); ok {
		n := descendant(&raw.Node, vml, "shape")
		if n.Get("", "id") == watermarkID {
			return n
		}
	}
	return nil
}

// SetWatermark uses a positioned Word drawing. A negative block index applies
// it to the headers, while a non-negative index anchors it to a body paragraph.
func (d *Document) SetWatermark(bodyBlock int, w Watermark) error {
	if bodyBlock >= 0 {
		if len(d.Body) == 0 && bodyBlock == 0 {
			d.InsertParagraph(0, &Paragraph{})
		}
		if bodyBlock >= len(d.Body) {
			return errors.New("未找到当前页的正文段落")
		}
		p, ok := d.Body[bodyBlock].(*Paragraph)
		if !ok {
			return errors.New("未找到当前页的正文段落")
		}
		d.EditParagraph(p, p.Props, d.updateWatermark(p.Inlines, w))
		return nil
	}
	for i := range d.Sections {
		s := &d.Sections[i]
		for _, header := range []string{"default", "first", "even"} {
			id := s.HeaderRefs[header]
			if id == "" && (header != "default" || w.Text == "") {
				continue
			}
			blocks := slices.Clone(d.Headers[id])
			if len(blocks) == 0 {
				blocks = []Block{&Paragraph{}}
			}
			inserted := false
			for j, b := range blocks {
				p, ok := b.(*Paragraph)
				if !ok {
					continue
				}
				copy := *p
				value := Watermark{}
				if !inserted {
					value, inserted = w, true
				}
				copy.Inlines = d.updateWatermark(p.Inlines, value)
				copy.state.touch()
				blocks[j] = &copy
			}
			if !inserted && w.Text != "" {
				blocks = append(blocks, &Paragraph{Inlines: []Inline{d.watermarkInline(w)}})
			}
			if err := d.SetHeaderFooter(i, header, false, blocks); err != nil {
				return err
			}
		}
	}
	if w.Text == "" {
		for _, block := range d.Body {
			if p, ok := block.(*Paragraph); ok && slices.ContainsFunc(p.Inlines, func(in Inline) bool { return watermarkShape(in) != nil }) {
				d.EditParagraph(p, p.Props, d.updateWatermark(p.Inlines, w))
			}
		}
	}
	return nil
}

func (d *Document) updateWatermark(in []Inline, w Watermark) []Inline {
	out := slices.DeleteFunc(slices.Clone(in), func(item Inline) bool { return watermarkShape(item) != nil })
	if w.Text != "" {
		out = append(out, d.watermarkInline(w))
	}
	return out
}

func (d *Document) watermarkInline(value Watermark) Inline {
	run := d.node(nil, "r")
	pict := d.node(&run, "pict")
	shape := xmlx.NewElement(&pict, vml, "v", "shape")
	style := "position:absolute;width:380pt;height:100pt;z-index:-251654144;mso-position-horizontal:center;mso-position-horizontal-relative:page;mso-position-vertical:center;mso-position-vertical-relative:page"
	if value.Diagonal {
		style += ";rotation:315"
	}
	for _, pair := range [][2]string{{"id", watermarkID}, {"style", style}, {"coordsize", "21600,21600"}, {"path", "m0,10800 l21600,10800 e"}, {"fillcolor", "#" + value.Color}, {"stroked", "f"}} {
		shape.SetAttr("", "", pair[0], pair[1])
	}
	fill := xmlx.NewElement(&shape, vml, "v", "fill")
	fill.SetAttr("", "", "opacity", "0.13")
	line := xmlx.NewElement(&shape, vml, "v", "path")
	line.SetAttr("", "", "textpathok", "t")
	text := xmlx.NewElement(&shape, vml, "v", "textpath")
	text.SetAttr("", "", "on", "t")
	text.SetAttr("", "", "fitshape", "t")
	text.SetAttr("", "", "style", "font-family:Arial;font-size:1pt;font-weight:bold")
	text.SetAttr("", "", "string", value.Text)
	shape.Children = []xmlx.Node{fill, line, text}
	pict.Children = []xmlx.Node{shape}
	run.Children = []xmlx.Node{pict}
	return &RawInline{Node: run}
}
