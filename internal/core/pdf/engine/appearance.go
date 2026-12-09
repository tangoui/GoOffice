package engine

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"math"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func (p *annotPage) setAppearance(dict types.Dict, a Annot, bounds Rect) error {
	var content strings.Builder
	resources := types.Dict{
		"ExtGState": types.Dict{"Ink": types.Dict{
			"Type": types.Name("ExtGState"),
			"CA":   types.Float(a.Opacity * float64(a.Color.A) / 255),
			"ca":   types.Float(a.Opacity * float64(a.Color.A) / 255),
		}},
	}
	fmt.Fprintln(&content, "q /Ink gs")
	// Work in the displayed rectangle with a bottom-left drawing origin.
	w, h := a.Rect.Max.X-a.Rect.Min.X, a.Rect.Max.Y-a.Rect.Min.Y
	switch p.g.rotation {
	case 90:
		fmt.Fprintf(&content, "0 1 -1 0 %.5f 0 cm\n", h)
	case 180:
		fmt.Fprintf(&content, "-1 0 0 -1 %.5f %.5f cm\n", w, h)
	case 270:
		fmt.Fprintf(&content, "0 -1 1 0 0 %.5f cm\n", w)
	}
	r, g, b := float64(a.Color.R)/255, float64(a.Color.G)/255, float64(a.Color.B)/255
	fmt.Fprintf(&content, "%.5f %.5f %.5f rg %.5f %.5f %.5f RG %.5f w 1 J 1 j\n", r, g, b, r, g, b, a.Width)
	fillOp := "S"
	if a.Fill.A > 0 && (a.Type == "rect" || a.Type == "ellipse") {
		resources["ExtGState"].(types.Dict)["Ink"].(types.Dict)["ca"] = types.Float(a.Opacity * float64(a.Fill.A) / 255)
		fmt.Fprintf(&content, "%.5f %.5f %.5f rg\n", float64(a.Fill.R)/255, float64(a.Fill.G)/255, float64(a.Fill.B)/255)
		fillOp = "B"
	}
	switch a.Type {
	case "highlight", "underline", "strike":
		for _, quad := range a.QuadRects {
			x, y := quad.Min.X-a.Rect.Min.X, a.Rect.Max.Y-quad.Max.Y
			width, height := quad.Max.X-quad.Min.X, quad.Max.Y-quad.Min.Y
			switch a.Type {
			case "highlight":
				fmt.Fprintf(&content, "%.5f %.5f %.5f %.5f re f\n", x, y, width, height)
			case "underline":
				fmt.Fprintf(&content, "%.5f %.5f m %.5f %.5f l S\n", x, y+a.Width/2, x+width, y+a.Width/2)
			case "strike":
				fmt.Fprintf(&content, "%.5f %.5f m %.5f %.5f l S\n", x, y+height/2, x+width, y+height/2)
			}
		}
	case "redact":
		fmt.Fprintf(&content, "q 0 0 %.5f %.5f re W n 2 w 0.97 0.82 0.83 RG\n", w, h)
		for x := -h; x < w; x += 9 {
			fmt.Fprintf(&content, "%.5f 0 m %.5f %.5f l S\n", x, x+h, h)
		}
		fmt.Fprintf(&content, "Q 1.5 w 0.75 0.75 %.5f %.5f re S\n", max(0, w-1.5), max(0, h-1.5))
	case "rect", "link":
		inset := min(a.Width/2, w/2, h/2)
		if a.Width > 0 || a.Fill.A > 0 {
			fmt.Fprintf(&content, "%.5f %.5f %.5f %.5f re %s\n", inset, inset, w-2*inset, h-2*inset, fillOp)
		}
	case "note":
		fold := min(w, h) / 4
		fmt.Fprintf(&content, "0 0 m %.5f 0 l %.5f %.5f l %.5f %.5f l 0 %.5f l h f\n", w, w, h-fold, w-fold, h, h)
		fmt.Fprintf(&content, "0 g %.5f %.5f %.5f %.5f re f\n", w*0.2, h*0.35, w*0.6, h*0.1)
	case "ellipse":
		x, y := w/2, h/2
		rx, ry := max(0, x-a.Width/2), max(0, y-a.Width/2)
		k := 0.5522847498
		fmt.Fprintf(&content, "%.5f %.5f m\n", x+rx, y)
		fmt.Fprintf(&content, "%.5f %.5f %.5f %.5f %.5f %.5f c\n", x+rx, y+k*ry, x+k*rx, y+ry, x, y+ry)
		fmt.Fprintf(&content, "%.5f %.5f %.5f %.5f %.5f %.5f c\n", x-k*rx, y+ry, x-rx, y+k*ry, x-rx, y)
		fmt.Fprintf(&content, "%.5f %.5f %.5f %.5f %.5f %.5f c\n", x-rx, y-k*ry, x-k*rx, y-ry, x, y-ry)
		fmt.Fprintf(&content, "%.5f %.5f %.5f %.5f %.5f %.5f c %s\n", x+k*rx, y-ry, x+rx, y-k*ry, x+rx, y, fillOp)
	case "line", "arrow":
		line := annotLine(a)
		x0, y0 := line[0].X-a.Rect.Min.X, a.Rect.Max.Y-line[0].Y
		x1, y1 := line[1].X-a.Rect.Min.X, a.Rect.Max.Y-line[1].Y
		fmt.Fprintf(&content, "%.5f %.5f m %.5f %.5f l S\n", x0, y0, x1, y1)
		if a.Type == "arrow" {
			length := min(math.Hypot(x1-x0, y1-y0)/3, max(6, 3*a.Width))
			angle := math.Atan2(y0-y1, x0-x1)
			fmt.Fprintf(&content, "%.5f %.5f m %.5f %.5f l %.5f %.5f l S\n",
				x1+length*math.Cos(angle-0.45), y1+length*math.Sin(angle-0.45), x1, y1,
				x1+length*math.Cos(angle+0.45), y1+length*math.Sin(angle+0.45))
		}
	case "ink":
		for _, stroke := range a.Ink {
			if len(stroke) == 0 {
				continue
			}
			fmt.Fprintf(&content, "%.5f %.5f m\n", stroke[0].X-a.Rect.Min.X, a.Rect.Max.Y-stroke[0].Y)
			for _, point := range stroke {
				fmt.Fprintf(&content, "%.5f %.5f l\n", point.X-a.Rect.Min.X, a.Rect.Max.Y-point.Y)
			}
			if len(stroke) == 1 {
				fmt.Fprintf(&content, "%.5f %.5f l\n", stroke[0].X-a.Rect.Min.X, a.Rect.Max.Y-stroke[0].Y)
			}
			fmt.Fprintln(&content, "S")
		}
	case "text":
		if err := p.textAppearance(&content, resources, a, w, h); err != nil {
			return err
		}
	case "stamp":
		if err := p.textAppearance(&content, resources, a, w, h); err != nil {
			return err
		}
	case "image":
		if err := p.stampImage(dict, resources, a.Image); err != nil {
			return err
		}
		fmt.Fprintf(&content, "%.5f 0 0 %.5f 0 0 cm /StampImage Do\n", w, h)
	}
	fmt.Fprintln(&content, "Q")
	stream, err := p.doc.NewStreamDictForBuf([]byte(content.String()))
	if err != nil {
		return err
	}
	stream.Dict["Type"], stream.Dict["Subtype"] = types.Name("XObject"), types.Name("Form")
	stream.Dict["BBox"] = pdfArray(0, 0, bounds.Max.X-bounds.Min.X, bounds.Max.Y-bounds.Min.Y)
	stream.Dict["Resources"] = resources
	if err := stream.Encode(); err != nil {
		return err
	}
	ref, err := p.addObject(*stream)
	if err != nil {
		return err
	}
	ap, _ := p.doc.DereferenceDict(dict["AP"])
	if ap == nil {
		ap = types.Dict{}
	} else {
		ap = ap.Clone().(types.Dict)
	}
	ap["N"] = *ref
	dict["AP"] = ap
	return nil
}

func (p *annotPage) stampImage(dict, resources types.Dict, data []byte) error {
	if err := p.addAppearanceImage(resources, "StampImage", data); err != nil {
		return err
	}
	src, err := p.doc.NewStreamDictForBuf(data)
	if err != nil {
		return err
	}
	if err := src.Encode(); err != nil {
		return err
	}
	original, err := p.addObject(*src)
	if err != nil {
		return err
	}
	dict["GoOfficeImage"] = *original
	return nil
}

func (p *annotPage) addAppearanceImage(resources types.Dict, name string, data []byte) error {
	before := make(map[int]bool)
	for num, entry := range p.doc.Table {
		before[num] = !entry.Free
	}
	ref, _, _, err := model.CreateImageResource(p.doc.XRefTable, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("decode stamp image: %w", err)
	}
	for num, entry := range p.doc.Table {
		if !entry.Free && !before[num] {
			p.doc.Write.ObjNrs = append(p.doc.Write.ObjNrs, num)
		}
	}
	resources["XObject"] = types.Dict{name: *ref}
	return nil
}

func annotLine(a Annot) [2]Point {
	if a.Line[0] == a.Line[1] {
		return [2]Point{a.Rect.Min, a.Rect.Max}
	}
	return a.Line
}

func annotFontSize(a Annot) float64 {
	if a.FontSize > 0 {
		return a.FontSize
	}
	return 10
}

func (p *annotPage) textAppearance(out *strings.Builder, resources types.Dict, a Annot, w, h float64) error {
	if a.Contents == "" || w <= 4 || h <= 2 {
		return nil
	}
	size := geom.Size{W: float32(w), H: float32(h)}
	scale := min(3, math.Sqrt(2_000_000/(w*h)))
	if scale*min(w, h) < 1 {
		return nil
	}
	font := float32(annotFontSize(a))
	style := text.Style{Size: font, LineHeight: 1.4 * font, Lang: "zh-Hans", FontFamily: "PingFang SC, Microsoft YaHei, Noto Sans CJK SC, sans-serif"}
	layout := text.Shape(a.Contents, style, text.Options{MaxWidth: size.W - 4})
	var list paint.List
	ink := color.NRGBA{R: a.Color.R, G: a.Color.G, B: a.Color.B, A: 255}
	at := geom.Pt(2, 1)
	if a.Type == "stamp" {
		list.Transform(geom.Translate(size.W/2, size.H/2).Mul(geom.Rotate(-.16)).Mul(geom.Translate(-size.W/2, -size.H/2)))
		list.Stroke(geom.R(4, 8, size.W-8, size.H-16), geom.Rad(4), 2.5, ink)
		at = geom.Pt((size.W-layout.Width)/2, (size.H-layout.Height)/2)
	}
	list.Glyphs(at, layout.Glyphs, ink)
	if a.Type == "stamp" {
		list.Pop()
	}
	cpu := paint.NewCPU()
	if err := cpu.Render(&list, size, float32(scale)); err != nil {
		return err
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, cpu.Image()); err != nil {
		return err
	}
	if err := p.addAppearanceImage(resources, "TextImage", pngBytes.Bytes()); err != nil {
		return err
	}
	fmt.Fprintf(out, "%.5f 0 0 %.5f 0 0 cm /TextImage Do\n", w, h)
	return nil
}
