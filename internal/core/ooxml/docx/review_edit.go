package docx

import (
	"slices"
	"strconv"
	"time"

	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Document) NewRevision(kind RevisionKind) Revision {
	return d.nextChange(kind)
}

func (d *Document) SetParagraphEndDeletion(p *Paragraph, r *Revision) {
	p.EndDeletion = r
	p.state.touch()
}

func (d *Document) writeParagraphEndDeletion(p *xmlx.Node, model *Paragraph) {
	ns := d.words.word
	props := p.Child(ns, "pPr")
	run := props.Child(ns, "rPr")
	old := run.Child(ns, "del")
	revision := model.EndDeletion
	if old == nil && revision == nil {
		return
	}
	if old != nil && revision != nil && old.Int(ns, "id") == revision.ID {
		return
	}

	pPr := originalOr(props, d.node(p, "pPr"))
	rPr := originalOr(run, d.node(&pPr, "rPr"))
	if revision == nil {
		rPr.Children = slices.DeleteFunc(slices.Clone(rPr.Children), func(n xmlx.Node) bool { return n.Is(ns, "del") })
	} else {
		del := d.node(&rPr, "del")
		d.attr(&del, "id", strconv.Itoa(revision.ID))
		d.attr(&del, "author", revision.Author)
		if !revision.Date.IsZero() {
			d.attr(&del, "date", revision.Date.Format(time.RFC3339))
		}
		replaceChild(&rPr, old, del)
	}
	replaceChild(&pPr, run, rPr)
	if props == nil {
		p.Children = append([]xmlx.Node{pPr}, p.Children...)
	} else {
		replaceChild(p, props, pPr)
	}
}

// ReviewSnapshot captures the model state affected by review operations.
func (d *Document) ReviewSnapshot() func() {
	body, sections, comments := slices.Clone(d.Body), slices.Clone(d.Sections), slices.Clone(d.Comments)
	type savedParagraph struct {
		paragraph *Paragraph
		inlines   []Inline
		end       *Revision
	}
	var paras []savedParagraph
	d.walkParagraphs(func(p *Paragraph) {
		paras = append(paras, savedParagraph{p, copyInlines(p.Inlines), p.EndDeletion})
	})
	return func() {
		d.Body, d.Sections, d.Comments = slices.Clone(body), slices.Clone(sections), slices.Clone(comments)
		for _, saved := range paras {
			d.EditParagraph(saved.paragraph, saved.paragraph.Props, copyInlines(saved.inlines))
			saved.paragraph.EndDeletion = saved.end
		}
		if d.commentsPart != nil {
			d.commentsPart.dirty = true
			d.threadDirty = d.threadDirty || d.threadPackagePart() != nil
		}
		d.main.dirty = true
	}
}

func copyInlines(in []Inline) []Inline {
	out := slices.Clone(in)
	for i, item := range out {
		switch v := item.(type) {
		case *Run:
			cp := *v
			out[i] = &cp
		case *Ins:
			cp := *v
			cp.Inlines = copyInlines(v.Inlines)
			out[i] = &cp
		case *Del:
			cp := *v
			cp.Inlines = copyInlines(v.Inlines)
			out[i] = &cp
		case *Hyperlink:
			cp := *v
			cp.Inlines = copyInlines(v.Inlines)
			out[i] = &cp
		case *Field:
			cp := *v
			cp.Inlines = copyInlines(v.Inlines)
			out[i] = &cp
		}
	}
	return out
}

// UpdateComment replaces a comment body while preserving its identity and anchor.
func (d *Document) UpdateComment(id int, text string) {
	for i := range d.Comments {
		c := &d.Comments[i]
		if c.ID != id {
			continue
		}
		c.Text = text
		c.Blocks = []Block{&Paragraph{Inlines: []Inline{&Run{Text: text}}}}
		bindBlocks(d.commentsPart, c.Blocks)
		d.commentsPart.dirty = true
		return
	}
}
