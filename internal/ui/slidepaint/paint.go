// Package slidepaint draws PPTX slides to Tango display lists.
package slidepaint

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strconv"
	"strings"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/ooxml/xmlx"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/slideview"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
)

// PaintTarget is implemented by Tango's display list.
type PaintTarget interface {
	Fill(geom.Rect, geom.Radii, color.NRGBA)
	LinearStops(geom.Rect, geom.Radii, geom.Point, geom.Point, ...paint.Stop)
	Gradient(paint.Gradient)
	Stroke(geom.Rect, geom.Radii, float32, color.NRGBA)
	Path(*paint.Path, color.NRGBA)
	StrokePath(*paint.Path, paint.StrokeStyle, color.NRGBA)
	DrawImage(image.Image, geom.Rect, geom.Radii)
	Glyphs(geom.Point, []paint.Glyph, color.NRGBA)
	Transform(geom.Affine)
	Clip(geom.Rect, geom.Radii)
	Opacity(float32)
	Pop()
}

type TextSpan struct {
	Text          string
	Font          layout.FontSpec
	Origin        geom.Point
	Size, Width   float32
	LetterSpacing float32
	Color         color.NRGBA
	Underline     bool
	Strike        bool
}

type ObjectFrame struct {
	Transform    geom.Affine
	Opacity      float32
	ClipFraction float32
	Hidden       bool
	Text         *slideview.TextRange
}

type Opt struct {
	Media            *Media
	Origin           geom.Point
	Shaper           layout.Shaper
	DrawText         func(PaintTarget, TextSpan)
	Assets           map[string]image.Image
	Object           func(id int) ObjectFrame
	PlaceholderHints bool
	TemplatePart     string
	InkOverride      *[]pptx.InkStroke
	SkipTextID       int
	decodeImage      func([]byte) image.Image
}

type painter struct {
	c       PaintTarget
	p       *pptx.Presentation
	s       *pptx.Slide
	theme   *dml.Theme
	mapping ColorMap
	scale   float32 // Pixels per point.
	opt     Opt
	part    string
}

func SlideSize(p *pptx.Presentation) (w, h float32) {
	return float32(p.SlideWEMU) / EMUPerPoint, float32(p.SlideHEMU) / EMUPerPoint
}

func Paint(c PaintTarget, s *pptx.Slide, p *pptx.Presentation, scale float32, opt Opt) {
	if s == nil || p == nil || scale <= 0 {
		return
	}
	w, h := SlideSize(p)
	r := geom.R(0, 0, w*scale, h*scale)
	if r.W <= 0 || r.H <= 0 {
		return
	}
	bg, theme, mapping := slideAppearance(s, p)
	a := painter{c: c, p: p, s: s, theme: theme, mapping: mapping, scale: scale, opt: opt}
	if opt.Origin != (geom.Point{}) {
		c.Transform(geom.Translate(opt.Origin.X, opt.Origin.Y))
	}
	c.Clip(r, geom.Rad(0))
	a.fill(nil, r, bg)
	if s.Layout != nil && s.ShowMasterShapes {
		if master := s.Layout.Master; master != nil && s.Layout.ShowMasterShapes {
			a.part = master.PartName
			a.shapes(master.Shapes, true)
		}
		a.part = s.Layout.PartName
		a.shapes(s.Layout.Shapes, true)
	}
	a.part = opt.TemplatePart
	a.shapes(s.Shapes, false)
	strokes := s.Ink()
	if opt.InkOverride != nil {
		strokes = *opt.InkOverride
	}
	paintInk(c, r, strokes)
	c.Pop()
	if opt.Origin != (geom.Point{}) {
		c.Pop()
	}
}

// HasOpaqueBackground reports whether the slide paints a solid opaque fill over its full bounds.
func HasOpaqueBackground(s *pptx.Slide, p *pptx.Presentation) bool {
	bg, theme, mapping := slideAppearance(s, p)
	return bg.Kind == "solidFill" && ResolveColor(bg.Color, theme, mapping).A == 255
}

func slideAppearance(s *pptx.Slide, p *pptx.Presentation) (dml.Paint, *dml.Theme, ColorMap) {
	theme := p.Theme
	var mapping ColorMap
	bg := s.Background
	if s.Layout != nil {
		if m := s.Layout.Master; m != nil {
			if m.Theme != nil {
				theme = m.Theme
			}
			mapping = m.ColorMap
			if bg.Kind == "" {
				bg = m.Background
			}
		}
		if len(s.Layout.ColorMap) > 0 {
			mapping = s.Layout.ColorMap
		}
		if s.Background.Kind == "" && s.Layout.Background.Kind != "" {
			bg = s.Layout.Background
		}
	}
	if len(s.ColorMap) > 0 {
		mapping = s.ColorMap
	}
	if bg.Kind == "" {
		bg = dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "schemeClr", Value: "bg1"}}
	}
	return bg, theme, mapping
}

func Thumbnail(s *pptx.Slide, p *pptx.Presentation, width, height int, opt Opt) *image.RGBA {
	return renderThumbnail(paint.NewCPU(), s, p, width, height, opt)
}

// ThumbnailRenderer keeps decode and sampling results for a single
// background batch of slides. Its output images can outlive the batch.
type ThumbnailRenderer struct {
	cpu          *paint.CPU
	images       map[[sha256.Size]byte]image.Image
	decodedBytes int64
}

func (r *ThumbnailRenderer) Draw(s *pptx.Slide, p *pptx.Presentation, width, height int, opt Opt) *image.RGBA {
	if r.cpu == nil {
		r.cpu = paint.NewCPU()
		r.images = make(map[[sha256.Size]byte]image.Image)
	}
	opt.decodeImage = r.decode
	return renderThumbnail(r.cpu, s, p, width, height, opt)
}

func (r *ThumbnailRenderer) decode(data []byte) image.Image {
	key := sha256.Sum256(data)
	if img := r.images[key]; img != nil {
		return img
	}
	img := decodeSlideImage(data)
	if img != nil {
		size := int64(img.Bounds().Dx()) * int64(img.Bounds().Dy()) * 8
		const budget = 24 << 20
		if size <= budget {
			if r.decodedBytes+size > budget {
				clear(r.images)
				r.decodedBytes = 0
			}
			r.images[key] = img
			r.decodedBytes += size
		}
	}
	return img
}

func renderThumbnail(cpu *paint.CPU, s *pptx.Slide, p *pptx.Presentation, width, height int, opt Opt) *image.RGBA {
	if width <= 0 || height <= 0 {
		return image.NewRGBA(image.Rectangle{})
	}
	w, h := SlideSize(p)
	if w <= 0 || h <= 0 {
		return image.NewRGBA(image.Rect(0, 0, width, height))
	}
	scale := min(float32(width)/w, float32(height)/h)
	opt.Origin = geom.Pt((float32(width)-w*scale)/2, (float32(height)-h*scale)/2)
	var list paint.List
	Paint(&list, s, p, scale, opt)
	cpu.BeginFrame(1)
	return cpu.RenderRegion(list.Ops, image.Rect(0, 0, width, height), 1)
}

func (a painter) px(emu int64) float32 { return float32(emu) / EMUPerPoint * a.scale }

func (a painter) shapes(shapes []pptx.Shape, template bool) {
	for _, shape := range shapes {
		if template && hasPlaceholder(shape) {
			continue
		}
		a.shape(shape, template)
	}
}

func hasPlaceholder(shape pptx.Shape) bool {
	switch s := shape.(type) {
	case *pptx.SpShape:
		return s.Placeholder != nil
	case *pptx.Pic:
		return s.Placeholder != nil
	case *pptx.GraphicFrame:
		return s.Placeholder != nil
	}
	return false
}

func (a painter) shape(shape pptx.Shape, template bool) {
	var xfrm dml.Xfrm
	var id int
	switch s := shape.(type) {
	case *pptx.SpShape:
		if !template {
			s = InheritPlaceholder(a.s, s)
			shape = s
		}
		xfrm, id = s.Xfrm, s.ID
		if xfrm.ExtCX == 0 && xfrm.ExtCY == 0 && s.Placeholder != nil {
			xfrm = fallbackPlaceholder(a.p, s.Placeholder)
		}
	case *pptx.Pic:
		xfrm, id = s.Xfrm, s.ID
	case *pptx.Group:
		xfrm, id = s.Xfrm, s.ID
	case *pptx.GraphicFrame:
		xfrm, id = s.Xfrm, s.ID
	default:
		return
	}
	w, h := a.px(xfrm.ExtCX), a.px(xfrm.ExtCY)
	r := geom.R(0, 0, w, h)
	if w < 0 || h < 0 {
		return
	}
	var textRange *slideview.TextRange
	if a.opt.Object != nil && !template {
		f := a.opt.Object(id)
		textRange = f.Text
		if f.Hidden {
			return
		}
		if f.Transform != (geom.Affine{}) {
			a.c.Transform(f.Transform)
			defer a.c.Pop()
		}
		if f.Opacity > 0 && f.Opacity < 1 {
			a.c.Opacity(f.Opacity)
			defer a.c.Pop()
		}
		if f.ClipFraction > 0 && f.ClipFraction < 1 {
			a.c.Clip(geom.R(a.px(xfrm.OffX), a.px(xfrm.OffY), r.W*f.ClipFraction, r.H), geom.Rad(0))
			defer a.c.Pop()
		}
	}
	location := geom.Translate(a.px(xfrm.OffX), a.px(xfrm.OffY))
	center := geom.Pt(w/2, h/2)
	if xfrm.RotDeg60k != 0 {
		location = location.Mul(geom.RotateAround(float64(xfrm.RotDeg60k)*angleUnit, center))
	}
	fx, fy := float32(1), float32(1)
	if xfrm.FlipH {
		fx = -1
	}
	if xfrm.FlipV {
		fy = -1
	}
	if fx != 1 || fy != 1 {
		location = location.Mul(geom.ScaleAround(fx, fy, center))
	}
	a.c.Transform(location)
	defer a.c.Pop()
	switch s := shape.(type) {
	case *pptx.SpShape:
		a.vector(s, r, location)
		if !template && a.opt.SkipTextID != 0 && a.opt.SkipTextID == s.ID {
			return
		}
		if s.Equation != nil {
			a.equation(s, r)
			return
		}
		body := s.Text
		if !template && a.opt.PlaceholderHints && s.Placeholder != nil && strings.TrimSpace(s.Text.PlainText()) == "" {
			hint := map[string]string{"title": i18n.T("slidepaint.clickToAddTitle"), "ctrTitle": i18n.T("slidepaint.clickToAddTitle"), "subTitle": i18n.T("slidepaint.clickToAddSubtitle")}[s.Placeholder.Type]
			if hint == "" {
				hint = i18n.T("slidepaint.clickToAddText")
			}
			body = &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: hint, Color: dml.Color{Kind: "srgbClr", Value: "9aa3af"}}}}}}
			a.c.Stroke(r, geom.Rad(0), 1, hexColor("b6bcc6"))
		}
		a.textRange(body, r, textRange)
	case *pptx.Pic:
		a.picture(s, r)
	case *pptx.GraphicFrame:
		if s.Attachment != nil {
			a.attachment(s.Attachment, r)
		} else if s.SmartArt != nil {
			a.smartArt(s.SmartArt, r, xfrm.ExtCX, xfrm.ExtCY)
		} else if s.Table != nil {
			a.table(s.Table, r)
		} else {
			a.chart(s, r)
		}
	case *pptx.Group:
		sx, sy := float32(1), float32(1)
		if xfrm.ChildExtCX > 0 {
			sx = w / a.px(xfrm.ChildExtCX)
		}
		if xfrm.ChildExtCY > 0 {
			sy = h / a.px(xfrm.ChildExtCY)
		}
		a.c.Transform(geom.Scale(sx, sy).Mul(geom.Translate(-a.px(xfrm.ChildOffX), -a.px(xfrm.ChildOffY))))
		a.shapes(s.Shapes, template)
		a.c.Pop()
	}
}

func (a painter) attachment(item *pptx.Attachment, r geom.Rect) {
	size := min(r.H*.6, r.W, 48*a.scale)
	icon := geom.R(r.X+(r.W-size)/2, r.Y, size, size)
	a.picture(&pptx.Pic{RelID: item.IconID}, icon)
	a.text(&dml.TextBody{Paras: []dml.Para{{Align: "ctr", Runs: []dml.Run{{Text: item.Name, SizeHundredthPt: 1400}}}}},
		geom.R(r.X, icon.Bottom(), r.W, max(0, r.H-size)))
}

func fallbackPlaceholder(p *pptx.Presentation, ph *pptx.PH) dml.Xfrm {
	w, h := p.SlideWEMU, p.SlideHEMU
	if ph.Type == "title" || ph.Type == "ctrTitle" {
		return dml.Xfrm{OffX: w / 20, OffY: h / 20, ExtCX: w * 9 / 10, ExtCY: h / 5}
	}
	return dml.Xfrm{OffX: w / 20, OffY: h / 3, ExtCX: w * 9 / 10, ExtCY: h * 3 / 5}
}

func ShapeTransform(slide *pptx.Slide, p *pptx.Presentation, s *pptx.SpShape) dml.Xfrm {
	x := InheritPlaceholder(slide, s).Xfrm
	if x.ExtCX == 0 && x.ExtCY == 0 && s.Placeholder != nil {
		return fallbackPlaceholder(p, s.Placeholder)
	}
	return x
}

func (a painter) vector(s *pptx.SpShape, r geom.Rect, location geom.Affine) {
	props := s.DrawingProperties()
	ns := drawingNS(props)
	if s.Geom == "" && s.Fill.Kind == "" && s.Line.Kind == "" && props.Child(ns, "custGeom") == nil {
		return
	}
	var effect *xmlx.Node
	if s.OuterShadow {
		effect = props.Child(ns, "effectLst").Child(ns, "outerShdw")
	}
	a.paintVector(r, s.Geom, s.Fill, s.Line, props, s.StyleReferences(), ns, s.OuterShadow, effect, location)
}

func (a painter) drawingVector(r geom.Rect, geometry string, fill, line dml.Paint, props, refs *xmlx.Node, ns string) {
	a.paintVector(r, geometry, fill, line, props, refs, ns, false, nil, geom.Identity())
}

func (a painter) paintVector(r geom.Rect, geometry string, fill, line dml.Paint, props, refs *xmlx.Node, ns string, shadow bool, effect *xmlx.Node, location geom.Affine) {
	adj := map[string]float64{}
	for _, gd := range props.Child(ns, "prstGeom").Child(ns, "avLst").Elements(ns, "gd") {
		if _, value, ok := strings.Cut(gd.Get("", "fmla"), " "); ok {
			if v, err := strconv.ParseFloat(value, 64); err == nil {
				adj[gd.Get("", "name")] = v
			}
		}
	}
	if refs != nil {
		if fill.Kind == "" {
			fill = stylePaint(refs, "fillRef", ns)
		}
		if line.Kind == "" {
			line = stylePaint(refs, "lnRef", ns)
		}
	}
	paths := presetPaths(geometry, float64(r.W), float64(r.H), adj)
	if custom := props.Child(ns, "custGeom"); custom != nil {
		paths = customPaths(custom, float64(r.W), float64(r.H))
	}
	if shadow {
		a.outerShadow(paths, fill, line, effect, ns, location)
	}
	for _, path := range paths {
		p := tangoPath(path.Ops)
		if path.Fill != "none" {
			f := fill
			if path.Fill != "" && path.Fill != "norm" && f.Color.Kind != "" {
				f.Color.Transforms += " " + map[string]string{"lighten": "tint=60000", "lightenLess": "tint=80000", "darken": "shade=60000", "darkenLess": "shade=80000"}[path.Fill]
			}
			a.fill(p, r, f)
		}
		if path.Stroke {
			a.stroke(p, path.Ops, line, props.Child(ns, "ln"), ns)
		}
	}
}

func stylePaint(refs *xmlx.Node, tag, ns string) dml.Paint {
	ref := refs.Child(ns, tag)
	if ref.Int("", "idx") == 0 {
		return dml.Paint{}
	}
	return dml.Paint{Kind: "solidFill", Color: dml.ReadColor(ref, ns)}
}

func tangoPath(ops []PathOp) *paint.Path {
	path := paint.NewPath()
	for _, op := range ops {
		x, y := float32(op.X), float32(op.Y)
		switch op.Kind {
		case MoveTo:
			path.MoveTo(x, y)
		case LineTo:
			path.LineTo(x, y)
		case QuadTo:
			path.QuadTo(float32(op.X1), float32(op.Y1), x, y)
		case CubeTo:
			path.CubeTo(float32(op.X1), float32(op.Y1), float32(op.X2), float32(op.Y2), x, y)
		case ClosePath:
			path.Close()
		}
	}
	return path
}

func (a painter) fill(path *paint.Path, r geom.Rect, p dml.Paint) {
	if p.Kind == "noFill" {
		return
	}
	if p.Kind == "gradFill" && p.Source != nil {
		ns := drawingNS(p.Source)
		var stops []paint.Stop
		for _, s := range p.Source.Child(ns, "gsLst").Elements(ns, "gs") {
			stops = append(stops, paint.Stop{Offset: float32(percentage(s.Get("", "pos"))), Color: ResolveColor(dml.ReadColor(s, ns), a.theme, a.mapping)})
		}
		if len(stops) > 0 {
			linear := p.Source.Child(ns, "lin")
			ang := float64(linear.Int("", "ang")) * angleUnit
			if dml.Flag(linear.Get("", "scaled")) {
				ang = math.Atan2(float64(r.H)*math.Sin(ang), float64(r.W)*math.Cos(ang))
			}
			cx, cy := r.W/2, r.H/2
			x, y := float32(math.Cos(ang)), float32(math.Sin(ang))
			d := float32(math.Abs(float64(cx*x)) + math.Abs(float64(cy*y)))
			start, end := geom.Pt(cx-x*d, cy-y*d), geom.Pt(cx+x*d, cy+y*d)
			kind := paint.GradientLinear
			if pathFill := p.Source.Child(ns, "path"); pathFill != nil {
				kind = paint.GradientRadial
				focus := pathFill.Child(ns, "fillToRect")
				cx := r.W * float32((1+percentage(focus.Get("", "l"))-percentage(focus.Get("", "r")))/2)
				cy := r.H * float32((1+percentage(focus.Get("", "t"))-percentage(focus.Get("", "b")))/2)
				start = geom.Pt(cx, cy)
				d := float32(math.Hypot(float64(max(cx, r.W-cx)), float64(max(cy, r.H-cy))))
				end = geom.Pt(cx+d, cy)
			}
			a.c.Gradient(paint.Gradient{Kind: kind, Rect: r, Path: path, Start: start, End: end, Stops: stops})

			return
		}
	}
	c := ResolveColor(p.Color, a.theme, a.mapping)
	if c.A == 0 {
		return
	}
	if path == nil {
		a.c.Fill(r, geom.Rad(0), c)
	} else {
		a.c.Path(path, c)
	}
}

func (a painter) stroke(path *paint.Path, ops []PathOp, line dml.Paint, source *xmlx.Node, ns string) {
	if line.Kind == "noFill" {
		return
	}
	c := ResolveColor(line.Color, a.theme, a.mapping)
	if c.A == 0 {
		return
	}
	w := a.px(line.WidthEMU)
	if w <= 0 {
		w = a.scale
	}
	style := paint.StrokeStyle{Width: w}
	for _, d := range map[string][]float32{
		"dash": {4, 3}, "dot": {1, 3}, "dashDot": {4, 3, 1, 3}, "lgDash": {8, 3},
		"lgDashDot": {8, 3, 1, 3}, "lgDashDotDot": {8, 3, 1, 3, 1, 3},
		"sysDash": {3, 1}, "sysDot": {1, 1}, "sysDashDot": {3, 1, 1, 1},
	}[source.Child(ns, "prstDash").Get("", "val")] {
		style.Dash = append(style.Dash, d*w)
	}
	a.c.StrokePath(path, style, c)
	if len(ops) > 1 {
		a.arrow(ops[0], ops[1], source.Child(ns, "headEnd").Get("", "type"), w, c)
		a.arrow(ops[len(ops)-1], ops[len(ops)-2], line.Tail, w, c)
	}
}

func (a painter) arrow(tip, toward PathOp, kind string, w float32, c color.NRGBA) {
	if kind == "" || kind == "none" {
		return
	}
	dx, dy := toward.X-tip.X, toward.Y-tip.Y
	len := math.Hypot(dx, dy)
	if len == 0 {
		return
	}
	dx, dy = dx/len, dy/len
	x, y := float32(tip.X), float32(tip.Y)
	size := max(4, 3*w)
	ax, ay := float32(dx)*size, float32(dy)*size
	path := paint.NewPath().MoveTo(x+ax-ay/2, y+ay+ax/2).LineTo(x, y).LineTo(x+ax+ay/2, y+ay-ax/2)
	switch kind {
	case "arrow":
		a.c.StrokePath(path, paint.StrokeStyle{Width: w}, c)
	case "oval":
		a.c.Path(paint.NewPath().Circle(x+ax/2, y+ay/2, size/2), c)
	case "diamond":
		a.c.Path(path.LineTo(x+ax*2, y+ay*2).Close(), c)
	default:
		a.c.Path(path.Close(), c)
	}
}

func (a painter) picture(s *pptx.Pic, r geom.Rect) {
	var img image.Image
	key := fmt.Sprintf("%p:%d:%s", a.s, s.ID, s.RelID)
	if a.part != "" {
		key = fmt.Sprintf("%s:%d:%s", a.part, s.ID, s.RelID)
	}
	if a.opt.Assets != nil {
		img = a.opt.Assets[key]
	}
	if img == nil {
		var data []byte
		if a.part != "" {
			data = a.p.PictureData(a.part, s.RelID)
		} else if a.opt.Media != nil {
			data = a.opt.Media.Images[s.RelID]
		} else {
			data, _ = a.p.ImageData(a.s, s.RelID)
		}
		decode := a.opt.decodeImage
		if decode == nil {
			decode = decodeSlideImage
		}
		img = decode(data)
		l, t, r, b := s.Crop()
		if img != nil && (l != "" || t != "" || r != "" || b != "") {
			bounds := img.Bounds()
			w, h := float64(bounds.Dx()), float64(bounds.Dy())
			crop := image.Rect(bounds.Min.X+int(w*percentage(l)), bounds.Min.Y+int(h*percentage(t)),
				bounds.Max.X-int(w*percentage(r)), bounds.Max.Y-int(h*percentage(b))).Intersect(bounds)
			if sub, ok := img.(interface {
				SubImage(image.Rectangle) image.Image
			}); ok && !crop.Empty() {
				img = sub.SubImage(crop)
			}
		}
		if a.opt.Assets != nil && img != nil {
			a.opt.Assets[key] = img
		}
	}
	if img != nil {
		a.c.DrawImage(img, r, geom.Rad(0))
	} else {
		a.placeholder(r, i18n.T("ribbon.toolbar.pictures"))
	}
}

func decodeSlideImage(data []byte) image.Image {
	img, _, _ := image.Decode(bytes.NewReader(data))
	return img
}

func (a painter) text(body *dml.TextBody, r geom.Rect) {
	a.textRange(body, r, nil)
}

func (a painter) textRange(body *dml.TextBody, r geom.Rect, visible *slideview.TextRange) {
	if body != nil && (body.Vertical == "vert" || body.Vertical == "vert270") {
		var at geom.Affine
		if body.Vertical == "vert" {
			at = geom.Translate(r.X+r.W, r.Y).Mul(geom.Rotate(math.Pi / 2))
		} else {
			at = geom.Translate(r.X, r.Y+r.H).Mul(geom.Rotate(-math.Pi / 2))
		}
		a.c.Transform(at)
		defer a.c.Pop()
		r = geom.R(0, 0, r.H, r.W)
	}
	box := layoutText(body, float64(r.W/a.scale), float64(r.H/a.scale), a.theme, a.mapping, a.opt.Shaper)
	offset := 0
	for i, b := range box.Paras {
		x, y := r.X+float32(box.X)*a.scale, r.Y+float32(box.Y+b.Y)*a.scale
		switch {
		case visible == nil || visible.ByParagraph && i >= visible.Start && i < visible.End:
			a.paragraph(b, x, y)
		case !visible.ByParagraph:
			a.paragraphRange(b, x, y, visible.Start-offset, visible.End-offset)
			for _, run := range b.Runs {
				offset += len([]rune(run.Text))
			}
			offset++
		}
	}
}

func (a painter) equation(shape *pptx.SpShape, r geom.Rect) {
	font := layout.FontSpec{Family: "Cambria Math", Italic: true}
	shaper := a.opt.Shaper
	if shaper == nil {
		shaper = TangoShaper{}
	}
	box := layout.LayoutEquation(shape.Equation, shaper, font, 24)
	scale := min(a.scale, r.W/float32(max(1, box.Width)), r.H/float32(max(1, box.Ascent+box.Descent)))
	if scale <= 0 {
		return
	}
	x := r.X + (r.W-float32(box.Width)*scale)/2
	y := r.Y + (r.H+float32(box.Ascent-box.Descent)*scale)/2
	ink := ResolveColor(dml.Color{Kind: "schemeClr", Value: "tx1"}, a.theme, a.mapping)
	draw := a.opt.DrawText
	if draw == nil {
		draw = DrawText
	}
	for _, label := range box.Labels {
		draw(a.c, TextSpan{Text: label.Text, Font: font, Size: float32(label.Size) * scale, Color: ink,
			Origin: geom.Pt(x+float32(label.X)*scale, y+float32(label.Baseline)*scale)})
	}
	for _, rule := range box.Rules {
		a.c.Fill(geom.R(x+float32(rule.X)*scale, y+float32(rule.Y)*scale, float32(rule.Width)*scale, max(.7, scale)),
			geom.Rad(0), ink)
	}
}

func (a painter) paragraph(p layout.ParaBox, x, y float32) {
	a.paragraphRange(p, x, y, 0, int(^uint(0)>>1))
}

func (a painter) paragraphRange(p layout.ParaBox, x, y float32, lo, hi int) {
	starts := make([]int, len(p.Runs))
	for i := 1; i < len(starts); i++ {
		starts[i] = starts[i-1] + len([]rune(p.Runs[i-1].Text))
	}
	for _, line := range p.Lines {
		if line.Start >= hi || line.End < lo {
			continue
		}
		baseline := y + float32(line.Y+line.Ascent)*a.scale
		if line.Label != nil && len(p.Runs) > 0 && lo <= 0 {
			a.drawSpan("•", *line.Label, p.Runs[0], x, baseline)
		}
		for _, sp := range line.Spans {
			r := p.Runs[sp.Run]
			runes := []rune(r.Text)
			start, end := max(sp.Start, lo)-starts[sp.Run], min(sp.End, hi)-starts[sp.Run]
			if start >= 0 && end <= len(runes) && start < end {
				if start+starts[sp.Run] > sp.Start {
					hidden := runes[sp.Start-starts[sp.Run] : start]
					for _, glyph := range (TangoShaper{}).Shape(hidden, r.Font, sp.SizePt) {
						sp.X += glyph.Advance
					}
				}
				if start+starts[sp.Run] > sp.Start || end+starts[sp.Run] < sp.End {
					sp.Width = 0
					for _, glyph := range (TangoShaper{}).Shape(runes[start:end], r.Font, sp.SizePt) {
						sp.Width += glyph.Advance
					}
				}
				a.drawSpan(string(runes[start:end]), sp, r, x, baseline)
			}
		}
	}
}

func (a painter) drawSpan(value string, sp layout.Span, r layout.Run, x, y float32) {
	c := hexColor(r.Color[:6])
	alpha, _ := strconv.ParseUint(r.Color[6:], 16, 8)
	c.A = uint8(alpha)
	span := TextSpan{Text: value, Font: r.Font, Origin: geom.Pt(x+float32(sp.X)*a.scale, y),
		Size: float32(sp.SizePt) * a.scale, Width: float32(sp.Width) * a.scale, LetterSpacing: float32(r.LetterSpacing) * a.scale,
		Color: c, Underline: r.Underline != "" && r.Underline != "none", Strike: r.Strike}
	if a.opt.DrawText != nil {
		a.opt.DrawText(a.c, span)
	} else {
		DrawText(a.c, span)
	}
}

func DrawText(c PaintTarget, sp TextSpan) {
	if strings.TrimSpace(sp.Text) == "" || sp.Size <= 0 {
		return
	}
	style, _ := textStyle(sp.Font, float64(sp.Size), []rune(sp.Text))
	style.LetterSpacing = sp.LetterSpacing
	shaped := text.Shape(sp.Text, style, text.Options{NoWrap: true})
	if len(shaped.Glyphs) == 0 {
		return
	}
	origin := sp.Origin
	origin.Y -= shaped.Glyphs[0].Y
	c.Glyphs(origin, shaped.Glyphs, sp.Color)
	if sp.Strike {
		c.Fill(geom.R(sp.Origin.X, sp.Origin.Y-sp.Size*.26, sp.Width, max(1, sp.Size*.05)), geom.Rad(0), sp.Color)
	}
	if sp.Underline {
		c.Fill(geom.R(sp.Origin.X, sp.Origin.Y+sp.Size*.12, sp.Width, max(1, sp.Size*.055)), geom.Rad(0), sp.Color)
	}
}

func (a painter) placeholder(r geom.Rect, label string) {
	a.c.Fill(r, geom.Rad(0), hexColor("f1f5f9"))
	a.c.Stroke(r, geom.Rad(0), 1, hexColor("cbd5e1"))
	a.text(&dml.TextBody{Paras: []dml.Para{{Align: "ctr", Runs: []dml.Run{{Text: label}}}}}, r)
}

// PaintTextBox paints a pre-laid-out body in coordinates local to its shape.
func PaintTextBox(c PaintTarget, box TextBox, scale float32) {
	a := painter{c: c, scale: scale}
	for _, b := range box.Paras {
		a.paragraph(b, float32(box.X)*scale, float32(box.Y+b.Y)*scale)
	}
}

// Media holds independent copies of embedded slide resources for a render worker.
type Media struct {
	Images map[string][]byte
	Charts map[string][]byte
}

func ReadMedia(p *pptx.Presentation, s *pptx.Slide) *Media {
	out := &Media{Images: map[string][]byte{}, Charts: map[string][]byte{}}
	var read func([]pptx.Shape)
	read = func(shapes []pptx.Shape) {
		for _, shape := range shapes {
			switch shape := shape.(type) {
			case *pptx.Pic:
				if _, ok := out.Images[shape.RelID]; !ok {
					out.Images[shape.RelID], _ = p.ImageData(s, shape.RelID)
				}
			case *pptx.GraphicFrame:
				if shape.Attachment != nil {
					id := shape.Attachment.IconID
					if _, ok := out.Images[id]; !ok {
						out.Images[id], _ = p.ImageData(s, id)
					}
					continue
				}
				if _, ok := out.Charts[shape.RelID]; !ok && shape.RelID != "" {
					out.Charts[shape.RelID], _ = p.ChartData(s, shape.RelID)
				}
			case *pptx.Group:
				read(shape.Shapes)
			}
		}
	}
	read(s.Shapes)
	return out
}

func PresetOutline(ops []PathOp) *paint.Path { return tangoPath(ops) }
