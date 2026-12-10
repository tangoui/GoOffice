package docx

import (
	"fmt"
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
)

type WordArt struct {
	Text, Color         string
	Shadow              bool
	WidthEMU, HeightEMU int64
	state               nodeState
}

func (*WordArt) isInline() {}

func (d *Document) readWordArt(pict *xmlx.Node, state nodeState) *WordArt {
	shape := descendant(pict, vml, "shape")
	id := shape.Get("", "id")
	if id == watermarkID || strings.HasPrefix(id, "PowerPlusWaterMarkObject") {
		return nil
	}
	value := shape.Child(vml, "textpath")
	if value == nil || value.Get("", "string") == "" {
		return nil
	}
	art := &WordArt{Text: value.Get("", "string"), Color: strings.TrimPrefix(shape.Get("", "fillcolor"), "#"),
		Shadow: shape.Child(vml, "shadow").Get("", "on") == "t", state: state}
	for _, option := range strings.Split(shape.Get("", "style"), ";") {
		name, val, _ := strings.Cut(option, ":")
		switch strings.TrimSpace(name) {
		case "width":
			art.WidthEMU = vmlLength(strings.TrimSpace(val))
		case "height":
			art.HeightEMU = vmlLength(strings.TrimSpace(val))
		}
	}
	return art
}

func (d *Document) writeWordArt(parent *xmlx.Node, art *WordArt) xmlx.Node {
	if art.state.source != nil {
		return *art.state.source
	}
	r := d.node(parent, "r")
	pict := d.node(&r, "pict")
	shape := xmlx.NewElement(&pict, vml, "v", "shape")
	shape.SetAttr(oleNamespace, "o", "spt", "136")
	shape.SetAttr("", "", "coordsize", "21600,21600")
	shape.SetAttr("", "", "path", "m0,10800l21600,10800e")
	shape.SetAttr("", "", "style", fmt.Sprintf("width:%gpt;height:%gpt", float64(art.WidthEMU)/12700, float64(art.HeightEMU)/12700))
	shape.SetAttr("", "", "fillcolor", "#"+art.Color)
	shape.SetAttr("", "", "stroked", "f")
	path := xmlx.NewElement(&shape, vml, "v", "path")
	path.SetAttr("", "", "textpathok", "t")
	t := xmlx.NewElement(&shape, vml, "v", "textpath")
	t.SetAttr("", "", "on", "t")
	t.SetAttr("", "", "fitshape", "t")
	t.SetAttr("", "", "string", art.Text)
	t.SetAttr("", "", "style", "font-family:Arial;font-weight:bold")
	shape.Children = []xmlx.Node{path, t}
	if art.Shadow {
		s := xmlx.NewElement(&shape, vml, "v", "shadow")
		s.SetAttr("", "", "on", "t")
		s.SetAttr("", "", "color", "#334155")
		s.SetAttr("", "", "opacity", "0.45")
		s.SetAttr("", "", "offset", "2pt,2pt")
		shape.Children = append(shape.Children, s)
	}
	pict.Children = []xmlx.Node{shape}
	r.Children = []xmlx.Node{pict}
	return r
}
