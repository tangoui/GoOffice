package pptx

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

const inkNS = "http://www.w3.org/2003/InkML"
const presentation2010 = "http://schemas.microsoft.com/office/powerpoint/2010/main"

type InkPoint struct{ X, Y float64 }

type InkStroke struct {
	Tool, Color string
	Width       float64    // Fraction of slide width.
	Points      []InkPoint // Fractions of slide width and height.
}

func (s *Slide) Ink() []InkStroke { return s.ink }

func (s *Slide) SetInk(strokes []InkStroke) error {
	p := s.pres
	if p == nil {
		return fmt.Errorf("uninitialized slide")
	}
	ink := make([]InkStroke, 0, len(strokes))
	for _, stroke := range strokes {
		if len(stroke.Points) == 0 || !validInkStroke(stroke) {
			return fmt.Errorf("invalid ink stroke")
		}
		stroke.Points = slices.Clone(stroke.Points)
		ink = append(ink, stroke)
	}
	old := s.inkRel
	if len(ink) != 0 {
		data, err := encodeInk(ink)
		if err != nil {
			return err
		}
		counter := 1
		pkgPart := p.newPartName("ink", "ink", &counter)
		p.pkg.AddPart(pkgPart, "application/inkml+xml", data)
		s.inkRel = p.pkg.AddRel(s.part, p.r+"/ink", partTarget(pkgPart))
		tree := s.root.Child(p.p, "cSld").Child(p.p, "spTree")
		content := p.node(tree, "contentPart")
		content.SetAttr(p.r, "r", "id", s.inkRel)
		nv := xmlx.NewElement(&content, presentation2010, "p14", "nvContentPartPr")
		properties := p.node(&nv, "cNvPr")
		s.nextShapeID++
		properties.SetAttr("", "", "id", strconv.Itoa(s.nextShapeID))
		properties.SetAttr("", "", "name", "Ink")
		nv.Children = []xmlx.Node{properties, xmlx.NewElement(&nv, presentation2010, "p14", "cNvContentPartPr")}
		frame := xmlx.NewElement(&content, presentation2010, "p14", "xfrm")
		dml.WriteXfrm(&frame, p.a, dml.Xfrm{ExtCX: p.SlideWEMU, ExtCY: p.SlideHEMU}, false)
		content.Children = []xmlx.Node{nv, frame}
		s.Shapes = append(s.Shapes, &RawShape{ID: s.nextShapeID, Node: content})
	} else {
		s.inkRel = ""
	}
	if old != "" {
		s.Shapes = slices.DeleteFunc(s.Shapes, func(shape Shape) bool {
			raw, ok := shape.(*RawShape)
			return ok && raw.Node.Is(p.p, "contentPart") && raw.Node.Get(p.r, "id") == old
		})
		p.pkg.RemoveRelationship(s.part, old)
	}
	s.ink = ink
	s.Touch()
	return nil
}

func validInkStroke(s InkStroke) bool {
	if s.Tool != "pen" && s.Tool != "highlighter" || !(s.Width > 0 && s.Width <= .2) ||
		len(s.Color) != 6 || strings.Trim(s.Color, "0123456789abcdefABCDEF") != "" {
		return false
	}
	for _, pt := range s.Points {
		if !(pt.X >= 0 && pt.X <= 1 && pt.Y >= 0 && pt.Y <= 1) {
			return false
		}
	}
	return true
}

func encodeInk(strokes []InkStroke) ([]byte, error) {
	root := xmlx.NewElement(nil, inkNS, "ink", "ink")
	root.SetAttr("", "", "documentID", "OnePage Office")
	format := xmlx.NewElement(&root, inkNS, "ink", "traceFormat")
	for _, key := range []string{"X", "Y"} {
		channel := xmlx.NewElement(&format, inkNS, "ink", "channel")
		channel.SetAttr("", "", "name", key)
		channel.SetAttr("", "", "type", "decimal")
		format.Children = append(format.Children, channel)
	}
	definitions := xmlx.NewElement(&root, inkNS, "ink", "definitions")
	var traces []xmlx.Node
	for i, stroke := range strokes {
		id := "brush" + strconv.Itoa(i)
		brush := xmlx.NewElement(&definitions, inkNS, "ink", "brush")
		brush.SetAttr(xmlx.XMLNamespace, "xml", "id", id)
		for _, property := range []struct{ name, value, units string }{
			{"color", "#" + stroke.Color, ""}, {"width", strconv.FormatFloat(stroke.Width*10000, 'g', -1, 64), ""},
			{"transparency", map[string]string{"pen": "0", "highlighter": "0.62"}[stroke.Tool], ""},
		} {
			prop := xmlx.NewElement(&brush, inkNS, "ink", "brushProperty")
			prop.SetAttr("", "", "name", property.name)
			prop.SetAttr("", "", "value", property.value)
			brush.Children = append(brush.Children, prop)
		}
		definitions.Children = append(definitions.Children, brush)
		trace := xmlx.NewElement(&root, inkNS, "ink", "trace")
		trace.SetAttr("", "", "brushRef", "#"+id)
		var points []string
		for _, pt := range stroke.Points {
			points = append(points, strconv.FormatFloat(pt.X*10000, 'f', -1, 64)+" "+strconv.FormatFloat(pt.Y*10000, 'f', -1, 64))
		}
		trace.SetText(strings.Join(points, ", "))
		traces = append(traces, trace)
	}
	root.Children = append([]xmlx.Node{definitions, format}, traces...)
	var out bytes.Buffer
	if err := root.Encode(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (s *Slide) readInk() {
	p := s.pres
	for _, shape := range s.Shapes {
		raw, ok := shape.(*RawShape)
		if !ok || !raw.Node.Is(p.p, "contentPart") {
			continue
		}
		s.nextShapeID = max(s.nextShapeID, raw.Node.Child(presentation2010, "nvContentPartPr").Child(p.p, "cNvPr").Int("", "id"))
		id := raw.Node.Get(p.r, "id")
		part := p.pkg.Part(p.related(s.part, "ink", id))
		if part == nil || len(part.Data()) > 16<<20 {
			continue
		}
		root, err := xmlx.Parse(part.Data())
		if err != nil || !root.Is(inkNS, "ink") || root.Get("", "documentID") != "OnePage Office" {
			continue
		}
		brushes := map[string]InkStroke{}
		for _, brush := range root.Child(inkNS, "definitions").Elements(inkNS, "brush") {
			stroke := InkStroke{Tool: "pen"}
			for _, prop := range brush.Elements(inkNS, "brushProperty") {
				value := prop.Get("", "value")
				switch prop.Get("", "name") {
				case "color":
					stroke.Color = strings.TrimPrefix(value, "#")
				case "width":
					size, _ := strconv.ParseFloat(value, 64)
					stroke.Width = size / 10000
				case "transparency":
					transparency, _ := strconv.ParseFloat(value, 64)
					if transparency > 0 {
						stroke.Tool = "highlighter"
					}
				}
			}
			brushes["#"+brush.Get(xmlx.XMLNamespace, "id")] = stroke
		}
		for _, trace := range root.Elements(inkNS, "trace") {
			stroke := brushes[trace.Get("", "brushRef")]
			for _, coordinate := range strings.Split(trace.Content(), ",") {
				pair := strings.Fields(coordinate)
				if len(pair) != 2 {
					continue
				}
				x, e1 := strconv.ParseFloat(pair[0], 64)
				y, e2 := strconv.ParseFloat(pair[1], 64)
				if e1 == nil && e2 == nil && !math.IsNaN(x+y) {
					stroke.Points = append(stroke.Points, InkPoint{X: x / 10000, Y: y / 10000})
				}
			}
			if len(stroke.Points) > 0 && validInkStroke(stroke) {
				s.ink = append(s.ink, stroke)
			}
		}
		s.inkRel = id
		break
	}
}
