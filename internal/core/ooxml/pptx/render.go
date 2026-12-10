package pptx

import (
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
	"strconv"
)

type SlideStyle struct {
	Background       dml.Paint
	ColorMap         map[string]string
	ShowMasterShapes bool
}

func (p *Presentation) slideStyle(root *xmlx.Node) SlideStyle {
	custom := root.Child(p.p, "clrMapOvr").Child(p.a, "overrideClrMapping")
	if custom == nil {
		custom = root.Child(p.p, "clrMap")
	}
	colors := map[string]string{}
	if custom != nil {
		for _, a := range custom.Attr {
			if a.Name.Space == "" {
				colors[a.Name.Local] = a.Value
			}
		}
	}
	bg := root.Child(p.p, "cSld").Child(p.p, "bg")
	background := dml.ReadPaint(bg.Child(p.p, "bgPr"), p.a)
	if ref := bg.Child(p.p, "bgRef"); ref != nil && background.Kind == "" {
		background = dml.Paint{Kind: "solidFill", Color: dml.ReadColor(ref, p.a)}
	}
	show := root.Get("", "showMasterSp")
	return SlideStyle{Background: background, ColorMap: colors, ShowMasterShapes: show != "0" && show != "false"}
}

// ImageData reads an embedded asset without following external links.
func (p *Presentation) ImageData(slide *Slide, id string) ([]byte, error) {
	return p.relatedData(slide, "image", id)
}

func (p *Presentation) ChartData(slide *Slide, id string) ([]byte, error) {
	return p.relatedData(slide, "chart", id)
}

func (p *Presentation) relatedData(slide *Slide, kind, id string) ([]byte, error) {
	if p.pkg == nil || slide == nil || id == "" {
		return nil, nil
	}
	part := p.pkg.Part(p.related(slide.part, kind, id))
	if part == nil {
		return nil, nil
	}
	return part.Data(), nil
}

func (s *SpShape) DrawingProperties() *xmlx.Node {
	if s.source == nil {
		return nil
	}
	return s.source.Child(s.source.Namespace(), "spPr")
}
func (s *SpShape) StyleReferences() *xmlx.Node {
	if s.source == nil {
		return nil
	}
	return s.source.Child(s.source.Namespace(), "style")
}
func (s *Pic) Crop() (left, top, right, bottom string) {
	if c := s.cropOverride; c != nil {
		return strconv.Itoa(c[0]), strconv.Itoa(c[1]), strconv.Itoa(c[2]), strconv.Itoa(c[3])
	}
	if s.source == nil {
		return
	}
	fill := s.source.Child(s.source.Namespace(), "blipFill")
	src := fill.Child(dml.Namespace, "srcRect")
	if src == nil {
		src = fill.Child(dml.StrictNamespace, "srcRect")
	}
	return src.Get("", "l"), src.Get("", "t"), src.Get("", "r"), src.Get("", "b")
}

func (c TableCell) Properties() *xmlx.Node {
	if c.source == nil {
		return nil
	}
	return c.source.Child(c.source.Namespace(), "tcPr")
}

func (s *Pic) SetCrop(rect [4]int) { s.cropOverride = &rect }
