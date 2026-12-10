package docx

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

// SetSections replaces the page settings, preserving unrelated section XML.
func (d *Document) SetSections(sections []Section) {
	d.Sections = slices.Clone(sections)
	d.main.dirty = true
}

func (d *Document) writeSections(body *xmlx.Node) xmlx.Node {
	out := *body
	out.Children = slices.Clone(body.Children)
	ns := d.words.word
	paragraphSection := map[int]Section{}
	var final *Section
	for i := range d.Sections {
		s := &d.Sections[i]
		if s.EndBlock > 0 {
			paragraphSection[s.EndBlock] = *s
		} else {
			final = s
		}
	}
	pos := 0
	finalIndex := -1
	for i := range out.Children {
		n := &out.Children[i]
		if n.Kind != xmlx.Element {
			continue
		}
		if n.Is(ns, "sectPr") {
			finalIndex = i
			continue
		}
		pos++
		if !n.Is(ns, "p") {
			continue
		}
		props := n.Child(ns, "pPr")
		old := props.Child(ns, "sectPr")
		section, ok := paragraphSection[pos]
		if !ok && old == nil {
			continue
		}
		next := originalOr(props, d.node(n, "pPr"))
		if ok {
			replaceChild(&next, old, d.writeSection(&next, old, section))
		} else {
			next.Children = slices.DeleteFunc(slices.Clone(next.Children), func(node xmlx.Node) bool { return node.Is(ns, "sectPr") })
		}
		if props != nil {
			replaceChild(n, props, next)
		} else {
			n.Children = append([]xmlx.Node{next}, n.Children...)
		}
	}
	if final != nil {
		if finalIndex >= 0 {
			out.Children[finalIndex] = d.writeSection(&out, &out.Children[finalIndex], *final)
		} else {
			out.Children = append(out.Children, d.writeSection(&out, nil, *final))
		}
	}
	return out
}

func (d *Document) writeSection(parent, original *xmlx.Node, s Section) xmlx.Node {
	n := originalOr(original, d.node(parent, "sectPr"))
	ns := d.words.word
	if original != nil {
		current := d.readSection(original)
		current.EndBlock = s.EndBlock
		if sectionsEqual(current, s) {
			return n
		}
	}
	put := func(tag string, values map[string]string) {
		old := n.Child(ns, tag)
		item := originalOr(old, d.node(&n, tag))
		for _, attr := range []string{"w", "h", "orient", "top", "right", "bottom", "left", "header", "footer", "num", "space", "val"} {
			if v, ok := values[attr]; ok {
				d.attr(&item, attr, v)
			}
		}
		replaceChild(&n, old, item)
	}
	orient := "portrait"
	if s.Landscape {
		orient = "landscape"
	}
	put("pgSz", map[string]string{"w": strconv.Itoa(s.PageWTwips), "h": strconv.Itoa(s.PageHTwips), "orient": orient})
	put("pgMar", map[string]string{
		"top": strconv.Itoa(s.Margins[0]), "right": strconv.Itoa(s.Margins[1]),
		"bottom": strconv.Itoa(s.Margins[2]), "left": strconv.Itoa(s.Margins[3]),
		"header": strconv.Itoa(s.HeaderTwips), "footer": strconv.Itoa(s.FooterTwips),
	})
	if s.BreakType != "" {
		put("type", map[string]string{"val": s.BreakType})
	}
	if s.Cols > 1 || n.Child(ns, "cols") != nil {
		put("cols", map[string]string{"num": strconv.Itoa(max(1, s.Cols)), "space": strconv.Itoa(max(0, s.ColumnGapTwips))})
	}
	if s.TitlePg || n.Child(ns, "titlePg") != nil {
		put("titlePg", map[string]string{"val": strconv.FormatBool(s.TitlePg)})
	}
	if s.TextDirection != "" {
		put("textDirection", map[string]string{"val": s.TextDirection})
	}
	if original == nil || d.readSection(original).PageBorder != s.PageBorder {
		d.writePageBorder(&n, s.PageBorder)
	}
	d.writeManuscriptGrid(&n, s.Grid)
	d.writeLineNumbering(&n, s.LineNumbering)
	var refs []xmlx.Node
	for _, set := range []struct {
		name string
		ids  map[string]string
	}{
		{"headerReference", s.HeaderRefs}, {"footerReference", s.FooterRefs},
	} {
		for _, kind := range []string{"default", "first", "even"} {
			if id := set.ids[kind]; id != "" {
				ref := d.node(&n, set.name)
				d.attr(&ref, "type", kind)
				ref.SetAttr(d.words.rel, "r", "id", id)
				refs = append(refs, ref)
			}
		}
	}
	n.Children = slices.DeleteFunc(slices.Clone(n.Children), func(v xmlx.Node) bool {
		return v.Is(ns, "headerReference") || v.Is(ns, "footerReference")
	})
	n.Children = append(refs, n.Children...)
	return n
}

func sectionsEqual(a, b Section) bool {
	if !equalLinks(a.HeaderRefs, b.HeaderRefs) || !equalLinks(a.FooterRefs, b.FooterRefs) {
		return false
	}
	return a.TextDirection == b.TextDirection && a.LineNumbering == b.LineNumbering && a.Grid == b.Grid && a.PageBorder == b.PageBorder && a.PageWTwips == b.PageWTwips && a.PageHTwips == b.PageHTwips && a.Landscape == b.Landscape &&
		a.Margins == b.Margins && a.Cols == b.Cols && a.ColumnGapTwips == b.ColumnGapTwips &&
		a.TitlePg == b.TitlePg && a.BreakType == b.BreakType && a.HeaderTwips == b.HeaderTwips && a.FooterTwips == b.FooterTwips
}

func equalLinks(a, b map[string]string) bool {
	for _, key := range []string{"default", "first", "even"} {
		if a[key] != b[key] {
			return false
		}
	}
	return true
}

// SetHeaderFooter writes or replaces a header/footer part for a section.
func (d *Document) SetHeaderFooter(section int, where string, footer bool, blocks []Block) error {
	kind, root, target := "header", "hdr", d.Headers
	if footer {
		kind, root, target = "footer", "ftr", d.Footers
	}
	s := &d.Sections[section]
	refs := &s.HeaderRefs
	if footer {
		refs = &s.FooterRefs
	}
	if *refs == nil {
		*refs = map[string]string{}
	}
	id := (*refs)[where]
	if id == "" {
		name := ""
		for i := 1; ; i++ {
			name = fmt.Sprintf("word/%s%d.xml", kind, i)
			if d.pkg.Part(name) == nil {
				break
			}
		}
		data := []byte("<w:" + root + " xmlns:w=\"" + d.words.word + "\"/>")
		d.pkg.AddPart(name, "application/vnd.openxmlformats-officedocument.wordprocessingml."+kind+"+xml", data)
		id = d.pkg.AddRel(d.main.name, d.words.rel+"/"+kind, "/"+name)
		part, err := d.readPart(context.Background(), name)
		if err != nil {
			return err
		}
		d.loadRelated(part, kind, id)
		(*refs)[where] = id
	}
	target[id] = blocks
	for _, rel := range d.pkg.Rels(d.main.name) {
		if rel.ID == id {
			for _, part := range d.parts {
				if part.name == opc.Resolve(d.main.name, rel.Target) {
					bindBlocks(part, blocks)
					part.dirty = true
					break
				}
			}
			break
		}
	}
	d.main.dirty = true
	return nil
}
