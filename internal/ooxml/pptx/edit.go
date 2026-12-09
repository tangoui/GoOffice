package pptx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"path"
	"strings"

	"gooffice/internal/ooxml/dml"
	"gooffice/internal/ooxml/xmlx"
)

func (s *Slide) AddPicture(data []byte, name string, xfrm dml.Xfrm) (*Pic, error) {
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return s.embedPicture(data, format, name, xfrm)
}

func (s *Slide) embedPicture(data []byte, format, name string, xfrm dml.Xfrm) (*Pic, error) {
	id, err := s.pictureLink(data, format)
	if err != nil {
		return nil, err
	}
	pic := &Pic{Name: name, RelID: id, Xfrm: xfrm}
	s.AddShape(pic)
	return pic, nil
}

func (s *Slide) pictureLink(data []byte, format string) (string, error) {
	p := s.pres
	if p == nil {
		return "", fmt.Errorf("uninitialized slide")
	}
	mime := "image/" + format
	if format != "png" && format != "jpeg" && format != "gif" {
		return "", fmt.Errorf("unsupported image format %q", format)
	}
	sum := sha256.Sum256(data)
	file := path.Join(path.Dir(p.main), "media", fmt.Sprintf("image-%x.%s", sum[:12], format))
	if p.pkg.Part(file) == nil {
		p.pkg.AddPart(file, mime, data)
	}
	id := p.pkg.AddRel(s.part, p.r+"/image", partTarget(file))
	if id == "" {
		return "", fmt.Errorf("could not add picture relationship")
	}
	return id, nil
}

func (p *Presentation) SetTheme(theme *dml.Theme) {
	p.Theme = theme
	for _, m := range p.Masters {
		m.Theme = theme
	}
	p.themeDirty = true
}

func (p *Presentation) writeThemes(ctx context.Context) error {
	for _, m := range p.Masters {
		if m.Theme == nil {
			continue
		}
		name := p.related(m.PartName, "theme", "")
		if name == "" {
			continue
		}
		root, err := p.readPart(ctx, name)
		if err != nil {
			return err
		}
		elements := root.Child(p.a, "themeElements")
		scheme := elements.Child(p.a, "clrScheme")
		if scheme == nil {
			continue
		}
		fresh := *scheme
		fresh.SetAttr("", "", "name", m.Theme.Name)
		for _, key := range []string{"dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"} {
			col := m.Theme.Colors[key]
			if col.Kind == "" {
				continue
			}
			old := fresh.Child(p.a, key)
			item := dml.Element(&fresh, old, p.a, "a", key)
			item.Children = nil
			value := xmlx.NewElement(&item, p.a, "a", col.Kind)
			value.SetAttr("", "", "val", col.Value)
			if col.Fallback != "" {
				value.SetAttr("", "", "lastClr", col.Fallback)
			}
			item.Children = []xmlx.Node{value}
			dml.ReplaceChild(&fresh, old, item)
		}
		e := *elements
		dml.ReplaceChild(&e, scheme, fresh)
		dml.ReplaceChild(root, elements, e)
		root.SetAttr("", "", "name", m.Theme.Name)
		if err := p.updatePart(ctx, name, *root); err != nil {
			return err
		}
	}
	return nil
}

func (p *Presentation) syncLayout(s *Slide) {
	if s.Layout == nil {
		return
	}
	for _, rel := range p.pkg.Rels(s.part) {
		if strings.HasSuffix(rel.Type, "/slideLayout") {
			if p.related(s.part, "slideLayout", rel.ID) == s.Layout.PartName {
				return
			}
			p.pkg.RemoveRelationship(s.part, rel.ID)
		}
	}
	p.pkg.AddRel(s.part, p.r+"/slideLayout", partTarget(s.Layout.PartName))
}

func (p *Presentation) writeBackground(cs *xmlx.Node, bg dml.Paint) {
	old := cs.Child(p.p, "bg")
	if bg == p.slideStyleFromContent(cs) {
		return
	}
	if bg.Kind == "" {
		dml.RemoveChild(cs, old)
		return
	}
	node := p.node(cs, "bg")
	props := p.node(&node, "bgPr")
	dml.WritePaint(&props, p.a, bg)
	node.Children = []xmlx.Node{props}
	if old != nil {
		dml.ReplaceChild(cs, old, node)
	} else {
		dml.InsertBefore(cs, node, func(n *xmlx.Node) bool { return n.Is(p.p, "spTree") })
	}
}

func (p *Presentation) slideStyleFromContent(cs *xmlx.Node) dml.Paint {
	bg := cs.Child(p.p, "bg")
	out := dml.ReadPaint(bg.Child(p.p, "bgPr"), p.a)
	if ref := bg.Child(p.p, "bgRef"); ref != nil && out.Kind == "" {
		out = dml.Paint{Kind: "solidFill", Color: dml.ReadColor(ref, p.a)}
	}
	return out
}

func (s *Slide) ReplacePicture(pic *Pic, data []byte) error {
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return err
	}
	id, err := s.pictureLink(data, format)
	if err != nil {
		return err
	}
	pic.RelID, pic.Linked = id, false
	s.Touch()
	return nil
}
