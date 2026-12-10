package smartart

import (
	"math"
	"strconv"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

const (
	artWidth  = 9000000
	artHeight = 5000000
)

type templateNode struct {
	dataID, presID string
	text           string
	box            dml.Xfrm
}

func templateBox(x, y, w, h float64) dml.Xfrm {
	return dml.Xfrm{
		OffX: int64((x - w/2) * artWidth), OffY: int64((y - h/2) * artHeight),
		ExtCX: int64(w * artWidth), ExtCY: int64(h * artHeight),
	}
}

func (d *Diagram) templateNodes(values []string) []templateNode {
	n := len(values)
	out := make([]templateNode, n)
	for i, value := range values {
		x, y, w, h := .5, .5, .78, .24
		switch d.template {
		case List:
			y, h = (float64(i)+.5)/float64(n), min(.24, .78/float64(n))
		case Process:
			cols := min(n, 4)
			rows := (n + cols - 1) / cols
			x, y = (float64(i%cols)+.5)/float64(cols), (float64(i/cols)+.5)/float64(rows)
			w, h = .74/float64(cols), min(.29, .68/float64(rows))
		case Cycle:
			if n > 1 {
				angle := float64(i)*2*math.Pi/float64(n) - math.Pi/2
				x, y = .5+.34*math.Cos(angle), .5+.33*math.Sin(angle)
				w, h = min(.26, 1.9/float64(n)), min(.23, 1.9/float64(n))
			}
		case Hierarchy:
			w = .26
			if i == 0 && n > 1 {
				y = .19
			} else if i > 0 {
				cols := min(n-1, 5)
				rows := (n-2)/cols + 1
				x, y = (float64((i-1)%cols)+.5)/float64(cols), .43+(float64((i-1)/cols)+.5)*.57/float64(rows)
				w, h = min(.26, .84/float64(cols)), min(.22, .5/float64(rows))
			}
		}
		out[i] = templateNode{dataID: strconv.Itoa(10 + i), presID: strconv.Itoa(100 + i), text: value, box: templateBox(x, y, w, h)}
	}
	return out
}

func (d *Diagram) makeDrawing(nodes []templateNode) xmlx.Node {
	makeNode := func(parent *xmlx.Node, tag string, attrs ...string) xmlx.Node {
		return nodeWithAttrs(parent, drawingNS, "dsp", tag, attrs...)
	}
	root := makeNode(nil, "drawing")
	tree := makeNode(&root, "spTree")
	identity := makeNode(&tree, "nvGrpSpPr")
	identity.Children = []xmlx.Node{makeNode(&identity, "cNvPr", "id", "0", "name", ""), makeNode(&identity, "cNvGrpSpPr")}
	grp := makeNode(&tree, "grpSpPr")
	transform := xmlx.NewElement(&grp, d.a, "a", "xfrm")
	dml.WriteXfrm(&transform, d.a, dml.Xfrm{ExtCX: artWidth, ExtCY: artHeight, ChildExtCX: artWidth, ChildExtCY: artHeight}, true)
	grp.Children = []xmlx.Node{transform}
	tree.Children = []xmlx.Node{identity, grp}
	shape := func(id string, x dml.Xfrm, kind, ink string, text *string) xmlx.Node {
		item := makeNode(&tree, "sp", "modelId", id)
		identity := makeNode(&item, "nvSpPr")
		identity.Children = []xmlx.Node{makeNode(&identity, "cNvPr", "id", id, "name", ""), makeNode(&identity, "cNvSpPr")}
		props := makeNode(&item, "spPr")
		transform := xmlx.NewElement(&props, d.a, "a", "xfrm")
		dml.WriteXfrm(&transform, d.a, x, false)
		geometry := nodeWithAttrs(&props, d.a, "a", "prstGeom", "prst", kind)
		geometry.Children = []xmlx.Node{xmlx.NewElement(&geometry, d.a, "a", "avLst")}
		props.Children = []xmlx.Node{transform, geometry}
		dml.WritePaint(&props, d.a, dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "srgbClr", Value: ink}})
		item.Children = []xmlx.Node{identity, props}
		if text != nil {
			item.Children = append(item.Children, d.writeTemplateText(makeNode(&item, "txBody"), *text))
		}
		return item
	}
	connect := func(a, b templateNode, arrow bool) {
		x1, y1 := float64(a.box.OffX+a.box.ExtCX/2), float64(a.box.OffY+a.box.ExtCY/2)
		x2, y2 := float64(b.box.OffX+b.box.ExtCX/2), float64(b.box.OffY+b.box.ExtCY/2)
		dx, dy := x2-x1, y2-y1
		distance := math.Hypot(dx, dy)
		if distance == 0 {
			return
		}
		thickness := int64(45000)
		geometry := "rect"
		length := int64(distance)
		if arrow {
			geometry, thickness = "rightArrow", 130000
			edge := func(box dml.Xfrm) float64 {
				return min(float64(box.ExtCX)/(2*math.Abs(dx)), float64(box.ExtCY)/(2*math.Abs(dy)))
			}
			start, end := edge(a.box), 1-edge(b.box)
			if end <= start {
				return
			}
			x2, y2 = x1+dx*end, y1+dy*end
			x1, y1 = x1+dx*start, y1+dy*start
			length = int64(distance * (end - start))
		}
		x := dml.Xfrm{OffX: int64(x1+x2-float64(length)) / 2, OffY: int64(y1+y2-float64(thickness)) / 2, ExtCX: length, ExtCY: thickness,
			RotDeg60k: int(math.Atan2(dy, dx) * 180 / math.Pi * 60000)}
		tree.Children = append(tree.Children, shape(strconv.Itoa(700+len(tree.Children)), x, geometry, "65748A", nil))
	}
	for i := 1; i < len(nodes); i++ {
		switch d.template {
		case Process, Cycle:
			connect(nodes[i-1], nodes[i], true)
		case Hierarchy:
			connect(nodes[0], nodes[i], false)
		}
	}
	if d.template == Cycle && len(nodes) > 2 {
		connect(nodes[len(nodes)-1], nodes[0], true)
	}
	inks := []string{"245E99", "287C83", "406391", "486A51"}
	for i, item := range nodes {
		tree.Children = append(tree.Children, shape(item.presID, item.box, "roundRect", inks[i%len(inks)], &item.text))
	}
	root.Children = []xmlx.Node{tree}
	return root
}
