package odf

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/ooxml/xmlx"
)

func OpenPresentation(ctx context.Context, name string) (*pptx.Presentation, error) {
	return open(ctx, name, (*archive).presentation)
}

func (a *archive) presentation() (*pptx.Presentation, error) {
	body := a.body("presentation")
	if body == nil {
		return nil, fmt.Errorf("文件不包含 OpenDocument 演示文稿")
	}
	deck := pptx.New()
	layouts := map[string]*pptx.Layout{}
	budget := 1_000_000
	for _, m := range a.styles.Child(office, "master-styles").Elements(style, "master-page") {
		if len(layouts) >= 256 {
			return nil, fmt.Errorf("幻灯片母版数量超过限制")
		}
		name := m.Get(style, "name")
		layout, err := deck.ImportMaster(name, a.background(m), a.slideShapes(m, nil, &budget))
		if err != nil {
			return nil, err
		}
		layouts[name] = layout
		if len(layouts) == 1 {
			for _, page := range a.styles.Child(office, "automatic-styles").Elements(style, "page-layout") {
				if page.Get(style, "name") != m.Get(style, "page-layout-name") {
					continue
				}
				props := page.Child(style, "page-layout-properties")
				if w, h := length(props.Get(fo, "page-width")), length(props.Get(fo, "page-height")); w > 0 && h > 0 {
					deck.SlideWEMU, deck.SlideHEMU = w, h
				}
				break
			}
		}
	}
	for i, page := range body.Elements(draw, "page") {
		layout := layouts[page.Get(draw, "master-page-name")]
		if layout == nil {
			layout = deck.Layouts[4]
		}
		slide := deck.Slides[0]
		if i > 0 {
			slide = deck.AddSlide(layout, i)
		}
		slide.Layout = layout
		slide.Hidden = page.Get(presentation, "visibility") == "hidden"
		slide.Background = a.background(page)
		for _, shape := range a.slideShapes(page, slide, &budget) {
			slide.AddShape(shape)
		}
		if note := page.Child(presentation, "notes"); note != nil {
			var lines []string
			for _, f := range note.Elements(draw, "frame") {
				for _, p := range f.Child(draw, "text-box").Elements(textNS, "p") {
					lines = append(lines, a.paragraph(nil, p, &budget).Text())
				}
			}
			slide.Notes = strings.Join(lines, "\n")
		}
		slide.Touch()
		if budget <= 0 {
			return nil, fmt.Errorf("OpenDocument 演示文稿过于复杂")
		}
	}
	return deck, nil
}

func (a *archive) background(n *xmlx.Node) (paint dml.Paint) {
	a.properties("drawing-page", n.Get(draw, "style-name"), "drawing-page-properties", func(p *xmlx.Node) {
		if value := p.Get(draw, "fill-color"); value != "" {
			paint = solid(value)
		}
	})
	return paint
}

func solid(value string) dml.Paint {
	if len(value) == 7 && value[0] == '#' {
		return dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "srgbClr", Value: value[1:]}}
	}
	return dml.Paint{}
}

func (a *archive) slideShapes(root *xmlx.Node, slide *pptx.Slide, budget *int) []pptx.Shape {
	var shapes []pptx.Shape
	var visit func(*xmlx.Node, int)
	visit = func(n *xmlx.Node, depth int) {
		if depth > 64 {
			*budget = 0
			return
		}
		for i := range n.Children {
			if *budget <= 0 {
				return
			}
			*budget--
			shape := &n.Children[i]
			if shape.Namespace() != draw {
				continue
			}
			x := dml.Xfrm{OffX: length(shape.Get(svg, "x")), OffY: length(shape.Get(svg, "y")),
				ExtCX: length(shape.Get(svg, "width")), ExtCY: length(shape.Get(svg, "height"))}
			if shape.Is(draw, "g") {
				visit(shape, depth+1)
				continue
			}
			name := shape.Get(draw, "name")
			geom := shape.Name.Local
			switch geom {
			case "frame":
				if img := shape.Child(draw, "image"); img != nil {
					if slide != nil {
						if data, _, err := a.picture(img.Get(xlink, "href")); err == nil {
							_, _ = slide.AddPicture(data, name, x)
						}
					}
					continue
				}
				if tbl := shape.Child(tableNS, "table"); tbl != nil {
					shapes = append(shapes, &pptx.GraphicFrame{Name: name, Xfrm: x, Table: a.slideTable(tbl, x, budget)})
					continue
				}
				shape = shape.Child(draw, "text-box")
				if shape == nil {
					continue
				}
				geom = "rect"
			case "ellipse", "circle":
				geom = "ellipse"
			case "custom-shape", "rect", "line":
				if geom == "custom-shape" {
					geom = shape.Child(draw, "enhanced-geometry").Get(draw, "type")
					switch geom {
					case "rectangle":
						geom = "rect"
					case "":
						geom = "rect"
					}
				}
			default:
				continue
			}
			sp := &pptx.SpShape{Name: name, Xfrm: x, Geom: geom, Text: a.slideText(shape, budget)}
			a.properties("graphic", n.Children[i].Get(draw, "style-name"), "graphic-properties", func(p *xmlx.Node) {
				if v := p.Get(draw, "fill"); v == "none" {
					sp.Fill = dml.Paint{Kind: "noFill"}
				} else if v == "solid" {
					sp.Fill = solid(p.Get(draw, "fill-color"))
				}
				if p.Get(draw, "stroke") == "solid" {
					sp.Line = solid(p.Get(svg, "stroke-color"))
					sp.Line.WidthEMU = length(p.Get(svg, "stroke-width"))
				}
			})
			shapes = append(shapes, sp)
		}
	}
	visit(root, 0)
	return shapes
}

func (a *archive) slideText(root *xmlx.Node, budget *int) *dml.TextBody {
	var paragraphs []dml.Para
	for i := range root.Children {
		n := &root.Children[i]
		if !n.Is(textNS, "p") && !n.Is(textNS, "h") {
			continue
		}
		p := a.paragraph(nil, n, budget)
		out := dml.Para{Align: slideAlign(p.Props.Align)}
		for _, item := range p.Inlines {
			if r, ok := item.(*docx.Run); ok {
				props := r.Props
				run := dml.Run{Font: props.FontASCII, Bold: props.Bold, Italic: props.Italic,
					SizeHundredthPt: props.SizeHalfPt * 50}
				if props.Color != "" {
					run.Color = dml.Color{Kind: "srgbClr", Value: props.Color}
				}
				if props.Underline != "" && props.Underline != "none" {
					run.Underline = "sng"
				}
				if props.Strike {
					run.Strike = "sngStrike"
				}
				for i, part := range strings.Split(r.VisibleText(), "\n") {
					if i > 0 {
						out.Runs = append(out.Runs, dml.Run{Kind: "br"})
					}
					run.Text = part
					out.Runs = append(out.Runs, run)
				}
			}
		}
		paragraphs = append(paragraphs, out)
	}
	if len(paragraphs) == 0 {
		return nil
	}
	return &dml.TextBody{Paras: paragraphs}
}

func slideAlign(s docx.Align) string {
	switch s {
	case "center":
		return "ctr"
	case "right":
		return "r"
	case "left":
		return "l"
	case "both":
		return "just"
	}
	return ""
}

func (a *archive) slideTable(n *xmlx.Node, x dml.Xfrm, budget *int) *pptx.Table {
	table := &pptx.Table{}
	sourceRows := rows(n)
	for _, r := range sourceRows {
		row := pptx.TableRow{HeightEMU: x.ExtCY / int64(len(sourceRows))}
		for _, c := range r.Elements(tableNS, "table-cell") {
			*budget--
			if *budget <= 0 {
				return table
			}
			row.Cells = append(row.Cells, pptx.TableCell{Text: a.slideText(c, budget), GridSpan: max(1, c.Int(tableNS, "number-columns-spanned"))})
		}
		if len(row.Cells) > len(table.ColumnWidthsEMU) {
			table.ColumnWidthsEMU = make([]int64, len(row.Cells))
		}
		table.Rows = append(table.Rows, row)
	}
	for i := range table.ColumnWidthsEMU {
		table.ColumnWidthsEMU[i] = x.ExtCX / int64(len(table.ColumnWidthsEMU))
	}
	return table
}

func SavePresentation(ctx context.Context, name string, deck *pptx.Presentation) error {
	o := new(output)
	t := newTextStyles(o)
	var masterXML strings.Builder
	masterIDs := map[*pptx.Master]string{}
	masterXML.WriteString(`<office:automatic-styles><style:page-layout style:name="Page"><style:page-layout-properties` +
		attr("fo:page-width", emu(deck.SlideWEMU)) + attr("fo:page-height", emu(deck.SlideHEMU)) +
		`/></style:page-layout></office:automatic-styles><office:master-styles>`)
	for _, master := range deck.Masters {
		id := fmt.Sprintf("Master%d", len(masterIDs)+1)
		masterIDs[master] = id
		masterXML.WriteString("<style:master-page" + attr("style:name", id) + attr("style:display-name", master.Name) +
			` style:page-layout-name="Page"` + attr("draw:style-name", t.pageStyle(master.Background, true)) + ">")
		t.writeSlides(&masterXML, deck, nil, master.Shapes, master.PartName)
		masterXML.WriteString("</style:master-page>")
	}
	masterXML.WriteString("</office:master-styles>")
	for i, s := range deck.Slides {
		if err := ctx.Err(); err != nil {
			return err
		}
		master := ""
		if s.Layout != nil {
			master = masterIDs[s.Layout.Master]
		}
		visibility := ""
		if s.Hidden {
			visibility = attr("presentation:visibility", "hidden")
		}
		o.body.WriteString("<draw:page" + attr("draw:name", "Slide "+strconv.Itoa(i+1)) + attr("draw:master-page-name", master) +
			attr("draw:style-name", t.pageStyle(s.Background, false)) + visibility + ">")
		t.writeSlides(&o.body, deck, s, s.Shapes, "")
		if s.Notes != "" {
			o.body.WriteString("<presentation:notes><draw:frame><draw:text-box>")
			for _, line := range strings.Split(s.Notes, "\n") {
				o.body.WriteString("<text:p>" + styledText(line, "") + "</text:p>")
			}
			o.body.WriteString("</draw:text-box></draw:frame></presentation:notes>")
		}
		o.body.WriteString("</draw:page>")
	}
	return o.save(ctx, name, "presentation", masterXML.String())
}

func (s *textStyles) pageStyle(paint dml.Paint, named bool) string {
	if paint.Color.Kind != "srgbClr" || paint.Color.Value == "" {
		return ""
	}
	spec := `<style:drawing-page-properties draw:fill="solid"` + attr("draw:fill-color", "#"+paint.Color.Value) + "/>"
	key := strconv.FormatBool(named) + spec
	if name := s.paras[key]; name != "" {
		return name
	}
	name := fmt.Sprintf("PageStyle%d", len(s.paras)+1)
	s.paras[key] = name
	out := &s.auto
	if named {
		out = &s.named
	}
	out.WriteString("<style:style" + attr("style:name", name) + ` style:family="drawing-page">` + spec + "</style:style>")
	return name
}

func (s *textStyles) writeSlides(dst *strings.Builder, deck *pptx.Presentation, slide *pptx.Slide, shapes []pptx.Shape, part string) {
	for _, shape := range shapes {
		switch v := shape.(type) {
		case *pptx.SpShape:
			tag := "draw:rect"
			if v.Geom == "ellipse" {
				tag = "draw:ellipse"
			}
			dst.WriteString("<" + tag + coordinates(v.Name, v.Xfrm) + attr("draw:style-name", s.graphicStyle(v.Fill, v.Line)) + ">")
			s.writeSlideText(dst, v.Text)
			dst.WriteString("</" + tag + ">")
		case *pptx.Pic:
			data, _ := deck.ImageData(slide, v.RelID)
			if slide == nil {
				data = deck.PictureData(part, v.RelID)
			}
			if name := s.picture(data, imageExt(data)); name != "" {
				dst.WriteString("<draw:frame" + coordinates(v.Name, v.Xfrm) + ">" + imageLink(name) + "</draw:frame>")
			}
		case *pptx.GraphicFrame:
			if v.Table == nil {
				continue
			}
			dst.WriteString("<draw:frame" + coordinates(v.Name, v.Xfrm) + "><table:table>")
			for _, row := range v.Table.Rows {
				dst.WriteString("<table:table-row>")
				for _, c := range row.Cells {
					dst.WriteString("<table:table-cell>")
					s.writeSlideText(dst, c.Text)
					dst.WriteString("</table:table-cell>")
				}
				dst.WriteString("</table:table-row>")
			}
			dst.WriteString("</table:table></draw:frame>")
		case *pptx.Group:
			s.writeSlides(dst, deck, slide, v.Shapes, part)
		}
	}
}

func coordinates(name string, x dml.Xfrm) string {
	return attr("draw:name", name) + attr("svg:x", emu(x.OffX)) + attr("svg:y", emu(x.OffY)) +
		attr("svg:width", emu(x.ExtCX)) + attr("svg:height", emu(x.ExtCY))
}

func (s *textStyles) graphicStyle(fill, line dml.Paint) string {
	props := ` draw:fill="none" draw:stroke="none"`
	if fill.Kind == "solidFill" && fill.Color.Kind == "srgbClr" {
		props = ` draw:fill="solid"` + attr("draw:fill-color", "#"+fill.Color.Value) + ` draw:stroke="none"`
	}
	if line.Kind == "solidFill" && line.Color.Kind == "srgbClr" {
		props = strings.Replace(props, `draw:stroke="none"`, `draw:stroke="solid"`, 1) +
			attr("svg:stroke-color", "#"+line.Color.Value) + attr("svg:stroke-width", emu(line.WidthEMU))
	}
	if name := s.paras[props]; name != "" {
		return name
	}
	name := fmt.Sprintf("Graphic%d", len(s.paras)+1)
	s.paras[props] = name
	s.auto.WriteString("<style:style" + attr("style:name", name) + ` style:family="graphic"><style:graphic-properties` + props + "/></style:style>")
	return name
}

func (s *textStyles) writeSlideText(dst *strings.Builder, body *dml.TextBody) {
	if body == nil {
		return
	}
	for _, p := range body.Paras {
		align := map[string]docx.Align{"ctr": "center", "r": "right", "l": "left", "just": "both"}[p.Align]
		dst.WriteString("<text:p" + attr("text:style-name", s.paragraphStyle(docx.ParaProps{Align: align})) + ">")
		for _, run := range p.Runs {
			if run.Kind == "br" {
				dst.WriteString("<text:line-break/>")
				continue
			}
			props := docx.RunProps{FontASCII: run.Font, SizeHalfPt: (run.SizeHundredthPt + 25) / 50, Bold: run.Bold,
				Italic: run.Italic, Strike: run.Strike != "" && run.Strike != "noStrike", Underline: run.Underline}
			if run.Color.Kind == "srgbClr" {
				props.Color = run.Color.Value
			}
			dst.WriteString(styledText(run.Text, s.runStyle(props)))
		}
		dst.WriteString("</text:p>")
	}
}
