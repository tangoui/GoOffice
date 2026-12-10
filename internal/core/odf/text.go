package odf

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/xmlx"
)

func OpenText(ctx context.Context, name string) (*docx.Document, error) {
	return open(ctx, name, (*archive).document)
}

func (a *archive) document() (*docx.Document, error) {
	body := a.body("text")
	if body == nil {
		return nil, fmt.Errorf("文件不包含 OpenDocument 文字正文")
	}
	doc := docx.New()
	a.wordImages = make(map[string]string)
	budget := 1_000_000
	doc.ReplaceBlocks(0, len(doc.Body), a.blocks(doc, body, 0, &budget))
	layout := a.styles.Child(office, "automatic-styles").Elements(style, "page-layout")
	if len(layout) > 0 {
		n := layout[0].Child(style, "page-layout-properties")
		section := doc.Sections[0]
		if w, h := length(n.Get(fo, "page-width")), length(n.Get(fo, "page-height")); w > 0 && h > 0 {
			section.PageWTwips, section.PageHTwips = int(w/635), int(h/635)
			section.Landscape = n.Get(style, "print-orientation") == "landscape"
		}
		for i, side := range []string{"top", "right", "bottom", "left"} {
			v := n.Get(fo, "margin-"+side)
			if v == "" {
				v = n.Get(fo, "margin")
			}
			if v != "" {
				section.Margins[i] = int(length(v) / 635)
			}
		}
		doc.SetSections([]docx.Section{section})
	}
	if budget <= 0 {
		return nil, fmt.Errorf("OpenDocument 文字正文过于复杂")
	}
	return doc, nil
}

func (a *archive) blocks(doc *docx.Document, root *xmlx.Node, depth int, budget *int) []docx.Block {
	var out []docx.Block
	if depth > 64 {
		*budget = 0
		return out
	}
	for i := range root.Children {
		n := &root.Children[i]
		if n.Kind != xmlx.Element || *budget <= 0 {
			continue
		}
		*budget--
		switch {
		case n.Is(textNS, "p"), n.Is(textNS, "h"):
			p := a.paragraph(doc, n, budget)
			if n.Is(textNS, "h") {
				p.Props.OutlineLevel = max(0, min(8, n.Int(textNS, "outline-level")-1))
				p.Props.OutlineSet = true
			}
			out = append(out, p)
		case n.Is(tableNS, "table"):
			t := &docx.Table{}
			for _, row := range rows(n) {
				for r := 0; r < repeat(row, "number-rows-repeated", 100_000) && *budget > 0; r++ {
					var tr docx.Row
					*budget--
					for _, c := range row.Elements(tableNS, "table-cell") {
						for j := 0; j < repeat(c, "number-columns-repeated", 16384) && *budget > 0; j++ {
							*budget--
							tc := docx.TableCell{GridSpan: max(1, c.Int(tableNS, "number-columns-spanned")), Blocks: a.blocks(doc, c, depth+1, budget)}
							tr.Cells = append(tr.Cells, tc)
						}
					}
					t.Rows = append(t.Rows, tr)
				}
			}
			out = append(out, t)
		case n.Is(textNS, "section"), n.Is(textNS, "list"), n.Is(textNS, "list-item"), n.Is(textNS, "list-header"):
			out = append(out, a.blocks(doc, n, depth+1, budget)...)
		}
	}
	return out
}

func (a *archive) paragraph(doc *docx.Document, n *xmlx.Node, budget *int) *docx.Paragraph {
	p := &docx.Paragraph{}
	name := n.Get(textNS, "style-name")
	a.properties("paragraph", name, "paragraph-properties", func(props *xmlx.Node) {
		if v := props.Get(fo, "text-align"); v != "" {
			if v == "start" {
				v = "left"
			} else if v == "end" {
				v = "right"
			} else if v == "justify" {
				v = "both"
			}
			p.Props.Align = docx.Align(v)
		}
		for _, field := range []struct {
			attr string
			dest *int
		}{
			{"margin-left", &p.Props.IndentLeftTwips}, {"margin-right", &p.Props.IndentRightTwips},
			{"text-indent", &p.Props.IndentFirstTwips}, {"margin-top", &p.Props.SpacingBeforeTwips}, {"margin-bottom", &p.Props.SpacingAfterTwips},
		} {
			if v := props.Get(fo, field.attr); v != "" {
				*field.dest = int(length(v) / 635)
			}
		}
		if v := props.Get(fo, "break-before"); v != "" {
			p.Props.PageBreakBefore = v == "page"
		}
	})
	base := a.runProps(docx.RunProps{}, "paragraph", name)
	a.inlines(doc, n, base, &p.Inlines, 0, budget)
	return p
}

func (a *archive) runProps(base docx.RunProps, family, name string) docx.RunProps {
	a.properties(family, name, "text-properties", func(n *xmlx.Node) {
		if v := n.Get(fo, "font-weight"); v != "" {
			base.Bold, base.BoldOff = v == "bold", v == "normal"
		}
		if v := n.Get(fo, "font-style"); v != "" {
			base.Italic, base.ItalicOff = v == "italic" || v == "oblique", v == "normal"
		}
		if v := n.Get(style, "text-underline-style"); v != "" {
			base.Underline = "single"
			if v == "none" {
				base.Underline = "none"
			}
		}
		if v := n.Get(style, "text-line-through-style"); v != "" {
			base.Strike = v != "none"
		}
		if v := n.Get(fo, "color"); strings.HasPrefix(v, "#") {
			base.Color = strings.TrimPrefix(v, "#")
		}
		if v := n.Get(fo, "background-color"); strings.HasPrefix(v, "#") {
			base.Highlight = strings.TrimPrefix(v, "#")
		}
		if size := length(n.Get(fo, "font-size")); size > 0 {
			base.SizeHalfPt = int((size + 3175) / 6350)
		}
		font := strings.Trim(n.Get(fo, "font-family"), "'\"")
		if v := n.Get(style, "font-name"); v != "" {
			font = a.fonts[v]
			if font == "" {
				font = v
			}
		}
		if font != "" {
			base.FontASCII = font
		}
		if v := n.Get(style, "font-name-asian"); v != "" {
			base.FontEastAsia = a.fonts[v]
			if base.FontEastAsia == "" {
				base.FontEastAsia = v
			}
		}
	})
	return base
}

func (a *archive) inlines(doc *docx.Document, parent *xmlx.Node, props docx.RunProps, out *[]docx.Inline, depth int, budget *int) {
	if depth > 64 {
		*budget = 0
		return
	}
	put := func(s string) {
		if s == "" {
			return
		}
		// Coalesce text alongside explicit ODF spaces and tabs without copying
		// an entire paragraph for each XML token.
		if len(*out) != 0 {
			if last, ok := (*out)[len(*out)-1].(*docx.Run); ok && last.Props == props && len(last.Text) < 4096 {
				last.Text += s
				return
			}
		}
		*out = append(*out, &docx.Run{Props: props, Text: s})
	}
	for i := range parent.Children {
		if *budget <= 0 {
			return
		}
		*budget--
		n := &parent.Children[i]
		switch {
		case n.Kind == xmlx.Text:
			put(n.Text)
		case n.Is(textNS, "s"):
			count := min(max(n.Int(textNS, "c"), 1), *budget)
			*budget -= count
			put(strings.Repeat(" ", count))
		case n.Is(textNS, "tab"):
			put("\t")
		case n.Is(textNS, "line-break"):
			put("\n")
		case n.Is(draw, "frame"):
			if doc != nil {
				img := n.Child(draw, "image")
				if href := img.Get(xlink, "href"); href != "" {
					id, seen := a.wordImages[href]
					if !seen {
						if data, ext, err := a.picture(href); err == nil {
							id = doc.AddImage(data, ext)
						}
						a.wordImages[href] = id
					}
					if id != "" {
						*out = append(*out, &docx.Image{RelID: id, WidthEMU: length(n.Get(svg, "width")), HeightEMU: length(n.Get(svg, "height"))})
					}
				}
			}
		case n.Is(textNS, "span"), n.Is(textNS, "a"):
			a.inlines(doc, n, a.runProps(props, "text", n.Get(textNS, "style-name")), out, depth+1, budget)
		}
	}
}

func SaveText(ctx context.Context, name string, doc *docx.Document) error {
	o := new(output)
	styles := newTextStyles(o)
	styles.writeBlocks(doc, doc.Body)
	master := ""
	if len(doc.Sections) > 0 {
		s := doc.Sections[0]
		props := attr("fo:page-width", emu(int64(s.PageWTwips)*635)) + attr("fo:page-height", emu(int64(s.PageHTwips)*635))
		for i, side := range []string{"top", "right", "bottom", "left"} {
			props += attr("fo:margin-"+side, emu(int64(s.Margins[i])*635))
		}
		if s.Landscape {
			props += attr("style:print-orientation", "landscape")
		}
		master = `<office:automatic-styles><style:page-layout style:name="Page"><style:page-layout-properties` + props +
			`/></style:page-layout></office:automatic-styles><office:master-styles><style:master-page style:name="Standard" style:page-layout-name="Page"/></office:master-styles>`
	}
	return o.save(ctx, name, "text", master)
}

type textStyles struct {
	*output
	runs  map[docx.RunProps]string
	paras map[string]string
}

func newTextStyles(o *output) *textStyles {
	return &textStyles{output: o, runs: map[docx.RunProps]string{}, paras: map[string]string{}}
}

func (s *textStyles) runStyle(p docx.RunProps) string {
	if p == (docx.RunProps{}) {
		return ""
	}
	if name := s.runs[p]; name != "" {
		return name
	}
	name := "T" + strconv.Itoa(len(s.runs)+1)
	s.runs[p] = name
	var props string
	if p.Bold {
		props += attr("fo:font-weight", "bold")
	} else if p.BoldOff {
		props += attr("fo:font-weight", "normal")
	}
	if p.Italic {
		props += attr("fo:font-style", "italic")
	} else if p.ItalicOff {
		props += attr("fo:font-style", "normal")
	}
	if p.Strike {
		props += attr("style:text-line-through-style", "solid")
	}
	if p.Underline != "" {
		v := "solid"
		if p.Underline == "none" {
			v = "none"
		}
		props += attr("style:text-underline-style", v)
	}
	if p.SizeHalfPt > 0 {
		props += attr("fo:font-size", pt(float64(p.SizeHalfPt)/2))
	}
	props += attr("fo:font-family", p.FontASCII)
	if len(p.Color) == 6 {
		props += attr("fo:color", "#"+p.Color)
	}
	if len(p.Highlight) == 6 {
		props += attr("fo:background-color", "#"+p.Highlight)
	}
	fmt.Fprintf(&s.auto, `<style:style style:name="%s" style:family="text"><style:text-properties%s/></style:style>`, name, props)
	return name
}

func (s *textStyles) paragraphStyle(p docx.ParaProps) string {
	align := string(p.Align)
	if align == "both" {
		align = "justify"
	}
	props := attr("fo:text-align", align)
	for _, field := range []struct {
		attr  string
		value int
	}{
		{"margin-left", p.IndentLeftTwips}, {"margin-right", p.IndentRightTwips}, {"text-indent", p.IndentFirstTwips},
		{"margin-top", p.SpacingBeforeTwips}, {"margin-bottom", p.SpacingAfterTwips},
	} {
		if field.value != 0 {
			props += attr("fo:"+field.attr, pt(float64(field.value)/20))
		}
	}
	if p.PageBreakBefore {
		props += attr("fo:break-before", "page")
	}
	if props == "" {
		return ""
	}
	if name := s.paras[props]; name != "" {
		return name
	}
	name := "P" + strconv.Itoa(len(s.paras)+1)
	s.paras[props] = name
	fmt.Fprintf(&s.auto, `<style:style style:name="%s" style:family="paragraph"><style:paragraph-properties%s/></style:style>`, name, props)
	return name
}

func (s *textStyles) writeBlocks(doc *docx.Document, blocks []docx.Block) {
	for _, block := range blocks {
		switch b := block.(type) {
		case *docx.Paragraph:
			tag, level := "text:p", ""
			if b.Props.OutlineSet {
				tag, level = "text:h", attr("text:outline-level", strconv.Itoa(b.Props.OutlineLevel+1))
			}
			s.body.WriteString("<" + tag + attr("text:style-name", s.paragraphStyle(b.Props)) + level + ">")
			s.writeInlines(doc, b.Inlines)
			s.body.WriteString("</" + tag + ">")
		case *docx.Table:
			cols := len(b.Grid)
			for _, row := range b.Rows {
				n := 0
				for _, c := range row.Cells {
					n += max(1, c.GridSpan)
				}
				cols = max(cols, n)
			}
			fmt.Fprintf(&s.body, `<table:table><table:table-column table:number-columns-repeated="%d"/>`, max(1, cols))
			for _, row := range b.Rows {
				s.body.WriteString("<table:table-row>")
				for _, cell := range row.Cells {
					span := ""
					if cell.GridSpan > 1 {
						span = attr("table:number-columns-spanned", strconv.Itoa(cell.GridSpan))
					}
					s.body.WriteString("<table:table-cell" + span + ">")
					s.writeBlocks(doc, cell.Blocks)
					s.body.WriteString("</table:table-cell>")
					for i := 1; i < cell.GridSpan; i++ {
						s.body.WriteString("<table:covered-table-cell/>")
					}
				}
				s.body.WriteString("</table:table-row>")
			}
			s.body.WriteString("</table:table>")
		case *docx.SDT:
			s.writeBlocks(doc, b.Blocks)
		}
	}
}

func (s *textStyles) writeInlines(doc *docx.Document, items []docx.Inline) {
	for _, item := range items {
		switch v := item.(type) {
		case *docx.Run:
			s.body.WriteString(styledText(v.VisibleText(), s.runStyle(v.Props)))
		case *docx.Image:
			data := doc.ImageData(v)
			if name := s.picture(data, imageExt(data)); name != "" {
				fmt.Fprintf(&s.body, `<draw:frame text:anchor-type="as-char" svg:width="%s" svg:height="%s">%s</draw:frame>`, emu(v.WidthEMU), emu(v.HeightEMU), imageLink(name))
			}
		case *docx.Hyperlink:
			s.writeInlines(doc, v.Inlines)
		case *docx.Ins:
			s.writeInlines(doc, v.Inlines)
		case *docx.Field:
			s.writeInlines(doc, v.Inlines)
		}
	}
}

func styledText(value, styleName string) string {
	var out strings.Builder
	if styleName != "" {
		out.WriteString("<text:span" + attr("text:style-name", styleName) + ">")
	}
	for len(value) > 0 {
		index := strings.IndexAny(value, " \n\t")
		if index < 0 {
			out.WriteString(esc(value))
			break
		}
		out.WriteString(esc(value[:index]))
		value = value[index:]
		switch value[0] {
		case '\n':
			out.WriteString("<text:line-break/>")
		case '\t':
			out.WriteString("<text:tab/>")
		case ' ':
			n := len(value) - len(strings.TrimLeft(value, " "))
			fmt.Fprintf(&out, `<text:s text:c="%d"/>`, n)
			value = value[n-1:]
		}
		value = value[1:]
	}
	if styleName != "" {
		out.WriteString("</text:span>")
	}
	return out.String()
}

func imageLink(name string) string {
	return "<draw:image" + attr("xlink:href", name) + ` xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/>`
}
