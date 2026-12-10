package pptx

import (
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/ooxml/xmlx"
)

func (p *Presentation) shapeMember(n *xmlx.Node) bool {
	return n.Kind == xmlx.Element && !n.Is(p.p, "nvGrpSpPr") && !n.Is(p.p, "grpSpPr") && !n.Is(p.p, "extLst")
}

func (p *Presentation) readShapes(tree *xmlx.Node, owner string) []Shape {
	if tree == nil {
		return nil
	}
	var shapes []Shape
	for i := range tree.Children {
		n := &tree.Children[i]
		if p.shapeMember(n) {
			shapes = append(shapes, p.readShape(n, owner))
		}
	}
	return shapes
}

func (p *Presentation) readShape(n *xmlx.Node, owner string) Shape {
	if n.Is(mcNS, "AlternateContent") {
		for _, choice := range n.Elements(mcNS, "Choice") {
			if child := choice.Child(p.p, "sp"); p.shapeEquation(child) != nil {
				shape := p.readShape(child, owner).(*SpShape)
				shape.equationWrapper = n
				return shape
			}
		}
	}
	id, name, ph := p.readIdentity(n)
	props := n.Child(p.p, "spPr")
	xfrm := dml.ReadXfrm(props.Child(p.a, "xfrm"), p.a)
	switch {
	case n.Is(p.p, "sp"), n.Is(p.p, "cxnSp"):
		_, cnv := p.shapeClick(n)
		click := cnv.Child(p.a, "hlinkClick")
		equation := p.shapeEquation(n)
		return &SpShape{OuterShadow: props.Child(p.a, "effectLst").Child(p.a, "outerShdw") != nil,
			ClickRelID: click.Get(p.r, "id"), ClickAction: click.Get("", "action"),
			ID: id, Name: name, Placeholder: ph, Xfrm: xfrm, Geom: props.Child(p.a, "prstGeom").Get("", "prst"),
			Fill: dml.ReadPaint(props, p.a), Line: dml.ReadPaint(props.Child(p.a, "ln"), p.a),
			Text: dml.ReadText(n.Child(p.p, "txBody"), p.a), source: n, Equation: equation, equationSource: equation}
	case n.Is(p.p, "pic"):
		blip := n.Child(p.p, "blipFill").Child(p.a, "blip")
		idRel, linked := dml.BlipReference(blip, p.r)
		return &Pic{ID: id, Name: name, Placeholder: ph, Xfrm: xfrm, RelID: idRel, Linked: linked, source: n}
	case n.Is(p.p, "graphicFrame"):
		graphic := n.Child(p.a, "graphic").Child(p.a, "graphicData")
		uri := graphic.Get("", "uri")
		frame := &GraphicFrame{ID: id, Name: name, Placeholder: ph, URI: uri, source: n,
			Xfrm: dml.ReadXfrm(n.Child(p.p, "xfrm"), p.a)}
		if refs := smartart.References(graphic); refs != nil {
			frame.SmartArt = smartart.Read(p.pkg, owner, p.r, refs)
		}
		if ole := graphic.Child(p.p, "oleObj"); ole.Child(p.p, "embed") != nil {
			blip := ole.Child(p.p, "pic").Child(p.p, "blipFill").Child(p.a, "blip")
			frame.RelID = ole.Get(p.r, "id")
			frame.Attachment = &Attachment{Name: ole.Get("", "name"), IconID: blip.Get(p.r, "embed"),
				ProgramID: ole.Get("", "progId")}
		}
		if tbl := graphic.Child(p.a, "tbl"); tbl != nil {
			frame.Table = p.readTable(tbl)
		}
		if strings.HasSuffix(uri, "/chart") {
			for _, c := range graphic.Children {
				if c.Is(uri, "chart") {
					frame.RelID = c.Get(p.r, "id")
					break
				}
			}
		}
		return frame
	case n.Is(p.p, "grpSp"):
		return &Group{ID: id, Name: name, Xfrm: dml.ReadXfrm(n.Child(p.p, "grpSpPr").Child(p.a, "xfrm"), p.a),
			Shapes: p.readShapes(n, owner), source: n}
	default:
		return &RawShape{ID: id, Node: *n}
	}
}

func (p *Presentation) readIdentity(n *xmlx.Node) (int, string, *PH) {
	for _, tag := range []string{"nvSpPr", "nvCxnSpPr", "nvPicPr", "nvGraphicFramePr", "nvGrpSpPr", "nvContentPartPr"} {
		if nv := n.Child(p.p, tag); nv != nil {
			cnv := nv.Child(p.p, "cNvPr")
			ph := nv.Child(p.p, "nvPr").Child(p.p, "ph")
			var placeholder *PH
			if ph != nil {
				kind := ph.Get("", "type")
				if kind == "" {
					kind = "obj"
				}
				placeholder = &PH{Type: kind, Index: ph.Int("", "idx"), Orient: ph.Get("", "orient"), Size: ph.Get("", "sz")}
			}
			return cnv.Int("", "id"), cnv.Get("", "name"), placeholder
		}
	}
	return 0, "", nil
}

func (p *Presentation) readTable(n *xmlx.Node) *Table {
	props := n.Child(p.a, "tblPr")
	t := &Table{FirstRow: dml.Flag(props.Get("", "firstRow")), Banded: dml.Flag(props.Get("", "bandRow"))}
	for _, col := range n.Child(p.a, "tblGrid").Elements(p.a, "gridCol") {
		t.ColumnWidthsEMU = append(t.ColumnWidthsEMU, col.Int64("", "w"))
	}
	for _, tr := range n.Elements(p.a, "tr") {
		row := TableRow{HeightEMU: tr.Int64("", "h"), source: tr}
		for _, tc := range tr.Elements(p.a, "tc") {
			row.Cells = append(row.Cells, TableCell{Fill: dml.ReadPaint(tc.Child(p.a, "tcPr"), p.a), Text: dml.ReadText(tc.Child(p.a, "txBody"), p.a), source: tc,
				GridSpan: max(1, tc.Int("", "gridSpan")), RowSpan: max(1, tc.Int("", "rowSpan")),
				HMerge: dml.Flag(tc.Get("", "hMerge")), VMerge: dml.Flag(tc.Get("", "vMerge"))})
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func find(n *xmlx.Node, ns, name string) *xmlx.Node {
	if n == nil || n.Kind != xmlx.Element {
		return nil
	}
	if n.Is(ns, name) {
		return n
	}
	for i := range n.Children {
		if out := find(&n.Children[i], ns, name); out != nil {
			return out
		}
	}
	return nil
}
