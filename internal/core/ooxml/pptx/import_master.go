package pptx

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

// ImportMaster makes a master and blank layout for a presentation format
// adapter, and registers both parts for subsequent OOXML saves.
func (p *Presentation) ImportMaster(name string, background dml.Paint, shapes []Shape) (*Layout, error) {
	ctx := context.Background()
	base := p.Masters[0]
	index := len(p.Masters) + 1
	masterPart := fmt.Sprintf("ppt/slideMasters/slideMaster%d.xml", index)
	layoutPart := fmt.Sprintf("ppt/slideLayouts/importedLayout%d.xml", index)
	template, err := p.readPart(ctx, base.PartName)
	if err != nil {
		return nil, err
	}
	root := *template
	cs := *root.Child(p.p, "cSld")
	cs.SetAttr("", "", "name", name)
	p.writeBackground(&cs, background)
	tree := cs.Child(p.p, "spTree")
	shapeList := &Slide{}
	for _, shape := range shapes {
		shapeList.AddShape(shape)
	}
	dml.ReplaceChild(&cs, tree, p.writeShapes(tree, shapeList.Shapes))
	dml.ReplaceChild(&root, root.Child(p.p, "cSld"), cs)

	p.pkg.AddPart(layoutPart, pptContentType+"slideLayout+xml", p.blankPart("sldLayout"))
	p.pkg.AddPart(masterPart, pptContentType+"slideMaster+xml", nil)
	p.pkg.AddRel(layoutPart, p.r+"/slideMaster", partTarget(masterPart))
	layoutID := p.pkg.AddRel(masterPart, p.r+"/slideLayout", partTarget(layoutPart))
	if theme := p.related(base.PartName, "theme", ""); theme != "" {
		p.pkg.AddRel(masterPart, p.r+"/theme", partTarget(theme))
	}
	old := root.Child(p.p, "sldLayoutIdLst")
	list := p.node(&root, "sldLayoutIdLst")
	entry := p.node(&list, "sldLayoutId")
	entry.SetAttr("", "", "id", strconv.Itoa(2147483650+index))
	entry.SetAttr(p.r, "r", "id", layoutID)
	list.Children = []xmlx.Node{entry}
	dml.ReplaceChild(&root, old, list)
	if err := p.updatePart(ctx, masterPart, root); err != nil {
		return nil, err
	}

	next := *p.root
	oldMasters := next.Child(p.p, "sldMasterIdLst")
	masters := *oldMasters
	id := p.node(&masters, "sldMasterId")
	id.SetAttr("", "", "id", strconv.Itoa(2147483647+index))
	id.SetAttr(p.r, "r", "id", p.pkg.AddRel(p.main, p.r+"/slideMaster", partTarget(masterPart)))
	masters.Children = append([]xmlx.Node(nil), masters.Children...)
	masters.Children = append(masters.Children, id)
	dml.ReplaceChild(&next, oldMasters, masters)
	p.root, p.listDirty = &next, true

	m := &Master{Name: name, PartName: masterPart, Theme: base.Theme, Shapes: shapes,
		SlideStyle: SlideStyle{ShowMasterShapes: true, Background: background}}
	l := &Layout{Name: "空白", Kind: "blank", PartName: layoutPart, Master: m,
		SlideStyle: SlideStyle{ShowMasterShapes: true}}
	m.Layouts = []*Layout{l}
	p.Masters = append(p.Masters, m)
	p.Layouts = append(p.Layouts, l)
	return l, nil
}

// PictureData reads an embedded picture belonging to a master or layout.
func (p *Presentation) PictureData(part, id string) []byte {
	if part == "" || id == "" {
		return nil
	}
	asset := p.pkg.Part(p.related(strings.TrimPrefix(part, "/"), "image", id))
	if asset == nil {
		return nil
	}
	return asset.Data()
}
