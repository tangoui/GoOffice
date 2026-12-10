package pptx

import (
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

func (p *Presentation) node(parent *xmlx.Node, tag string) xmlx.Node {
	return xmlx.NewElement(parent, p.p, "p", tag)
}

func (p *Presentation) writeShapes(tree *xmlx.Node, shapes []Shape) xmlx.Node {
	items := make([]xmlx.Node, 0, len(shapes))
	for _, shape := range shapes {
		items = append(items, p.writeShape(tree, shape))
	}
	if !slices.ContainsFunc(tree.Children, func(n xmlx.Node) bool { return p.shapeMember(&n) }) {
		out := *tree
		insert := len(tree.Children)
		for i := range tree.Children {
			if tree.Children[i].Is(p.p, "extLst") {
				insert = i
				break
			}
		}
		out.Children = slices.Insert(slices.Clone(tree.Children), insert, items...)
		return out
	}
	return dml.ReplaceElements(tree, p.shapeMember, items)
}

func (p *Presentation) writeShape(parent *xmlx.Node, shape Shape) xmlx.Node {
	switch v := shape.(type) {
	case *SpShape:
		if v.Equation != nil {
			return p.writeEquationShape(parent, v)
		}
		return p.writeSp(parent, v)
	case *Pic:
		return p.writePic(parent, v)
	case *GraphicFrame:
		return p.writeGraphic(parent, v)
	case *Group:
		return p.writeGroup(parent, v)
	case *RawShape:
		n := v.Node
		p.patchRawShapeID(&n, v.ID)
		return n
	}
	panic("unknown shape")
}

func (p *Presentation) addIdentity(parent *xmlx.Node, nvTag, cnvTag string, id int, name string) {
	nv := p.node(parent, nvTag)
	cnv := p.node(&nv, "cNvPr")
	cnv.SetAttr("", "", "id", strconv.Itoa(id))
	cnv.SetAttr("", "", "name", name)
	nv.Children = []xmlx.Node{cnv, p.node(&nv, cnvTag), p.node(&nv, "nvPr")}
	parent.Children = append(parent.Children, nv)
}

func (p *Presentation) patchRawShapeID(n *xmlx.Node, id int) {
	oldID, _, _ := p.readIdentity(n)
	if oldID == id {
		return
	}
	nv := n.Child(p.p, "nvContentPartPr")
	if cnv := nv.Child(p.p, "cNvPr"); cnv != nil {
		properties := *nv
		updated := *cnv
		dml.SetInt(&updated, "id", int64(oldID), int64(id))
		dml.ReplaceChild(&properties, cnv, updated)
		dml.ReplaceChild(n, nv, properties)
	}
}

func (p *Presentation) patchIdentity(n *xmlx.Node, id int, name string, ph *PH) {
	for _, tag := range []string{"nvSpPr", "nvCxnSpPr", "nvPicPr", "nvGraphicFramePr", "nvGrpSpPr", "nvContentPartPr"} {
		orig := n.Child(p.p, tag)
		if orig == nil {
			continue
		}
		nv := *orig
		if before := orig.Child(p.p, "cNvPr"); before != nil {
			props := *before
			dml.SetInt(&props, "id", before.Int64("", "id"), int64(id))
			if !n.Is(p.p, "contentPart") {
				dml.SetString(&props, "name", before.Get("", "name"), name)
			}
			dml.ReplaceChild(&nv, before, props)
		}
		if properties := nv.Child(p.p, "nvPr"); properties != nil {
			app := *properties
			old := app.Child(p.p, "ph")
			if ph == nil {
				dml.RemoveChild(&app, old)
			} else {
				item := dml.Element(&app, old, p.p, "p", "ph")
				kind := item.Get("", "type")
				if !(kind == "" && ph.Type == "obj") {
					dml.SetString(&item, "type", kind, ph.Type)
				}
				dml.SetInt(&item, "idx", item.Int64("", "idx"), int64(ph.Index))
				dml.SetString(&item, "orient", item.Get("", "orient"), ph.Orient)
				dml.SetString(&item, "sz", item.Get("", "sz"), ph.Size)
				if old == nil {
					dml.InsertBefore(&app, item, func(n *xmlx.Node) bool { return n.Kind == xmlx.Element })
				} else {
					dml.ReplaceChild(&app, old, item)
				}
			}
			dml.ReplaceChild(&nv, properties, app)
		}
		dml.ReplaceChild(n, orig, nv)
		return
	}
}

func (p *Presentation) patchXfrm(props *xmlx.Node, ns, prefix string, transform dml.Xfrm, group, required bool) {
	old := props.Child(ns, "xfrm")
	if old == nil && transform == (dml.Xfrm{}) && !required {
		return
	}
	if old != nil && dml.ReadXfrm(old, p.a) == transform {
		return
	}
	x := dml.Element(props, old, ns, prefix, "xfrm")
	dml.WriteXfrm(&x, p.a, transform, group)
	if old != nil {
		dml.ReplaceChild(props, old, x)
	} else {
		dml.InsertBefore(props, x, func(n *xmlx.Node) bool { return n.Kind == xmlx.Element })
	}
}

func (p *Presentation) writeSp(parent *xmlx.Node, s *SpShape) xmlx.Node {
	n := dml.Element(parent, s.source, p.p, "p", "sp")
	if s.source == nil {
		p.addIdentity(&n, "nvSpPr", "cNvSpPr", s.ID, s.Name)
	}
	p.patchIdentity(&n, s.ID, s.Name, s.Placeholder)
	p.patchShapeClick(&n, s)
	oldProps := n.Child(p.p, "spPr")
	props := dml.Element(&n, oldProps, p.p, "p", "spPr")
	p.patchXfrm(&props, p.a, "a", s.Xfrm, false, false)
	oldGeom := props.Child(p.a, "prstGeom")
	if before := oldGeom.Get("", "prst"); before != s.Geom {
		if s.Geom == "" {
			dml.RemoveChild(&props, oldGeom)
		} else {
			geom := dml.Element(&props, oldGeom, p.a, "a", "prstGeom")
			geom.SetAttr("", "", "prst", s.Geom)
			if oldGeom == nil {
				geom.Children = append(geom.Children, xmlx.NewElement(&geom, p.a, "a", "avLst"))
				dml.RemoveChild(&props, props.Child(p.a, "custGeom"))
				dml.InsertBefore(&props, geom, func(n *xmlx.Node) bool { return n.Kind == xmlx.Element && !n.Is(p.a, "xfrm") })
			} else {
				dml.ReplaceChild(&props, oldGeom, geom)
			}
		}
	}
	if s.Fill != dml.ReadPaint(&props, p.a) {
		old := dml.FindFill(&props, p.a)
		dml.WritePaint(&props, p.a, s.Fill)
		if old == nil {
			if item := dml.FindFill(&props, p.a); item != nil {
				fill := *item
				dml.RemoveChild(&props, item)
				dml.InsertBefore(&props, fill, func(n *xmlx.Node) bool {
					return n.Kind == xmlx.Element && !n.Is(p.a, "xfrm") && !n.Is(p.a, "prstGeom") && !n.Is(p.a, "custGeom")
				})
			}
		}
	}
	oldLine := props.Child(p.a, "ln")
	if s.Line != dml.ReadPaint(oldLine, p.a) {
		if s.Line == (dml.Paint{}) {
			dml.RemoveChild(&props, oldLine)
		} else {
			line := dml.Element(&props, oldLine, p.a, "a", "ln")
			dml.WritePaint(&line, p.a, s.Line)
			if oldLine != nil {
				dml.ReplaceChild(&props, oldLine, line)
			} else {
				dml.InsertBefore(&props, line, func(n *xmlx.Node) bool {
					return n.Is(p.a, "effectLst") || n.Is(p.a, "effectDag") || n.Is(p.a, "scene3d") || n.Is(p.a, "sp3d") || n.Is(p.a, "extLst")
				})
			}
		}
	}
	p.patchShadow(&props, s.OuterShadow)
	dml.ReplaceChild(&n, oldProps, props)
	oldText := n.Child(p.p, "txBody")
	if s.Text == nil {
		dml.RemoveChild(&n, oldText)
	} else {
		text := dml.Element(&n, oldText, p.p, "p", "txBody")
		text = dml.WriteText(&text, p.a, s.Text)
		if oldText != nil {
			dml.ReplaceChild(&n, oldText, text)
		} else {
			dml.InsertBefore(&n, text, func(n *xmlx.Node) bool { return n.Is(p.p, "extLst") })
		}
	}
	return n
}

func (p *Presentation) writePic(parent *xmlx.Node, pic *Pic) xmlx.Node {
	n := dml.Element(parent, pic.source, p.p, "p", "pic")
	if pic.source == nil {
		p.addIdentity(&n, "nvPicPr", "cNvPicPr", pic.ID, pic.Name)
	}
	p.patchIdentity(&n, pic.ID, pic.Name, pic.Placeholder)
	oldFill := n.Child(p.p, "blipFill")
	fill := dml.Element(&n, oldFill, p.p, "p", "blipFill")
	oldBlip := fill.Child(p.a, "blip")
	blip := dml.Element(&fill, oldBlip, p.a, "a", "blip")
	previousID, linked := dml.BlipReference(oldBlip, p.r)
	if previousID != pic.RelID || linked != pic.Linked {
		attr, other := "embed", "link"
		if pic.Linked {
			attr, other = other, attr
		}
		blip.DelAttr(p.r, other)
		if pic.RelID != "" {
			blip.SetAttr(p.r, "r", attr, pic.RelID)
		} else {
			blip.DelAttr(p.r, attr)
		}
	}
	if oldBlip != nil {
		dml.ReplaceChild(&fill, oldBlip, blip)
	} else {
		fill.Children = append([]xmlx.Node{blip}, fill.Children...)
	}
	if pic.cropOverride != nil {
		old := fill.Child(p.a, "srcRect")
		src := dml.Element(&fill, old, p.a, "a", "srcRect")
		for i, key := range []string{"l", "t", "r", "b"} {
			src.SetAttr("", "", key, strconv.Itoa(pic.cropOverride[i]))
		}
		if old != nil {
			dml.ReplaceChild(&fill, old, src)
		} else {
			dml.InsertBefore(&fill, src, func(n *xmlx.Node) bool { return n.Is(p.a, "tile") || n.Is(p.a, "stretch") })
		}
	}
	if oldFill == nil {
		stretch := xmlx.NewElement(&fill, p.a, "a", "stretch")
		stretch.Children = append(stretch.Children, xmlx.NewElement(&stretch, p.a, "a", "fillRect"))
		fill.Children = append(fill.Children, stretch)
	}
	dml.ReplaceChild(&n, oldFill, fill)
	oldProps := n.Child(p.p, "spPr")
	props := dml.Element(&n, oldProps, p.p, "p", "spPr")
	p.patchXfrm(&props, p.a, "a", pic.Xfrm, false, false)
	if oldProps == nil {
		geom := xmlx.NewElement(&props, p.a, "a", "prstGeom")
		geom.SetAttr("", "", "prst", "rect")
		geom.Children = append(geom.Children, xmlx.NewElement(&geom, p.a, "a", "avLst"))
		props.Children = append(props.Children, geom)
	}
	dml.ReplaceChild(&n, oldProps, props)
	return n
}

func (p *Presentation) writeGroup(parent *xmlx.Node, g *Group) xmlx.Node {
	n := dml.Element(parent, g.source, p.p, "p", "grpSp")
	if g.source == nil {
		p.addIdentity(&n, "nvGrpSpPr", "cNvGrpSpPr", g.ID, g.Name)
	}
	p.patchIdentity(&n, g.ID, g.Name, nil)
	orig := n.Child(p.p, "grpSpPr")
	pr := dml.Element(&n, orig, p.p, "p", "grpSpPr")
	p.patchXfrm(&pr, p.a, "a", g.Xfrm, true, false)
	dml.ReplaceChild(&n, orig, pr)
	return p.writeShapes(&n, g.Shapes)
}

func (p *Presentation) writeGraphic(parent *xmlx.Node, g *GraphicFrame) xmlx.Node {
	n := dml.Element(parent, g.source, p.p, "p", "graphicFrame")
	if g.source == nil {
		p.addIdentity(&n, "nvGraphicFramePr", "cNvGraphicFramePr", g.ID, g.Name)
	}
	p.patchIdentity(&n, g.ID, g.Name, g.Placeholder)
	oldX := n.Child(p.p, "xfrm")
	x := dml.Element(&n, oldX, p.p, "p", "xfrm")
	dml.WriteXfrm(&x, p.a, g.Xfrm, false)
	if oldX == nil {
		for _, tag := range []string{"off", "ext"} {
			if x.Child(p.a, tag) == nil {
				sub := xmlx.NewElement(&x, p.a, "a", tag)
				first, second := "x", "y"
				if tag == "ext" {
					first, second = "cx", "cy"
				}
				sub.SetAttr("", "", first, "0")
				sub.SetAttr("", "", second, "0")
				if tag == "off" {
					x.Children = append([]xmlx.Node{sub}, x.Children...)
				} else {
					x.Children = append(x.Children, sub)
				}
			}
		}
	}
	dml.ReplaceChild(&n, oldX, x)
	oldGraphic := n.Child(p.a, "graphic")
	graphic := dml.Element(&n, oldGraphic, p.a, "a", "graphic")
	oldData := graphic.Child(p.a, "graphicData")
	data := dml.Element(&graphic, oldData, p.a, "a", "graphicData")
	uri := g.URI
	oldTable := data.Child(p.a, "tbl")
	if g.Table != nil {
		if uri == "" {
			uri = "http://schemas.openxmlformats.org/drawingml/2006/table"
		}
		table := dml.Element(&data, oldTable, p.a, "a", "tbl")
		table = p.writeTable(&table, g.Table)
		dml.ReplaceChild(&data, oldTable, table)
	} else {
		dml.RemoveChild(&data, oldTable)
	}
	if chart := data.Child(uri, "chart"); chart != nil || (g.RelID != "" && slices.Contains([]string{
		"http://schemas.openxmlformats.org/drawingml/2006/chart", "http://purl.oclc.org/ooxml/drawingml/chart",
	}, uri)) {
		updated := dml.Element(&data, chart, uri, "c", "chart")
		if updated.Get(p.r, "id") != g.RelID {
			if g.RelID == "" {
				updated.DelAttr(p.r, "id")
			} else {
				updated.SetAttr(p.r, "r", "id", g.RelID)
			}
		}
		dml.ReplaceChild(&data, chart, updated)
	}
	if g.SmartArt != nil {
		dml.SetString(&data, "uri", data.Get("", "uri"), uri)
		g.SmartArt.UpdateGraphic(&data, p.r)
	}
	if g.Attachment != nil {
		p.writeAttachment(&data, g)
	}
	dml.SetString(&data, "uri", data.Get("", "uri"), uri)
	dml.ReplaceChild(&graphic, oldData, data)
	dml.ReplaceChild(&n, oldGraphic, graphic)
	return n
}

func (p *Presentation) writeTable(table *xmlx.Node, t *Table) xmlx.Node {
	n := *table
	oldProps := n.Child(p.a, "tblPr")
	if t.FirstRow != dml.Flag(oldProps.Get("", "firstRow")) || t.Banded != dml.Flag(oldProps.Get("", "bandRow")) {
		props := dml.Element(&n, oldProps, p.a, "a", "tblPr")
		dml.SetBool(&props, "firstRow", dml.Flag(oldProps.Get("", "firstRow")), t.FirstRow)
		dml.SetBool(&props, "bandRow", dml.Flag(oldProps.Get("", "bandRow")), t.Banded)
		if oldProps != nil {
			dml.ReplaceChild(&n, oldProps, props)
		} else {
			n.Children = append([]xmlx.Node{props}, n.Children...)
		}
	}
	oldGrid := n.Child(p.a, "tblGrid")
	grid := dml.Element(&n, oldGrid, p.a, "a", "tblGrid")
	cols := grid.Elements(p.a, "gridCol")
	columns := make([]xmlx.Node, 0, len(t.ColumnWidthsEMU))
	for i, width := range t.ColumnWidthsEMU {
		var old *xmlx.Node
		if i < len(cols) {
			old = cols[i]
		}
		col := dml.Element(&grid, old, p.a, "a", "gridCol")
		if old == nil || old.Int64("", "w") != width {
			col.SetAttr("", "", "w", strconv.FormatInt(width, 10))
		}
		columns = append(columns, col)
	}
	grid = dml.ReplaceElements(&grid, func(n *xmlx.Node) bool { return n.Is(p.a, "gridCol") }, columns)
	dml.ReplaceChild(&n, oldGrid, grid)
	rows := make([]xmlx.Node, 0, len(t.Rows))
	for _, r := range t.Rows {
		row := dml.Element(&n, r.source, p.a, "a", "tr")
		if r.source == nil || row.Int64("", "h") != r.HeightEMU {
			row.SetAttr("", "", "h", strconv.FormatInt(r.HeightEMU, 10))
		}
		cells := make([]xmlx.Node, 0, len(r.Cells))
		for _, c := range r.Cells {
			cell := dml.Element(&row, c.source, p.a, "a", "tc")
			dml.SetInt(&cell, "gridSpan", int64(max(1, cell.Int("", "gridSpan"))), int64(max(1, c.GridSpan)))
			dml.SetInt(&cell, "rowSpan", int64(max(1, cell.Int("", "rowSpan"))), int64(max(1, c.RowSpan)))
			dml.SetBool(&cell, "hMerge", dml.Flag(cell.Get("", "hMerge")), c.HMerge)
			dml.SetBool(&cell, "vMerge", dml.Flag(cell.Get("", "vMerge")), c.VMerge)
			oldText := cell.Child(p.a, "txBody")
			if c.Text != nil || oldText == nil {
				text := dml.Element(&cell, oldText, p.a, "a", "txBody")
				value := c.Text
				if value == nil {
					value = &dml.TextBody{}
				}
				text = dml.WriteText(&text, p.a, value)
				if oldText != nil {
					dml.ReplaceChild(&cell, oldText, text)
				} else {
					cell.Children = append([]xmlx.Node{text}, cell.Children...)
				}
			}
			oldProps := cell.Child(p.a, "tcPr")
			if c.Fill != dml.ReadPaint(oldProps, p.a) {
				props := dml.Element(&cell, oldProps, p.a, "a", "tcPr")
				dml.WritePaint(&props, p.a, c.Fill)
				dml.ReplaceChild(&cell, oldProps, props)
			}
			cells = append(cells, cell)
		}
		rows = append(rows, dml.ReplaceElements(&row, func(n *xmlx.Node) bool { return n.Is(p.a, "tc") }, cells))
	}
	return dml.ReplaceElements(&n, func(n *xmlx.Node) bool { return n.Is(p.a, "tr") }, rows)
}

func (p *Presentation) patchShadow(props *xmlx.Node, enabled bool) {
	old := props.Child(p.a, "effectLst")
	shadow := old.Child(p.a, "outerShdw")
	if enabled == (shadow != nil) {
		return
	}
	effects := dml.Element(props, old, p.a, "a", "effectLst")
	if !enabled {
		dml.RemoveChild(&effects, shadow)
	} else {
		n := xmlx.NewElement(&effects, p.a, "a", "outerShdw")
		n.SetAttr("", "", "blurRad", "45720")
		n.SetAttr("", "", "dist", "38100")
		n.SetAttr("", "", "dir", "5400000")
		col := xmlx.NewElement(&n, p.a, "a", "srgbClr")
		col.SetAttr("", "", "val", "000000")
		alpha := xmlx.NewElement(&col, p.a, "a", "alpha")
		alpha.SetAttr("", "", "val", "30000")
		col.Children = []xmlx.Node{alpha}
		n.Children = []xmlx.Node{col}
		effects.Children = append(effects.Children, n)
	}
	dml.ReplaceChild(props, old, effects)
}
