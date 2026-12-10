package smartart

import (
	"errors"
	"path"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

type Template string

const (
	List      Template = "list"
	Process   Template = "process"
	Cycle     Template = "cycle"
	Hierarchy Template = "hierarchy"
	MaxNodes           = 12
)

const (
	diagramContentType  = "application/vnd.openxmlformats-officedocument.drawingml."
	drawingContentType  = "application/vnd.ms-office.drawingml.diagramDrawing+xml"
	drawingRelationship = "http://schemas.microsoft.com/office/2007/relationships/diagramDrawing"
	templatePrefix      = "urn:onepage-office:smartart:"
)

func Templates() []Template { return []Template{List, Process, Cycle, Hierarchy} }

func templateID(pattern Template) string { return templatePrefix + "layout:" + string(pattern) }

func (d *Diagram) Template() Template { return d.template }
func (d *Diagram) Namespace() string  { return d.diagramNS }

// Create writes the data model, layout, quick style, colors and cached drawing.
func Create(pkg *opc.Package, owner, relNS, drawing string, pattern Template, values []string) (*Diagram, error) {
	switch pattern {
	case List, Process, Cycle, Hierarchy:
	default:
		return nil, errors.New("unknown SmartArt layout")
	}
	if len(values) == 0 || len(values) > MaxNodes || pkg.Part(owner) == nil {
		return nil, errors.New("invalid SmartArt node count or slide")
	}
	ns := Namespace
	if drawing == dml.StrictNamespace {
		ns = StrictNamespace
	}
	d := &Diagram{template: pattern, diagramNS: ns, a: drawing}
	folder := path.Join(path.Dir(path.Dir(owner)), "diagrams")
	save := func(stem, content string, root *xmlx.Node) (string, error) {
		data, err := encode(root)
		if err != nil {
			return "", err
		}
		file := newPartName(pkg, path.Join(folder, "origin.xml"), stem)
		pkg.AddPart(file, content, data)
		return file, nil
	}
	parts := []struct {
		name, kind string
		root       xmlx.Node
		id         *string
	}{
		{"layout", "diagramLayout", d.makeLayout(), &d.layoutID},
		{"quickStyle", "diagramStyle", d.makeStyle(), &d.styleID},
		{"colors", "diagramColors", d.makeColors(), &d.colorID},
	}
	for _, item := range parts {
		part, err := save(item.name, diagramContentType+item.kind+"+xml", &item.root)
		if err != nil {
			return nil, err
		}
		relKind := item.kind
		if relKind == "diagramStyle" {
			relKind = "diagramQuickStyle"
		}
		*item.id = pkg.AddRel(owner, relNS+"/"+relKind, partTarget(part))
	}
	nodes := d.templateNodes(values)
	cache := d.makeDrawing(nodes)
	var err error
	if d.drawingPart, err = save("drawing", drawingContentType, &cache); err != nil {
		return nil, err
	}
	d.drawingOwner = owner
	d.drawingRel = opc.Rel{Type: drawingRelationship, Target: partTarget(d.drawingPart)}
	d.drawingRel.ID = pkg.AddRelationship(owner, d.drawingRel)
	data := d.makeData(nodes, d.drawingRel.ID)
	if d.dataPart, err = save("data", diagramContentType+"diagramData+xml", &data); err != nil {
		return nil, err
	}
	d.RelID = pkg.AddRel(owner, relNS+"/diagramData", partTarget(d.dataPart))
	d.data, d.drawing = &data, &cache
	d.index()
	return d, nil
}

func nodeWithAttrs(parent *xmlx.Node, ns, prefix, tag string, attrs ...string) xmlx.Node {
	node := xmlx.NewElement(parent, ns, prefix, tag)
	for i := 0; i < len(attrs); i += 2 {
		node.SetAttr("", "", attrs[i], attrs[i+1])
	}
	return node
}

func (d *Diagram) diagramNode(parent *xmlx.Node, tag string, attrs ...string) xmlx.Node {
	return nodeWithAttrs(parent, d.diagramNS, "dgm", tag, attrs...)
}

func (d *Diagram) definition(tag, uniqueID, category string) xmlx.Node {
	root := d.diagramNode(nil, tag, "uniqueId", uniqueID)
	categories := d.diagramNode(&root, "catLst")
	categories.Children = []xmlx.Node{d.diagramNode(&categories, "cat", "type", category, "pri", "100")}
	root.Children = []xmlx.Node{
		d.diagramNode(&root, "title", "val", string(d.template)),
		d.diagramNode(&root, "desc", "val", ""),
		categories,
	}
	return root
}

func (d *Diagram) makeLayout() xmlx.Node {
	root := d.definition("layoutDef", templateID(d.template), string(d.template))
	layout := d.diagramNode(&root, "layoutNode", "name", "diagram")
	algorithm := "lin"
	switch d.template {
	case Cycle:
		algorithm = "cycle"
	case Hierarchy:
		algorithm = "hierRoot"
	}
	alg := d.diagramNode(&layout, "alg", "type", algorithm)
	if d.template == List {
		alg.Children = []xmlx.Node{d.diagramNode(&alg, "param", "type", "linDir", "val", "fromT")}
	}
	loop := d.diagramNode(&layout, "forEach", "name", "nodes", "axis", "des", "ptType", "node")
	item := d.diagramNode(&loop, "layoutNode", "name", "item", "styleLbl", "node0")
	item.Children = []xmlx.Node{d.diagramNode(&item, "alg", "type", "tx"), d.diagramNode(&item, "shape", "type", "roundRect")}
	loop.Children = []xmlx.Node{item}
	layout.Children = []xmlx.Node{alg, loop}
	root.Children = append(root.Children, layout)
	return root
}

func (d *Diagram) makeStyle() xmlx.Node {
	root := d.definition("styleDef", templatePrefix+"style", "simple")
	label := d.diagramNode(&root, "styleLbl", "name", "node0")
	style := d.diagramNode(&label, "style")
	for _, ref := range []struct{ tag, index, color string }{
		{"lnRef", "0", "accent1"}, {"fillRef", "1", "accent1"}, {"effectRef", "0", "accent1"}, {"fontRef", "minor", "lt1"},
	} {
		n := nodeWithAttrs(&style, d.a, "a", ref.tag, "idx", ref.index)
		n.Children = []xmlx.Node{nodeWithAttrs(&n, d.a, "a", "schemeClr", "val", ref.color)}
		style.Children = append(style.Children, n)
	}
	label.Children = []xmlx.Node{style}
	root.Children = append(root.Children, label)
	return root
}

func (d *Diagram) makeColors() xmlx.Node {
	root := d.definition("colorsDef", templatePrefix+"colors", "accent1")
	label := d.diagramNode(&root, "styleLbl", "name", "node0")
	fill := d.diagramNode(&label, "fillClrLst", "meth", "repeat")
	fill.Children = []xmlx.Node{nodeWithAttrs(&fill, d.a, "a", "schemeClr", "val", "accent1")}
	label.Children = []xmlx.Node{fill}
	root.Children = append(root.Children, label)
	return root
}

func (d *Diagram) makeData(nodes []templateNode, drawingID string) xmlx.Node {
	root := d.diagramNode(nil, "dataModel")
	points, edges := d.diagramNode(&root, "ptLst"), d.diagramNode(&root, "cxnLst")
	doc := d.diagramNode(&points, "pt", "modelId", "0", "type", "doc")
	doc.Children = []xmlx.Node{d.diagramNode(&doc, "prSet", "loTypeId", templateID(d.template),
		"loCatId", string(d.template), "qsTypeId", templatePrefix+"style", "qsCatId", "simple", "csTypeId", templatePrefix+"colors", "csCatId", "accent1")}
	presRoot := d.diagramNode(&points, "pt", "modelId", "1", "type", "pres")
	presRoot.Children = []xmlx.Node{d.diagramNode(&presRoot, "prSet", "presAssocID", "0", "presName", "diagram")}
	points.Children = []xmlx.Node{doc, presRoot}
	addEdge := func(kind, from, to string, order int) {
		id := strconv.Itoa(1000 + len(edges.Children))
		edges.Children = append(edges.Children, d.diagramNode(&edges, "cxn", "modelId", id, "type", kind,
			"srcId", from, "destId", to, "srcOrd", strconv.Itoa(order), "destOrd", "0"))
	}
	addEdge("presOf", "0", "1", 0)
	for i, item := range nodes {
		point := d.diagramNode(&points, "pt", "modelId", item.dataID)
		body := d.diagramNode(&point, "t")
		point.Children = []xmlx.Node{d.writeTemplateText(body, item.text)}
		pres := d.diagramNode(&points, "pt", "modelId", item.presID, "type", "pres")
		pres.Children = []xmlx.Node{d.diagramNode(&pres, "prSet", "presAssocID", item.dataID, "presName", "item", "presStyleLbl", "node0")}
		points.Children = append(points.Children, point, pres)
		parent, visual := "0", "1"
		if d.template == Hierarchy && i > 0 {
			parent, visual = nodes[0].dataID, nodes[0].presID
		}
		addEdge("parOf", parent, item.dataID, i)
		addEdge("presOf", item.dataID, item.presID, 0)
		addEdge("presParOf", visual, item.presID, i)
	}
	ext := d.diagramNode(&root, "extLst")
	item := nodeWithAttrs(&ext, d.a, "a", "ext", "uri", drawingNS)
	item.Children = []xmlx.Node{nodeWithAttrs(&item, drawingNS, "dsp", "dataModelExt", "relId", drawingID, "minVer", d.diagramNS)}
	ext.Children = []xmlx.Node{item}
	root.Children = []xmlx.Node{points, edges, d.diagramNode(&root, "bg"), d.diagramNode(&root, "whole"), ext}
	return root
}

func (d *Diagram) writeTemplateText(root xmlx.Node, value string) xmlx.Node {
	text := &dml.TextBody{Anchor: "ctr"}
	for _, line := range strings.Split(value, "\n") {
		text.Paras = append(text.Paras, dml.Para{Align: "ctr", Runs: []dml.Run{{
			Text: line, SizeHundredthPt: 1600, Color: dml.Color{Kind: "srgbClr", Value: "FFFFFF"},
		}}})
	}
	return dml.WriteText(&root, d.a, text)
}
