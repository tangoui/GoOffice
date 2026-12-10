// Package smartart reads and edits a DrawingML diagram and its Office drawing cache.
package smartart

import (
	"cmp"
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

const (
	Namespace       = "http://schemas.openxmlformats.org/drawingml/2006/diagram"
	StrictNamespace = "http://purl.oclc.org/ooxml/drawingml/diagram"
	drawingNS       = "http://schemas.microsoft.com/office/drawing/2008/diagram"
)

type Diagram struct {
	RelID                      string
	layoutID, styleID, colorID string
	template                   Template
	data, drawing              *xmlx.Node
	dataPart, drawingPart      string
	// Some producers relate the drawing directly from the host part.
	drawingRel      opc.Rel
	drawingOwner    string
	diagramNS, a    string
	labels          []label
	presentationIDs map[string]string
	parents         map[string]string
}

type label struct {
	id, text string
	level    int
}

type Text struct {
	Value string
	Level int
}

type Shape struct {
	Transform         dml.Xfrm
	TextTransform     dml.Xfrm
	Properties, Style *xmlx.Node
	Text              *dml.TextBody
	Children          []Shape
}

// References identifies a diagram from the graphic data element.
func References(graphic *xmlx.Node) *xmlx.Node {
	uri := graphic.Get("", "uri")
	if uri != Namespace && uri != StrictNamespace {
		return nil
	}
	return graphic.Child(uri, "relIds")
}

func Read(pkg *opc.Package, owner, relNS string, ref *xmlx.Node) *Diagram {
	id := ref.Get(relNS, "dm")
	rel := related(pkg, owner, id, "/diagramData")
	dataPart := opc.Resolve(owner, rel.Target)
	data := readXML(pkg, dataPart)
	if !data.Is(Namespace, "dataModel") && !data.Is(StrictNamespace, "dataModel") {
		return nil
	}
	d := &Diagram{RelID: id, data: data, dataPart: dataPart, diagramNS: data.Namespace()}
	d.layoutID, d.styleID, d.colorID = ref.Get(relNS, "lo"), ref.Get(relNS, "qs"), ref.Get(relNS, "cs")
	if rel := related(pkg, owner, d.layoutID, "/diagramLayout"); rel.ID != "" {
		layout := readXML(pkg, opc.Resolve(owner, rel.Target))
		for _, pattern := range Templates() {
			if layout.Get("", "uniqueId") == templateID(pattern) {
				d.template = pattern
				break
			}
		}
	}
	if d.diagramNS == Namespace {
		d.a = dml.Namespace
	} else {
		d.a = dml.StrictNamespace
	}
	ext := data.Child(d.diagramNS, "extLst")
	for _, e := range ext.Elements(d.a, "ext") {
		meta := e.Child(drawingNS, "dataModelExt")
		if meta != nil {
			id := meta.Get("", "relId")
			d.drawingRel = related(pkg, owner, id, "/diagramDrawing")
			d.drawingOwner = owner
			if d.drawingRel.ID == "" {
				d.drawingRel = related(pkg, dataPart, id, "/diagramDrawing")
				d.drawingOwner = dataPart
			}
			break
		}
	}
	if d.drawingRel.ID == "" {
		d.drawingRel = related(pkg, owner, ref.Get(relNS, "dr"), "/diagramDrawing")
		d.drawingOwner = owner
	}
	d.drawingPart = opc.Resolve(d.drawingOwner, d.drawingRel.Target)
	if drawing := readXML(pkg, d.drawingPart); drawing.Is(drawingNS, "drawing") {
		d.drawing = drawing
	}
	d.index()
	return d
}

func readXML(pkg *opc.Package, name string) *xmlx.Node {
	if part := pkg.Part(name); part != nil {
		root, _ := xmlx.Parse(part.Data())
		return root
	}
	return nil
}

func related(pkg *opc.Package, owner, id, kind string) opc.Rel {
	if id != "" {
		for _, rel := range pkg.Rels(owner) {
			if rel.ID == id && !rel.External && strings.HasSuffix(rel.Type, kind) {
				return rel
			}
		}
	}
	return opc.Rel{}
}

func (d *Diagram) index() {
	points := d.data.Child(d.diagramNS, "ptLst").Elements(d.diagramNS, "pt")
	connections := d.data.Child(d.diagramNS, "cxnLst").Elements(d.diagramNS, "cxn")
	d.presentationIDs = make(map[string]string)
	var root string
	for _, point := range points {
		id := point.Get("", "modelId")
		switch point.Get("", "type") {
		case "doc":
			root = id
		case "pres":
			if target := point.Child(d.diagramNS, "prSet").Get("", "presAssocID"); target != "" {
				d.presentationIDs[id] = target
			}
		}
	}
	type edge struct {
		id    string
		order int
	}
	children := map[string][]edge{}
	d.parents = make(map[string]string)
	for _, c := range connections {
		source, target := c.Get("", "srcId"), c.Get("", "destId")
		switch c.Get("", "type") {
		case "", "parOf":
			d.parents[target] = source
			children[source] = append(children[source], edge{target, c.Int("", "srcOrd")})
		case "presOf":
			if d.presentationIDs[target] == "" {
				d.presentationIDs[target] = source
			}
		}
	}
	byID := make(map[string]*xmlx.Node)
	for _, point := range points {
		switch point.Get("", "type") {
		case "", "node", "asst":
			byID[point.Get("", "modelId")] = point
		}
	}
	seen := make(map[string]bool)
	var add func(string, int)
	add = func(id string, level int) {
		if seen[id] {
			return
		}
		seen[id] = true
		if point := byID[id]; point != nil {
			body := dml.ReadText(point.Child(d.diagramNS, "t"), d.a)
			d.labels = append(d.labels, label{id, body.PlainText(), level})
		}
		edges := children[id]
		slices.SortStableFunc(edges, func(a, b edge) int { return cmp.Compare(a.order, b.order) })
		for _, child := range edges {
			if byID[child.id] != nil {
				add(child.id, level+1)
			}
		}
	}
	if root != "" {
		add(root, -1)
	}
	for _, point := range points {
		if id := point.Get("", "modelId"); id != "" && byID[id] != nil {
			add(id, 0)
		}
	}
}

func (d *Diagram) Text() []Text {
	if d == nil {
		return nil
	}
	out := make([]Text, len(d.labels))
	for i, label := range d.labels {
		out[i] = Text{label.text, label.level}
	}
	return out
}

// Drawing returns the original Office geometry, when present.
func (d *Diagram) Drawing() (dml.Xfrm, []Shape) {
	if d == nil || d.drawing == nil {
		return dml.Xfrm{}, nil
	}
	tree := d.drawing.Child(drawingNS, "spTree")
	return dml.ReadXfrm(tree.Child(drawingNS, "grpSpPr").Child(d.a, "xfrm"), d.a), d.shapes(tree)
}

func (d *Diagram) shapes(tree *xmlx.Node) []Shape {
	if tree == nil {
		return nil
	}
	var shapes []Shape
	for i := range tree.Children {
		n := &tree.Children[i]
		switch {
		case n.Is(drawingNS, "sp"), n.Is(drawingNS, "cxnSp"):
			props := n.Child(drawingNS, "spPr")
			shapes = append(shapes, Shape{
				Transform: dml.ReadXfrm(props.Child(d.a, "xfrm"), d.a), Properties: props,
				Style: n.Child(drawingNS, "style"), Text: dml.ReadText(n.Child(drawingNS, "txBody"), d.a),
				TextTransform: dml.ReadXfrm(n.Child(drawingNS, "txXfrm"), d.a),
			})
		case n.Is(drawingNS, "grpSp"):
			props := n.Child(drawingNS, "grpSpPr")
			shapes = append(shapes, Shape{Transform: dml.ReadXfrm(props.Child(d.a, "xfrm"), d.a), Children: d.shapes(n)})
		}
	}
	return shapes
}

func (d *Diagram) DrawingNamespace() string { return d.a }

func (d *Diagram) below(child, ancestor string) bool {
	for range len(d.parents) {
		child = d.parents[child]
		if child == "" {
			return false
		}
		if child == ancestor {
			return true
		}
	}
	return false
}
