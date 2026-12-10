package pptx

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

var (
	ErrLayoutInUse = errors.New("slide layout is in use")
	ErrLastLayout  = errors.New("cannot remove the master's last layout")
)

func (p *Presentation) EditMaster(m *Master, background dml.Paint, shapes []Shape) error {
	if m == nil || !slices.Contains(p.Masters, m) {
		return errors.New("unknown slide master")
	}
	if err := p.editTemplate(m.PartName, m.Name, background, shapes); err != nil {
		return err
	}
	m.Background, m.Shapes = background, shapes
	return nil
}

func (p *Presentation) EditLayout(l *Layout, name string, background dml.Paint, shapes []Shape) error {
	if l == nil || !slices.Contains(p.Layouts, l) || strings.TrimSpace(name) == "" {
		return errors.New("invalid slide layout or name")
	}
	if err := p.editTemplate(l.PartName, name, background, shapes); err != nil {
		return err
	}
	l.Name, l.Background, l.Shapes = name, background, shapes
	return nil
}

func (p *Presentation) editTemplate(part, name string, background dml.Paint, shapes []Shape) error {
	ctx := context.Background()
	root, err := p.readPart(ctx, part)
	if err != nil {
		return err
	}
	content := root.Child(p.p, "cSld")
	tree := content.Child(p.p, "spTree")
	if tree == nil {
		return fmt.Errorf("%s: missing shape tree", part)
	}
	next := *content
	dml.SetString(&next, "name", content.Get("", "name"), name)
	dml.ReplaceChild(&next, tree, p.writeShapes(tree, shapes))
	p.writeBackground(&next, background)
	dml.ReplaceChild(root, content, next)
	return p.updatePart(ctx, part, *root)
}

// CreateLayout makes a blank layout or copies a layout and its part relationships.
func (p *Presentation) CreateLayout(m *Master, source *Layout, name string) (*Layout, error) {
	if m == nil || !slices.Contains(p.Masters, m) || strings.TrimSpace(name) == "" ||
		(source != nil && !slices.Contains(m.Layouts, source)) {
		return nil, errors.New("invalid master, source layout, or name")
	}
	ctx := context.Background()
	master, err := p.readPart(ctx, m.PartName)
	if err != nil {
		return nil, err
	}
	index := 1
	part := p.newPartName("slideLayouts", "slideLayout", &index)
	data := p.blankPart("sldLayout")
	if source != nil {
		data = p.pkg.Part(source.PartName).Data()
	}
	root, err := xmlx.Parse(data)
	if err != nil {
		return nil, err
	}
	content := root.Child(p.p, "cSld")
	if content == nil {
		return nil, errors.New("missing layout content")
	}
	content.SetAttr("", "", "name", name)
	root.SetAttr("", "", "preserve", "1")
	if source == nil {
		root.SetAttr("", "", "type", "blank")
		colors := p.node(root, "clrMapOvr")
		colors.Children = []xmlx.Node{xmlx.NewElement(&colors, p.a, "a", "masterClrMapping")}
		root.Children = append(root.Children, colors)
	}
	p.pkg.AddPart(part, pptContentType+"slideLayout+xml", nil)
	if err := p.updatePart(ctx, part, *root); err != nil {
		p.pkg.RemovePart(part)
		return nil, err
	}
	if source == nil {
		p.pkg.AddRel(part, p.r+"/slideMaster", partTarget(m.PartName))
	} else {
		p.copyRels(source.PartName, part, nil)
	}
	old := master.Child(p.p, "sldLayoutIdLst")
	list := dml.Element(master, old, p.p, "p", "sldLayoutIdLst")
	id := int64(2147483648)
	for _, entry := range list.Elements(p.p, "sldLayoutId") {
		id = max(id, entry.Int64("", "id")+1)
	}
	entry := p.node(&list, "sldLayoutId")
	entry.SetAttr("", "", "id", strconv.FormatInt(id, 10))
	entry.SetAttr(p.r, "r", "id", p.pkg.AddRel(m.PartName, p.r+"/slideLayout", partTarget(part)))
	list.Children = append(slices.Clone(list.Children), entry)
	if old == nil {
		dml.InsertBefore(master, list, func(n *xmlx.Node) bool {
			return n.Is(p.p, "transition") || n.Is(p.p, "timing") || n.Is(p.p, "txStyles") || n.Is(p.p, "extLst")
		})
	} else {
		dml.ReplaceChild(master, old, list)
	}
	if err := p.updatePart(ctx, m.PartName, *master); err != nil {
		p.pkg.RemovePart(part)
		return nil, err
	}
	l := &Layout{SlideStyle: p.slideStyle(root), Name: name, Kind: root.Get("", "type"), PartName: part,
		Master: m, Shapes: p.readShapes(content.Child(p.p, "spTree"), part)}
	m.Layouts = append(m.Layouts, l)
	p.Layouts = append(p.Layouts, l)
	return l, nil
}

func (p *Presentation) DeleteLayout(l *Layout) error {
	if l == nil || l.Master == nil || !slices.Contains(p.Layouts, l) {
		return errors.New("unknown slide layout")
	}
	for _, s := range p.Slides {
		if s.Layout == l {
			return ErrLayoutInUse
		}
	}
	for s := range p.detached {
		if s.Layout == l {
			return ErrLayoutInUse
		}
	}
	m := l.Master
	if len(m.Layouts) <= 1 {
		return ErrLastLayout
	}
	ctx := context.Background()
	root, err := p.readPart(ctx, m.PartName)
	if err != nil {
		return err
	}
	if old := root.Child(p.p, "sldLayoutIdLst"); old != nil {
		list := *old
		list.Children = slices.DeleteFunc(slices.Clone(old.Children), func(n xmlx.Node) bool {
			return n.Is(p.p, "sldLayoutId") && p.related(m.PartName, "slideLayout", n.Get(p.r, "id")) == l.PartName
		})
		dml.ReplaceChild(root, old, list)
		if err := p.updatePart(ctx, m.PartName, *root); err != nil {
			return err
		}
	}
	p.pkg.RemovePart(l.PartName)
	p.Layouts = slices.DeleteFunc(p.Layouts, func(item *Layout) bool { return item == l })
	m.Layouts = slices.DeleteFunc(m.Layouts, func(item *Layout) bool { return item == l })
	return nil
}

// SetMasterTheme updates a single master, including when its theme part was shared.
func (p *Presentation) SetMasterTheme(m *Master, major, minor string, colors map[string]string) error {
	if m == nil || !slices.Contains(p.Masters, m) {
		return errors.New("unknown slide master")
	}
	ctx := context.Background()
	name := p.related(m.PartName, "theme", "")
	var root *xmlx.Node
	var err error
	if name == "" {
		root, err = xmlx.Parse([]byte(defaultThemeXML(p.a)))
	} else {
		root, err = p.readPart(ctx, name)
	}
	if err != nil {
		return err
	}
	elements := root.Child(p.a, "themeElements")
	scheme := elements.Child(p.a, "clrScheme")
	fonts := elements.Child(p.a, "fontScheme")
	if scheme == nil || fonts == nil {
		return errors.New("missing theme color or font scheme")
	}
	for key, value := range colors {
		old := scheme.Child(p.a, key)
		if old == nil || len(value) != 6 || strings.Trim(value, "0123456789abcdefABCDEF") != "" {
			return errors.New("invalid theme color")
		}
		item := *old
		rgb := xmlx.NewElement(&item, p.a, "a", "srgbClr")
		rgb.SetAttr("", "", "val", strings.ToUpper(value))
		item.Children = []xmlx.Node{rgb}
		dml.ReplaceChild(scheme, old, item)
	}
	for i, key := range []string{"majorFont", "minorFont"} {
		font := fonts.Child(p.a, key)
		if latin := font.Child(p.a, "latin"); latin != nil {
			latin.SetAttr("", "", "typeface", [2]string{major, minor}[i])
		}
	}
	shared := name == "" || slices.ContainsFunc(p.Masters, func(other *Master) bool {
		return other != m && p.related(other.PartName, "theme", "") == name
	})
	if shared {
		index := 1
		part := p.newPartName("theme", "theme", &index)
		p.pkg.AddPart(part, "application/vnd.openxmlformats-officedocument.theme+xml", nil)
		if err := p.updatePart(ctx, part, *root); err != nil {
			p.pkg.RemovePart(part)
			return err
		}
		p.copyRels(name, part, nil)
		for _, rel := range p.pkg.Rels(m.PartName) {
			if rel.Type == p.r+"/theme" {
				p.pkg.RemoveRelationship(m.PartName, rel.ID)
			}
		}
		p.pkg.AddRel(m.PartName, p.r+"/theme", partTarget(part))
	} else if err := p.updatePart(ctx, name, *root); err != nil {
		return err
	}
	theme := dml.ReadTheme(root, p.a)
	// A ribbon theme switch may already be pending for the whole presentation.
	if p.themeDirty && m.Theme != nil {
		theme.Name = m.Theme.Name
		updated := maps.Clone(m.Theme.Colors)
		if updated == nil {
			updated = map[string]dml.Color{}
		}
		for key := range colors {
			updated[key] = theme.Colors[key]
		}
		theme.Colors = updated
	}
	m.Theme = theme
	if m == p.Masters[0] {
		p.Theme = theme
	}
	return nil
}
