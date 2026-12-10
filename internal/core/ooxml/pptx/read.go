package pptx

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"

	"onepage-office/internal/core/ooxml/agile"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

const (
	pptNS          = "http://schemas.openxmlformats.org/presentationml/2006/main"
	pptStrict      = "http://purl.oclc.org/ooxml/presentationml/main"
	relStrict      = "http://purl.oclc.org/ooxml/officeDocument/relationships"
	p14            = "http://schemas.microsoft.com/office/powerpoint/2010/main"
	pptContentType = "application/vnd.openxmlformats-officedocument.presentationml."
)

// Open reads a PowerPoint presentation without changing its source file.
func Open(ctx context.Context, name string) (*Presentation, error) {
	return OpenWithPassword(ctx, name, "")
}

func OpenWithPassword(ctx context.Context, name, password string) (*Presentation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	reader, packageSize, err := agile.Reader(ctx, f, info.Size(), password)
	if err != nil {
		return nil, err
	}
	pkg, err := opc.OpenContext(ctx, reader, packageSize)
	if err != nil {
		return nil, err
	}
	p := &Presentation{pkg: pkg, p: pptNS, a: dml.Namespace, r: strings.TrimSuffix(opc.OfficeRel, "/"),
		nextSlideID: 255, nextSlidePart: 1, nextNotesPart: 1}
	p.main = p.related("", "officeDocument", "")
	if p.main == "" {
		p.r = relStrict
		p.main = p.related("", "officeDocument", "")
	}
	if p.main == "" {
		return nil, fmt.Errorf("_rels/.rels: missing officeDocument relationship")
	}
	p.root, err = p.readPart(ctx, p.main)
	if err != nil {
		return nil, err
	}
	if p.root.Is(pptStrict, "presentation") {
		p.p, p.a, p.r = pptStrict, dml.StrictNamespace, relStrict
	}
	if !p.root.Is(p.p, "presentation") {
		return nil, fmt.Errorf("%s: expected PresentationML presentation", p.main)
	}
	size := p.root.Child(p.p, "sldSz")
	p.SlideWEMU, p.SlideHEMU = size.Int64("", "cx"), size.Int64("", "cy")
	if err := p.readPaperMasters(ctx); err != nil {
		return nil, err
	}
	layouts := map[string]*Layout{}
	masters := map[string]*Master{}
	for _, masterID := range p.root.Child(p.p, "sldMasterIdLst").Elements(p.p, "sldMasterId") {
		part := p.related(p.main, "slideMaster", masterID.Get(p.r, "id"))
		if part == "" {
			return nil, fmt.Errorf("%s: invalid slide master relationship %q", p.main, masterID.Get(p.r, "id"))
		}
		if _, err := p.readMaster(ctx, part, masters, layouts); err != nil {
			return nil, err
		}
	}
	if p.Theme == nil {
		if name := p.related(p.main, "theme", ""); name != "" {
			theme, err := p.readPart(ctx, name)
			if err != nil {
				return nil, err
			}
			p.Theme = dml.ReadTheme(theme, p.a)
		}
	}
	seenIDs := map[int]bool{}
	for _, entry := range p.root.Child(p.p, "sldIdLst").Elements(p.p, "sldId") {
		id, relID := entry.Int("", "id"), entry.Get(p.r, "id")
		part := p.related(p.main, "slide", relID)
		if part == "" || id < 256 || seenIDs[id] {
			return nil, fmt.Errorf("%s: invalid slide ID %d or relationship %q", p.main, id, relID)
		}
		seenIDs[id] = true
		root, err := p.readPart(ctx, part)
		if err != nil {
			return nil, err
		}
		s, err := p.readSlide(ctx, root, part)
		if err != nil {
			return nil, err
		}
		s.id, s.relID, s.listEntry = id, relID, entry
		p.nextSlideID = max(p.nextSlideID, id)
		layout := p.related(part, "slideLayout", "")
		if layout != "" {
			l, err := p.readLayout(ctx, layout, layouts)
			if err != nil {
				return nil, err
			}
			if l.Master == nil {
				if master := p.related(layout, "slideMaster", ""); master != "" {
					l.Master, err = p.readMaster(ctx, master, masters, layouts)
					if err != nil {
						return nil, err
					}
				}
			}
			s.Layout = l
		}
		p.Slides = append(p.Slides, s)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Presentation) readPart(ctx context.Context, name string) (*xmlx.Node, error) {
	part := p.pkg.Part(name)
	if part == nil {
		return nil, fmt.Errorf("%s: missing part", name)
	}
	root, err := xmlx.ParseContext(ctx, part.Data())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return root, nil
}

func (p *Presentation) related(source, kind, id string) string {
	for _, rel := range p.pkg.Rels(source) {
		if !rel.External && (id == "" || rel.ID == id) && rel.Type == p.r+"/"+kind {
			return opc.Resolve(source, rel.Target)
		}
	}
	return ""
}

func (p *Presentation) readMaster(ctx context.Context, name string, masters map[string]*Master, layouts map[string]*Layout) (*Master, error) {
	if m := masters[name]; m != nil {
		return m, nil
	}
	root, err := p.readPart(ctx, name)
	if err != nil {
		return nil, err
	}
	cs := root.Child(p.p, "cSld")
	m := &Master{SlideStyle: p.slideStyle(root), Name: cs.Get("", "name"), PartName: name, Shapes: p.readShapes(cs.Child(p.p, "spTree"), name)}
	m.textStyles = root.Child(p.p, "txStyles")
	masters[name] = m
	p.Masters = append(p.Masters, m)
	if theme := p.related(name, "theme", ""); theme != "" {
		n, err := p.readPart(ctx, theme)
		if err != nil {
			return nil, err
		}
		m.Theme = dml.ReadTheme(n, p.a)
		if p.Theme == nil {
			p.Theme = m.Theme
		}
	}
	for _, entry := range root.Child(p.p, "sldLayoutIdLst").Elements(p.p, "sldLayoutId") {
		part := p.related(name, "slideLayout", entry.Get(p.r, "id"))
		if part == "" {
			return nil, fmt.Errorf("%s: missing slide layout relationship", name)
		}
		l, err := p.readLayout(ctx, part, layouts)
		if err != nil {
			return nil, err
		}
		l.Master = m
		m.Layouts = append(m.Layouts, l)
	}
	return m, nil
}

func (p *Presentation) readLayout(ctx context.Context, name string, layouts map[string]*Layout) (*Layout, error) {
	if l := layouts[name]; l != nil {
		return l, nil
	}
	n, err := p.readPart(ctx, name)
	if err != nil {
		return nil, err
	}
	cs := n.Child(p.p, "cSld")
	l := &Layout{SlideStyle: p.slideStyle(n), Name: cs.Get("", "name"), Kind: n.Get("", "type"), PartName: name, Shapes: p.readShapes(cs.Child(p.p, "spTree"), name)}
	layouts[name] = l
	p.Layouts = append(p.Layouts, l)
	return l, nil
}

func (p *Presentation) readSlide(ctx context.Context, root *xmlx.Node, name string) (*Slide, error) {
	tree := root.Child(p.p, "cSld").Child(p.p, "spTree")
	if !root.Is(p.p, "sld") || tree == nil {
		return nil, fmt.Errorf("%s: expected slide with a shape tree", name)
	}
	show := root.Get("", "show")
	s := &Slide{SlideStyle: p.slideStyle(root), pres: p, part: name, root: root, Shapes: p.readShapes(tree, name), Hidden: show == "0" || show == "false",
		Transition: p.readTransition(root.Child(p.p, "transition")), Timing: p.readTiming(root.Child(p.p, "timing"))}
	s.nextShapeID = max(1, tree.Child(p.p, "nvGrpSpPr").Child(p.p, "cNvPr").Int("", "id"))
	walkShapes(s.Shapes, func(shape Shape) { s.nextShapeID = max(s.nextShapeID, shapeID(shape)) })
	s.readInk()
	for _, n := range root.Children {
		if n.Kind == xmlx.Element && !(n.Namespace() == p.p && (n.Name.Local == "cSld" || n.Name.Local == "transition" || n.Name.Local == "timing")) {
			s.Raw = append(s.Raw, n)
		}
	}
	s.notesPart = p.related(name, "notesSlide", "")
	if s.notesPart != "" {
		var err error
		s.notesRoot, err = p.readPart(ctx, s.notesPart)
		if err != nil {
			return nil, err
		}
		s.Notes = p.notesText(s.notesRoot)
		s.originalNotes = s.Notes
	}
	return s, nil
}

func (p *Presentation) noteBody(root *xmlx.Node) *xmlx.Node {
	for _, n := range root.Child(p.p, "cSld").Child(p.p, "spTree").Elements(p.p, "sp") {
		if n.Child(p.p, "nvSpPr").Child(p.p, "nvPr").Child(p.p, "ph").Get("", "type") == "body" {
			return n
		}
	}
	return nil
}

func (p *Presentation) notesText(root *xmlx.Node) string {
	n := p.noteBody(root)
	return dml.ReadText(n.Child(p.p, "txBody"), p.a).PlainText()
}

func (p *Presentation) newPartName(folder, stem string, counter *int) string {
	for {
		name := path.Join(path.Dir(p.main), folder, fmt.Sprintf("%s%d.xml", stem, *counter))
		*counter++
		if p.pkg.Part(name) == nil {
			return name
		}
	}
}
