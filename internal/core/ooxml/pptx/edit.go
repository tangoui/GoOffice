package pptx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"path"
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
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

// SetSlideOrder updates the visible slide list while retaining parts in memory
// so the editor can restore deleted slides. Save excludes detached parts.
func (p *Presentation) SetSlideOrder(order []*Slide) {
	if p.detached == nil {
		p.detached = map[*Slide]bool{}
	}
	for _, slide := range p.Slides {
		p.detached[slide] = true
	}
	for _, slide := range order {
		delete(p.detached, slide)
	}
	p.Slides = slices.Clone(order)
	p.listDirty = true
	p.refreshSlideNumbers()
}

func (p *Presentation) packageForSave(ctx context.Context) (*opc.Package, error) {
	if len(p.detached) == 0 {
		return p.pkg, nil
	}
	var encoded bytes.Buffer
	if err := p.pkg.SaveContext(ctx, &encoded); err != nil {
		return nil, err
	}
	copy, err := opc.OpenContext(ctx, bytes.NewReader(encoded.Bytes()), int64(encoded.Len()))
	if err != nil {
		return nil, err
	}
	for slide := range p.detached {
		copy.RemovePart(slide.part)
		if slide.notesPart != "" && !slices.ContainsFunc(p.Slides, func(current *Slide) bool { return current.notesPart == slide.notesPart }) {
			copy.RemovePart(slide.notesPart)
		}
	}
	return copy, nil
}

// ImportShapeLinks recreates picture and chart relationships on the target
// slide for detached shapes copied from another slide.
func (s *Slide) ImportShapeLinks(source *Slide, shapes []Shape) error {
	if s == source || source == nil {
		return nil
	}
	if s.pres == nil || source.pres == nil {
		return fmt.Errorf("uninitialized slide")
	}
	type linkEdit struct {
		id    *string
		value string
	}
	var updates []linkEdit
	parts := map[string]string{}
	var copyPart func(string) (string, error)
	copyPart = func(name string) (string, error) {
		from, to := source.pres.pkg, s.pres.pkg
		if from == to {
			return name, nil
		}
		if result := parts[name]; result != "" {
			return result, nil
		}
		part := from.Part(name)
		if part == nil {
			return "", fmt.Errorf("part %s missing", name)
		}
		out := name
		for i := 1; to.Part(out) != nil; i++ {
			ext := path.Ext(name)
			out = fmt.Sprintf("%s-paste-%d%s", strings.TrimSuffix(name, ext), i, ext)
		}
		parts[name] = out
		to.AddPart(out, part.ContentType, part.Data())
		for _, rel := range from.Rels(name) {
			if !rel.External {
				target, err := copyPart(opc.Resolve(name, rel.Target))
				if err != nil {
					return "", err
				}
				rel.Target = partTarget(target)
			}
			if to.AddRelationship(out, rel) == "" {
				return "", fmt.Errorf("relationship %s could not be copied", rel.ID)
			}
		}
		return out, nil
	}
	copyLink := func(id *string) error {
		if id == nil || *id == "" {
			return nil
		}
		for _, rel := range source.pres.pkg.Rels(source.part) {
			if rel.ID != *id {
				continue
			}
			if !rel.External {
				target, err := copyPart(opc.Resolve(source.part, rel.Target))
				if err != nil {
					return err
				}
				rel.Target = partTarget(target)
			}
			rel.ID = ""
			newID := s.pres.pkg.AddRelationship(s.part, rel)
			if newID == "" {
				return fmt.Errorf("无法复制对象资源")
			}
			updates = append(updates, linkEdit{id, newID})
			return nil
		}
		return fmt.Errorf("找不到对象资源 %s", *id)
	}
	var firstError error
	walkShapes(shapes, func(shape Shape) {
		if firstError != nil {
			return
		}
		switch x := shape.(type) {
		case *SpShape:
			firstError = copyLink(&x.ClickRelID)
		case *Pic:
			firstError = copyLink(&x.RelID)
		case *GraphicFrame:
			firstError = copyLink(&x.RelID)
			if firstError == nil && x.Attachment != nil {
				copy := *x.Attachment
				x.Attachment = &copy
				firstError = copyLink(&copy.IconID)
			}
		}
	})
	if firstError != nil {
		return firstError
	}
	for _, item := range updates {
		*item.id = item.value
	}
	return nil
}
