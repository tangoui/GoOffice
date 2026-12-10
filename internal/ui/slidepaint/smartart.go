package slidepaint

import (
	"bytes"
	"encoding/xml"
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/ooxml/xmlx"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

// PaintSmartArt draws the same model on a Word page or a document print surface.
func PaintSmartArt(c PaintTarget, diagram *smartart.Diagram, bounds geom.Rect, width, height int64, theme *dml.Theme) {
	a := painter{c: c, theme: theme, scale: 1}
	a.smartArt(diagram, bounds, width, height)
}

func (a painter) smartArt(diagram *smartart.Diagram, bounds geom.Rect, width, height int64) {
	if bounds.W <= 0 || bounds.H <= 0 || width <= 0 || height <= 0 {
		return
	}
	root, shapes := diagram.Drawing()
	a.c.Clip(bounds, geom.Rad(0))
	defer a.c.Pop()
	a.c.Transform(geom.Translate(bounds.X, bounds.Y))
	defer a.c.Pop()
	box := geom.R(0, 0, bounds.W, bounds.H)
	if len(shapes) == 0 {
		a.smartArtFallback(diagram.Text(), box)
		return
	}
	x, y := root.ChildOffX, root.ChildOffY
	if root.ChildExtCX > 0 && root.ChildExtCY > 0 {
		width, height = root.ChildExtCX, root.ChildExtCY
	}
	a.c.Transform(geom.Scale(bounds.W/a.px(width), bounds.H/a.px(height)).Mul(geom.Translate(-a.px(x), -a.px(y))))
	defer a.c.Pop()
	a.diagramShapes(shapes, diagram.DrawingNamespace())
}

func (a painter) diagramShapes(shapes []smartart.Shape, ns string) {
	for _, shape := range shapes {
		x := shape.Transform
		if len(shape.Children) != 0 {
			a.c.Transform(a.diagramTransform(x))
			if x.ChildExtCX > 0 && x.ChildExtCY > 0 && x.ExtCX > 0 && x.ExtCY > 0 {
				a.c.Transform(geom.Scale(float32(x.ExtCX)/float32(x.ChildExtCX), float32(x.ExtCY)/float32(x.ChildExtCY)).
					Mul(geom.Translate(-a.px(x.ChildOffX), -a.px(x.ChildOffY))))
				a.diagramShapes(shape.Children, ns)
				a.c.Pop()
			} else {
				a.diagramShapes(shape.Children, ns)
			}
			a.c.Pop()
			continue
		}
		p := shape.Properties
		geometry := p.Child(ns, "prstGeom").Get("", "prst")
		if geometry != "" || p.Child(ns, "custGeom") != nil {
			a.c.Transform(a.diagramTransform(x))
			a.drawingVector(a.diagramRect(x), geometry, dml.ReadPaint(p, ns), dml.ReadPaint(p.Child(ns, "ln"), ns), p, shape.Style, ns)
			a.c.Pop()
		}
		if shape.Text == nil {
			continue
		}
		tx := shape.TextTransform
		if tx.ExtCX <= 0 || tx.ExtCY <= 0 {
			tx = x
		}
		a.c.Transform(a.diagramTransform(tx))
		a.text(diagramText(shape, ns), a.diagramRect(tx))
		a.c.Pop()
	}
}

func (a painter) diagramRect(x dml.Xfrm) geom.Rect {
	return geom.R(0, 0, a.px(x.ExtCX), a.px(x.ExtCY))
}

func (a painter) diagramTransform(x dml.Xfrm) geom.Affine {
	out := geom.Translate(a.px(x.OffX), a.px(x.OffY))
	center := geom.Pt(a.px(x.ExtCX)/2, a.px(x.ExtCY)/2)
	if x.RotDeg60k != 0 {
		out = out.Mul(geom.RotateAround(float64(x.RotDeg60k)*angleUnit, center))
	}
	if x.FlipH || x.FlipV {
		fx, fy := float32(1), float32(1)
		if x.FlipH {
			fx = -1
		}
		if x.FlipV {
			fy = -1
		}
		out = out.Mul(geom.ScaleAround(fx, fy, center))
	}
	return out
}

func diagramText(shape smartart.Shape, ns string) *dml.TextBody {
	color := dml.ReadColor(shape.Style.Child(ns, "fontRef"), ns)
	if color.Kind == "" {
		return shape.Text
	}
	body := *shape.Text
	body.Paras = slices.Clone(body.Paras)
	for i, para := range body.Paras {
		para.Runs = slices.Clone(para.Runs)
		defaults := paraDefault(shape.Text, para)
		for j := range para.Runs {
			if para.Runs[j].Color.Kind == "" && defaults.Color.Kind == "" {
				para.Runs[j].Color = color
			}
		}
		body.Paras[i] = para
	}
	return &body
}

func customPaths(node *xmlx.Node, w, h float64) []shapePath {
	var raw bytes.Buffer
	var def definition
	if node.Encode(&raw) != nil || xml.Unmarshal(raw.Bytes(), &def) != nil {
		return nil
	}
	g := newGuides(w, h)
	for _, guide := range def.Adjust {
		g[guide.Name] = g.eval(guide.Formula)
	}
	for _, guide := range def.Guides {
		g[guide.Name] = g.eval(guide.Formula)
	}
	out := make([]shapePath, 0, len(def.Paths))
	for _, path := range def.Paths {
		out = append(out, resolvePath(path, g, w, h))
	}
	return out
}

func (a painter) smartArtFallback(labels []smartart.Text, r geom.Rect) {
	if len(labels) == 0 {
		a.placeholder(r, "SmartArt")
		return
	}
	levelCounts := make(map[int]int)
	depth := 0
	for _, label := range labels {
		levelCounts[label.Level]++
		depth = max(depth, label.Level)
	}
	// Fit the hierarchy into the frame using one row per level.
	cellH := r.H / float32(depth+1)
	boxes := make([]geom.Rect, len(labels))
	for i, label := range labels {
		colWidth := r.W / float32(levelCounts[label.Level])
		count := 0
		for _, prev := range labels[:i] {
			if prev.Level == label.Level {
				count++
			}
		}
		boxes[i] = geom.R(float32(count)*colWidth+colWidth*.05, float32(label.Level)*cellH+cellH*.15, colWidth*.9, cellH*.7)
	}
	ink := ResolveColor(dml.Color{Kind: "schemeClr", Value: "accent1"}, a.theme, a.mapping)
	parents := make(map[int]geom.Rect)
	for i, label := range labels {
		b := boxes[i]
		if p, ok := parents[label.Level-1]; ok {
			line := PresetOutline([]PathOp{{Kind: MoveTo, X: float64(p.X + p.W/2), Y: float64(p.Y + p.H)}, {Kind: LineTo, X: float64(b.X + b.W/2), Y: float64(b.Y)}})
			a.c.StrokePath(line, paint.StrokeStyle{Width: max(1, a.scale)}, ink)
		}
		parents[label.Level] = b
	}
	for i, label := range labels {
		b := boxes[i]
		a.c.Fill(b, geom.Rad(min(8*a.scale, b.H/4)), ink)
		sz := int(max(6, min(16, b.H/a.scale*.45, b.W/a.scale*.2)) * 100)
		run := dml.Run{Text: label.Value, SizeHundredthPt: sz, Color: dml.Color{Kind: "srgbClr", Value: "ffffff"}}
		body := &dml.TextBody{Anchor: "ctr"}
		for _, line := range strings.Split(label.Value, "\n") {
			run.Text = line
			body.Paras = append(body.Paras, dml.Para{Align: "ctr", Runs: []dml.Run{run}})
		}
		a.c.Clip(b, geom.Rad(0))
		a.text(body, b)
		a.c.Pop()
	}
}
