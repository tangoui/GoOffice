package engine

import (
	"bytes"
	"fmt"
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
	case "rect", "link":
		inset := min(a.Width/2, w/2, h/2)
		if a.Width > 0 {
			fmt.Fprintf(&content, "%.5f %.5f %.5f %.5f re S\n", inset, inset, w-2*inset, h-2*inset)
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
		fmt.Fprintf(&content, "%.5f %.5f %.5f %.5f %.5f %.5f c S\n", x+k*rx, y-ry, x+rx, y-k*ry, x+rx, y)
	case "line", "arrow":
		inset := min(a.Width/2, w/2, h/2)
		x, y := w-inset, inset
		fmt.Fprintf(&content, "%.5f %.5f m %.5f %.5f l S\n", inset, h-inset, x, y)
		if a.Type == "arrow" {
			length := min(math.Hypot(w, h)/3, max(6, 3*a.Width))
			angle := math.Atan2(h, -w)
			fmt.Fprintf(&content, "%.5f %.5f m %.5f %.5f l %.5f %.5f l S\n",
				x+length*math.Cos(angle-0.45), y+length*math.Sin(angle-0.45), x, y,
				x+length*math.Cos(angle+0.45), y+length*math.Sin(angle+0.45))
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
		resources["Font"] = types.Dict{"Helv": types.Dict{"Type": types.Name("Font"), "Subtype": types.Name("Type1"),
			"BaseFont": types.Name("Helvetica"), "Encoding": types.Name("WinAnsiEncoding")}}
		lineY := h - 12
		for _, line := range strings.Split(a.Contents, "\n") {
			if lineY < 0 {
				break
			}
			display := strings.Map(func(r rune) rune {
				if r < 32 || r > 126 {
					return '?'
				}
				return r
			}, line)
			fmt.Fprintf(&content, "BT /Helv 10 Tf 2 %.5f Td <%x> Tj ET\n", lineY, []byte(display))
			lineY -= 12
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
	resources["XObject"] = types.Dict{"StampImage": *ref}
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
