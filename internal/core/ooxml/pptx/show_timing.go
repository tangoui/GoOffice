package pptx

import (
	"bytes"
	"context"
	"path"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

// UseShowTimings reports whether recorded timings are enabled for normal playback.
// OOXML defaults the attribute to true when the presentation has no preference.
func (p *Presentation) UseShowTimings() bool {
	name := p.related(p.main, "presProps", "")
	if name == "" {
		return true
	}
	root, err := p.readPart(context.Background(), name)
	if err != nil {
		return true
	}
	value := root.Child(p.p, "showPr").Get("", "useTimings")
	return value != "0" && value != "false"
}

func (p *Presentation) SetUseShowTimings(use bool) error {
	name := p.related(p.main, "presProps", "")
	root, err := p.xmlList(context.Background(), name, "presentationPr")
	if err != nil {
		return err
	}
	old := root.Child(p.p, "showPr")
	show := dml.Element(root, old, p.p, "p", "showPr")
	value := "0"
	if use {
		value = "1"
	}
	show.SetAttr("", "", "useTimings", value)
	if old != nil {
		dml.ReplaceChild(root, old, show)
	} else {
		dml.InsertBefore(root, show, func(node *xmlx.Node) bool {
			return node.Is(p.p, "clrMru") || node.Is(p.p, "extLst")
		})
	}
	var encoded bytes.Buffer
	if err := root.Encode(&encoded); err != nil {
		return err
	}
	if name == "" {
		name = path.Join(path.Dir(p.main), "presProps.xml")
		if p.pkg.Part(name) != nil {
			num := 1
			name = p.newPartName("", "presProps", &num)
		}
		p.pkg.AddPart(name, pptContentType+"presProps+xml", encoded.Bytes())
		p.pkg.AddRel(p.main, p.r+"/presProps", partTarget(name))
	} else {
		p.pkg.Part(name).SetData(encoded.Bytes())
	}
	return nil
}
