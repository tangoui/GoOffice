package pptx

import (
	"context"
	"errors"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

type PaperMasterKind string

const (
	HandoutMaster PaperMasterKind = "handoutMaster"
	NotesMaster   PaperMasterKind = "notesMaster"
)

type PaperMaster struct {
	SlideStyle
	PartName string
	Shapes   []Shape
}

func (p *Presentation) PaperMaster(kind PaperMasterKind) *PaperMaster {
	return p.paperMasters[kind]
}

func (p *Presentation) PaperSize() (width, height int64) {
	size := p.root.Child(p.p, "notesSz")
	width, height = size.Int64("", "cx"), size.Int64("", "cy")
	if width <= 0 || height <= 0 {
		return 7556500, 10693400
	}
	return width, height
}

func (m *PaperMaster) Placeholder(kind string) *SpShape {
	if m != nil {
		for _, item := range m.Shapes {
			if shape, ok := item.(*SpShape); ok && shape.Placeholder != nil && shape.Placeholder.Type == kind {
				return shape
			}
		}
	}
	return nil
}

func (m *PaperMaster) Text(kind string) string {
	if shape := m.Placeholder(kind); shape != nil {
		return shape.Text.PlainText()
	}
	return ""
}

func (p *Presentation) readPaperMasters(ctx context.Context) error {
	for _, kind := range []PaperMasterKind{HandoutMaster, NotesMaster} {
		part := p.related(p.main, string(kind), p.root.Child(p.p, string(kind)+"IdLst").Child(p.p, string(kind)+"Id").Get(p.r, "id"))
		if part == "" {
			continue
		}
		root, err := p.readPart(ctx, part)
		if err != nil {
			return err
		}
		p.storePaperMaster(kind, root, part)
	}
	return nil
}

func (p *Presentation) storePaperMaster(kind PaperMasterKind, root *xmlx.Node, part string) {
	if p.paperMasters == nil {
		p.paperMasters = make(map[PaperMasterKind]*PaperMaster)
	}
	p.paperMasters[kind] = &PaperMaster{
		SlideStyle: p.slideStyle(root), PartName: part,
		Shapes: p.readShapes(root.Child(p.p, "cSld").Child(p.p, "spTree"), part),
	}
}

// EditPaperMaster edits the background and selected text placeholders.
func (p *Presentation) EditPaperMaster(kind PaperMasterKind, background dml.Paint, fields map[string]string) error {
	if p.root == nil || (kind != HandoutMaster && kind != NotesMaster) {
		return errors.New("invalid paper master")
	}
	ctx := context.Background()
	master := p.PaperMaster(kind)
	if master == nil {
		part, err := p.createPaperMaster(kind)
		if err != nil {
			return err
		}
		master = &PaperMaster{PartName: part}
	}
	shapes := append([]Shape(nil), master.Shapes...)
	nextID := 1
	walkShapes(shapes, func(shape Shape) { nextID = max(nextID, shapeID(shape)) })
	width, height := p.PaperSize()
	for _, key := range []string{"hdr", "ftr", "dt", "sldNum"} {
		value, editing := fields[key]
		if !editing {
			continue
		}
		old := master.Placeholder(key)
		if old == nil && value == "" {
			continue
		}
		var shape SpShape
		if old != nil {
			shape = *old
		} else {
			nextID++
			shape = paperPlaceholder(key, nextID, width, height)
		}
		var text dml.TextBody
		if shape.Text != nil {
			text = *shape.Text
		}
		paras := make([]dml.Para, 0, strings.Count(value, "\n")+1)
		for i, line := range strings.Split(value, "\n") {
			var para dml.Para
			r := dml.Run{SizeHundredthPt: 1200}
			if i < len(text.Paras) {
				para = text.Paras[i]
				if len(para.Runs) > 0 {
					r = para.Runs[0]
				}
			}
			r.Text = line
			para.Runs = []dml.Run{r}
			paras = append(paras, para)
		}
		text.Paras = paras
		shape.Text = &text
		if old == nil {
			shapes = append(shapes, &shape)
		} else {
			for i, item := range shapes {
				if item == old {
					shapes[i] = &shape
					break
				}
			}
		}
	}
	if err := p.editTemplate(master.PartName, "", background, shapes); err != nil {
		return err
	}
	root, err := p.readPart(ctx, master.PartName)
	if err == nil {
		p.storePaperMaster(kind, root, master.PartName)
	}
	return err
}

func paperPlaceholder(key string, id int, width, height int64) SpShape {
	x := dml.Xfrm{OffX: width / 18, OffY: height / 60, ExtCX: width * 4 / 9, ExtCY: height / 32}
	if key == "ftr" || key == "sldNum" {
		x.OffY = height * 95 / 100
	}
	if key == "dt" || key == "sldNum" {
		x.OffX = width / 2
	}
	return SpShape{ID: id, Name: key, Xfrm: x, Geom: "rect", Placeholder: &PH{Type: key, Index: id}}
}

func (p *Presentation) createPaperMaster(kind PaperMasterKind) (string, error) {
	tag := string(kind)
	index := 1
	part := p.newPartName(tag+"s", tag, &index)
	root, err := xmlx.Parse(p.blankPart(tag))
	if err != nil {
		return "", err
	}
	mapping := p.node(root, "clrMap")
	for _, key := range []string{"accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"} {
		mapping.SetAttr("", "", key, key)
	}
	for key, val := range map[string]string{"bg1": "lt1", "tx1": "dk1", "bg2": "lt2", "tx2": "dk2"} {
		mapping.SetAttr("", "", key, val)
	}
	root.Children = append(root.Children, mapping)
	p.pkg.AddPart(part, pptContentType+tag+"+xml", nil)
	if err := p.updatePart(context.Background(), part, *root); err != nil {
		p.pkg.RemovePart(part)
		return "", err
	}
	var theme string
	if len(p.Masters) != 0 {
		theme = p.related(p.Masters[0].PartName, "theme", "")
	}
	if theme == "" {
		theme = p.related(p.main, "theme", "")
	}
	if p.pkg.Part(theme) == nil {
		themeIndex := 1
		theme = p.newPartName("theme", "theme", &themeIndex)
		p.pkg.AddPart(theme, "application/vnd.openxmlformats-officedocument.theme+xml", []byte(defaultThemeXML(p.a)))
	}
	p.pkg.AddRel(part, p.r+"/theme", partTarget(theme))
	id := p.pkg.AddRel(p.main, p.r+"/"+tag, partTarget(part))
	list := p.node(p.root, tag+"IdLst")
	entry := p.node(&list, tag+"Id")
	entry.SetAttr(p.r, "r", "id", id)
	list.Children = []xmlx.Node{entry}
	dml.InsertBefore(p.root, list, func(n *xmlx.Node) bool {
		return (kind == NotesMaster && n.Is(p.p, "handoutMasterIdLst")) || n.Is(p.p, "sldIdLst") || n.Is(p.p, "sldSz")
	})
	p.listDirty = true
	if kind == NotesMaster {
		for _, slide := range p.Slides {
			if slide.notesPart != "" && p.related(slide.notesPart, tag, "") == "" {
				p.pkg.AddRel(slide.notesPart, p.r+"/"+tag, partTarget(part))
			}
		}
	}
	return part, nil
}
