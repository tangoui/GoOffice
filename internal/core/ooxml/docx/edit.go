package docx

import (
	"slices"
	"strings"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/opc"
)

// EditParagraph replaces the editable content of a bound paragraph.
func (d *Document) EditParagraph(p *Paragraph, props ParaProps, inlines []Inline) {
	if p.state.part == nil {
		p.state.part = d.main
	}
	p.Props, p.Inlines = props, inlines
	bindInlines(p.state.part, inlines)
	p.state.touch()
}

// ReplaceBlocks replaces a contiguous range of main-body blocks.
func (d *Document) ReplaceBlocks(start, end int, blocks []Block) {
	bindBlocks(d.main, blocks)
	d.Body = slices.Replace(slices.Clone(d.Body), start, end, blocks...)
	for i := range d.Sections {
		s := &d.Sections[i]
		if s.EndBlock > start {
			s.EndBlock = max(start+1, s.EndBlock+len(blocks)-(end-start))
		}
	}
	d.main.dirty = true
}

// BodyText returns the document's body paragraphs in reading order.
func (d *Document) BodyText() string {
	var paragraphs []string
	walkBlockParagraphs(d.Body, func(p *Paragraph) {
		paragraphs = append(paragraphs, p.Text())
	})
	return strings.Join(paragraphs, "\n")
}

// RunSlice copies a range of a text run. The fragment retaining the source
// also retains the XML extensions attached to the original run.
func RunSlice(run *Run, from, to int, keepSource bool) *Run {
	text := []rune(run.VisibleText())
	out := *run
	out.Text = string(text[from:to])
	out.Tab, out.Break = false, false
	out.BreakTypes = nil
	for at, kind := range run.BreakTypes {
		if at >= from && at < to {
			if out.BreakTypes == nil {
				out.BreakTypes = map[int]string{}
			}
			out.BreakTypes[at-from] = kind
		}
	}
	if !keepSource {
		out.state.source = nil
	}
	out.textDirty = true
	return &out
}

// VisibleText includes the control characters represented by a Word run.
func (r *Run) VisibleText() string {
	text := r.Text
	var tab, line bool
	for _, ch := range text {
		tab, line = tab || ch == '\t', line || ch == '\n'
	}
	if r.Tab && !tab {
		text += "\t"
	}
	if r.Break && !line {
		text += "\n"
	}
	return text
}

// ReplaceRunText creates an edited copy with marks translated across the edits.
func ReplaceRunText(r *Run, start, end int, text string) *Run {
	content := []rune(r.VisibleText())
	out := *r
	out.Text = string(content[:start]) + text + string(content[end:])
	out.Tab, out.Break = false, false
	if len(r.BreakTypes) != 0 {
		out.BreakTypes = make(map[int]string, len(r.BreakTypes))
		delta := utf8.RuneCountInString(text) - (end - start)
		for at, kind := range r.BreakTypes {
			switch {
			case at < start:
				out.BreakTypes[at] = kind
			case at >= end:
				out.BreakTypes[at+delta] = kind
			}
		}
	}
	out.textDirty = true
	return &out
}

func (d *Document) ImageData(image *Image) []byte {
	part := image.state.part
	if part == nil {
		part = d.main
	}
	for _, rel := range d.pkg.Rels(part.name) {
		if rel.ID == image.RelID && !rel.External {
			return d.pkg.Part(opc.Resolve(part.name, rel.Target)).Data()
		}
	}
	return nil
}

// NewHyperlink creates an external document relationship or an internal anchor.
func (d *Document) NewHyperlink(target, title string, font RunProps) *Hyperlink {
	link := &Hyperlink{Inlines: []Inline{&Run{Text: title, Props: font}}}
	if target != "" && target[0] == '#' {
		link.Anchor = target[1:]
	} else {
		link.RelID = d.pkg.AddRelationship(d.main.name, opc.Rel{
			Type: d.words.rel + "/hyperlink", Target: target, External: true,
		})
	}
	return link
}

// ImageCopy prepares a replacement image using a fresh drawing element.
func ImageCopy(image *Image) *Image {
	next := *image
	next.state.source = nil
	return &next
}

func (d *Document) EditTable(table *Table, after Table) {
	part := table.state.part
	if part == nil {
		part = d.main
	}
	*table = after
	bindBlocks(part, []Block{table})
	table.state.touch()
}
