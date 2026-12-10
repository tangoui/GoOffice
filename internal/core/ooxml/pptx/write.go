package pptx

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/agile"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

// Save serializes changed parts and atomically replaces path.
func (p *Presentation) Save(ctx context.Context, path string) error {
	return p.SaveWithPassword(ctx, path, "")
}

func (p *Presentation) SaveWithPassword(ctx context.Context, path, password string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.root == nil {
		return fmt.Errorf("uninitialized presentation")
	}
	size := p.root.Child(p.p, "sldSz")
	if p.listDirty || p.sectionsDirty || p.SlideWEMU != size.Int64("", "cx") || p.SlideHEMU != size.Int64("", "cy") {
		if err := p.updatePart(ctx, p.main, p.writePresentation()); err != nil {
			return err
		}
	}
	if p.themeDirty {
		if err := p.writeThemes(ctx); err != nil {
			return err
		}
	}
	for _, slide := range p.Slides {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !slide.dirty {
			continue
		}
		p.syncLayout(slide)
		if err := p.updatePart(ctx, slide.part, p.writeSlide(slide)); err != nil {
			return err
		}
		if slide.Notes != slide.originalNotes {
			if err := p.saveNotes(ctx, slide); err != nil {
				return err
			}
			slide.originalNotes = slide.Notes
		}
	}
	pkg, err := p.packageForSave(ctx)
	if err != nil {
		return err
	}
	if password != "" {
		return agile.Save(ctx, path, password, func(w io.Writer) error { return pkg.SaveContext(ctx, w) })
	}
	return opc.SaveFileContext(ctx, path, pkg)
}

func (p *Presentation) updatePart(ctx context.Context, name string, root xmlx.Node) error {
	var b bytes.Buffer
	if err := root.EncodeContext(ctx, &b); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	p.pkg.Part(name).SetData(b.Bytes())
	return nil
}

func (p *Presentation) writePresentation() xmlx.Node {
	n := *p.root
	size := n.Child(p.p, "sldSz")
	if p.SlideWEMU != size.Int64("", "cx") || p.SlideHEMU != size.Int64("", "cy") {
		sz := dml.Element(&n, size, p.p, "p", "sldSz")
		dml.SetInt(&sz, "cx", size.Int64("", "cx"), p.SlideWEMU)
		dml.SetInt(&sz, "cy", size.Int64("", "cy"), p.SlideHEMU)
		if size != nil {
			dml.ReplaceChild(&n, size, sz)
		} else {
			dml.InsertBefore(&n, sz, func(n *xmlx.Node) bool { return n.Is(p.p, "notesSz") || n.Is(p.p, "extLst") })
		}
	}
	if p.listDirty {
		old := n.Child(p.p, "sldIdLst")
		list := dml.Element(&n, old, p.p, "p", "sldIdLst")
		var items []xmlx.Node
		for _, s := range p.Slides {
			id := dml.Element(&list, s.listEntry, p.p, "p", "sldId")
			if s.listEntry == nil {
				id.SetAttr("", "", "id", strconv.Itoa(s.id))
				id.SetAttr(p.r, "r", "id", s.relID)
			}
			items = append(items, id)
		}
		list = dml.ReplaceElements(&list, func(n *xmlx.Node) bool { return n.Is(p.p, "sldId") }, items)
		if old != nil {
			dml.ReplaceChild(&n, old, list)
		} else {
			dml.InsertBefore(&n, list, func(n *xmlx.Node) bool { return n.Is(p.p, "sldSz") || n.Is(p.p, "notesSz") || n.Is(p.p, "extLst") })
		}
	}
	if p.sectionsDirty || (p.listDirty && len(p.sectionList()) != 0) {
		p.writeSections(&n)
	}
	if p.listDirty {
		p.pruneCustomShows(&n)
	}
	return n
}

func (p *Presentation) writeSlide(s *Slide) xmlx.Node {
	n := *s.root
	v := n.Get("", "show")
	if before := v == "0" || v == "false"; before != s.Hidden {
		dml.SetBool(&n, "show", !before, !s.Hidden)
	}
	oldShowMaster := n.Get("", "showMasterSp")
	dml.SetBool(&n, "showMasterSp", oldShowMaster != "0" && oldShowMaster != "false", s.ShowMasterShapes)
	cs := *n.Child(p.p, "cSld")
	p.writeBackground(&cs, s.Background)
	tree := cs.Child(p.p, "spTree")
	dml.ReplaceChild(&cs, tree, p.writeShapes(tree, s.Shapes))
	dml.ReplaceChild(&n, n.Child(p.p, "cSld"), cs)
	t := n.Child(p.p, "transition")
	if s.Transition != nil {
		fresh := p.writeTransition(&n, t, *s.Transition)
		if t != nil {
			dml.ReplaceChild(&n, t, fresh)
		} else {
			dml.InsertBefore(&n, fresh, func(n *xmlx.Node) bool { return n.Is(p.p, "timing") || n.Is(p.p, "extLst") })
		}
	} else {
		dml.RemoveChild(&n, t)
	}
	old := n.Child(p.p, "timing")
	if s.Timing != nil {
		fresh := p.writeTiming(&n, old, s.Timing)
		if old != nil {
			dml.ReplaceChild(&n, old, fresh)
		} else {
			dml.InsertBefore(&n, fresh, func(n *xmlx.Node) bool { return n.Is(p.p, "extLst") })
		}
	} else {
		dml.RemoveChild(&n, old)
	}
	p.writeMediaTiming(&n, s)
	return n
}

func partTarget(part string) string { return (&url.URL{Path: "/" + part}).EscapedPath() }

const emptyShapeTree = `<p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>`

func (p *Presentation) blankPart(root string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:` + root + ` xmlns:p="` + p.p +
		`" xmlns:a="` + p.a + `" xmlns:r="` + p.r + `">` + emptyShapeTree + "</p:" + root + ">")
}

func (p *Presentation) saveNotes(ctx context.Context, s *Slide) error {
	n := s.notesRoot
	if n == nil {
		root, err := xmlx.ParseContext(ctx, p.blankPart("notes"))
		if err != nil {
			return err
		}
		n = root
	}
	root := *n
	cs := *root.Child(p.p, "cSld")
	tree := *cs.Child(p.p, "spTree")
	body := p.noteBody(&root)
	var shape SpShape
	if body == nil {
		id := tree.Child(p.p, "nvGrpSpPr").Child(p.p, "cNvPr").Int("", "id")
		walkShapes(p.readShapes(&tree, s.notesPart), func(sh Shape) { id = max(id, shapeID(sh)) })
		shape = SpShape{ID: id + 1, Name: "Notes", Placeholder: &PH{Type: "body", Index: 1}}
	} else {
		shape = *p.readShape(body, s.notesPart).(*SpShape)
	}
	lines := strings.Split(s.Notes, "\n")
	if shape.Text == nil {
		shape.Text = &dml.TextBody{}
	}
	paras := make([]dml.Para, len(lines))
	for i, line := range lines {
		if i < len(shape.Text.Paras) {
			paras[i] = shape.Text.Paras[i]
		}
		run := dml.Run{}
		if len(paras[i].Runs) > 0 {
			run = paras[i].Runs[0]
		}
		run.Text = line
		if run.Kind == "br" {
			run.Kind = "r"
		}
		paras[i].Runs = []dml.Run{run}
	}
	shape.Text.Paras = paras
	dml.ReplaceChild(&tree, body, p.writeSp(&tree, &shape))
	dml.ReplaceChild(&cs, cs.Child(p.p, "spTree"), tree)
	dml.ReplaceChild(&root, root.Child(p.p, "cSld"), cs)
	if s.notesPart == "" {
		s.notesPart = p.newPartName("notesSlides", "notesSlide", &p.nextNotesPart)
		p.pkg.AddPart(s.notesPart, pptContentType+"notesSlide+xml", nil)
		p.pkg.AddRel(s.part, p.r+"/notesSlide", partTarget(s.notesPart))
		p.pkg.AddRel(s.notesPart, p.r+"/slide", partTarget(s.part))
		if master := p.related(p.main, "notesMaster", ""); master != "" {
			p.pkg.AddRel(s.notesPart, p.r+"/notesMaster", partTarget(master))
		}
		s.notesRoot = n
	}
	return p.updatePart(ctx, s.notesPart, root)
}

// AddSlide inserts a blank slide. A nil layout selects the first available
// layout. The index is clamped to a valid insertion boundary.
func (p *Presentation) AddSlide(layout *Layout, at int) *Slide {
	if layout == nil && len(p.Layouts) > 0 {
		layout = p.Layouts[0]
	}
	if p.root == nil || (layout != nil && !slices.Contains(p.Layouts, layout)) {
		return nil
	}
	data := p.blankPart("sld")
	root, err := xmlx.Parse(data)
	if err != nil {
		return nil
	}
	name := p.newPartName("slides", "slide", &p.nextSlidePart)
	p.pkg.AddPart(name, pptContentType+"slide+xml", data)
	s := &Slide{SlideStyle: SlideStyle{ShowMasterShapes: true}, pres: p, Layout: layout, root: root, part: name, nextShapeID: 1}
	if layout != nil {
		p.pkg.AddRel(name, p.r+"/slideLayout", partTarget(layout.PartName))
	}
	p.insertSlide(s, at)
	return s
}

func (p *Presentation) insertSlide(s *Slide, at int) {
	p.nextSlideID++
	s.id = p.nextSlideID
	s.relID = p.pkg.AddRel(p.main, p.r+"/slide", partTarget(s.part))
	p.Slides = slices.Insert(p.Slides, min(max(at, 0), len(p.Slides)), s)
	p.refreshSlideNumbers()
	p.listDirty = true
}

// MoveSlide moves an existing slide to the final zero-based index to.
func (p *Presentation) MoveSlide(from, to int) {
	if from < 0 || from >= len(p.Slides) || to < 0 || to >= len(p.Slides) || from == to {
		return
	}
	s := p.Slides[from]
	p.Slides = slices.Delete(p.Slides, from, from+1)
	p.Slides = slices.Insert(p.Slides, to, s)
	p.refreshSlideNumbers()
	p.listDirty = true
}

// DeleteSlide deletes an existing slide and its unshared speaker notes.
// Related media and layouts can remain shared by other slides.
func (p *Presentation) DeleteSlide(i int) {
	if i < 0 || i >= len(p.Slides) {
		return
	}
	s := p.Slides[i]
	p.Slides = slices.Delete(p.Slides, i, i+1)
	p.refreshSlideNumbers()
	p.pkg.RemovePart(s.part)
	if s.notesPart != "" && !slices.ContainsFunc(p.Slides, func(slide *Slide) bool { return slide.notesPart == s.notesPart }) {
		p.pkg.RemovePart(s.notesPart)
	}
	p.listDirty = true
}

// DuplicateSlide inserts a copy immediately after i, with its own speaker
// notes and slide-local relationships. Related media and layouts are shared.
func (p *Presentation) DuplicateSlide(i int) {
	if i < 0 || i >= len(p.Slides) {
		return
	}
	orig := p.Slides[i]
	data := p.pkg.Part(orig.part).Data()
	if orig.dirty {
		var b bytes.Buffer
		n := p.writeSlide(orig)
		if err := n.Encode(&b); err != nil {
			return
		}
		data = b.Bytes()
	}
	root, err := xmlx.Parse(data)
	if err != nil {
		return
	}
	name := p.newPartName("slides", "slide", &p.nextSlidePart)
	p.pkg.AddPart(name, p.pkg.Part(orig.part).ContentType, data)
	targets := map[string]string{orig.part: name}
	if orig.notesPart != "" {
		notes := p.pkg.Part(orig.notesPart)
		n := p.newPartName("notesSlides", "notesSlide", &p.nextNotesPart)
		p.pkg.AddPart(n, notes.ContentType, notes.Data())
		targets[orig.notesPart] = n
		p.copyRels(orig.notesPart, n, targets)
	}
	p.copyRels(orig.part, name, targets)
	s, err := p.readSlide(context.Background(), root, name)
	if err != nil {
		p.pkg.RemovePart(name)
		if n := targets[orig.notesPart]; n != "" {
			p.pkg.RemovePart(n)
		}
		return
	}
	s.Layout = orig.Layout
	if orig.Notes != s.Notes {
		s.Notes = orig.Notes
		s.Touch()
	}
	p.insertSlide(s, i+1)
}

func (p *Presentation) copyRels(from, to string, moved map[string]string) {
	for _, rel := range p.pkg.Rels(from) {
		if !rel.External {
			target := opc.Resolve(from, rel.Target)
			if dest := moved[target]; dest != "" {
				target = dest
			}
			if opc.Resolve(to, rel.Target) != target {
				_, fragment, hasFragment := strings.Cut(rel.Target, "#")
				rel.Target = partTarget(target)
				if hasFragment {
					rel.Target += "#" + fragment
				}
			}
		}
		p.pkg.AddRelationship(to, rel)
	}
}
