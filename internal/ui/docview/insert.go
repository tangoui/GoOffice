package docview

import (
	"fmt"
	"slices"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func (e *Editor) InsertInline(inline docx.Inline) {
	edit, caret, ok := e.insertInlineAction(inline)
	if ok {
		e.apply([]action{edit}, Selection{caret, caret}, timeZero)
	}
}

func (e *Editor) insertInlineAction(inline docx.Inline) (action, Pos, bool) {
	a, b := e.Selection.Ordered()
	p := e.Paragraph(a)
	if p == nil {
		return action{}, Pos{}, false
	}
	left, remaining := splitInlines(p.Inlines, a.Offset)
	if slices.Equal(a.Path, b.Path) {
		_, remaining = splitInlines(remaining, b.Offset-a.Offset)
	}
	next := append(append(left, inline), remaining...)
	caret := Pos{a.Path, a.Offset + inlineSize(inline)}
	return e.setParagraph(a, p, p.Props, next), caret, true
}

func (e *Editor) findImage(image *docx.Image) (paragraphRef, int, bool) {
	for _, ref := range e.paragraphs {
		for i, item := range ref.p.Inlines {
			if item == image {
				return ref, i, true
			}
		}
	}
	return paragraphRef{}, 0, false
}

func (e *Editor) UpdateImage(old *docx.Image, edit func(*docx.Image)) *docx.Image {
	ref, i, ok := e.findImage(old)
	if !ok {
		return nil
	}
	next := docx.ImageCopy(old)
	edit(next)
	inlines := slices.Clone(ref.p.Inlines)
	inlines[i] = next
	e.apply([]action{e.setParagraph(ref.pos, ref.p, ref.p.Props, inlines)}, e.Selection, timeZero)
	return next
}

func (e *Editor) DeleteImage(old *docx.Image) {
	if ref, i, ok := e.findImage(old); ok {
		runs := slices.Delete(slices.Clone(ref.p.Inlines), i, i+1)
		e.apply([]action{e.setParagraph(ref.pos, ref.p, ref.p.Props, runs)}, e.Selection, timeZero)
	}
}

func (e *Editor) InsertBreak(kind string) {
	item := &docx.Run{Text: "\n", Props: e.CurrentFont()}
	if kind == "page" || kind == "column" || kind == "textWrapping" {
		item.BreakTypes = map[int]string{0: kind}
	}
	e.InsertInline(item)
}

func (e *Editor) InsertCover(title, subtitle, author string) {
	blocks := docx.NewCoverPage(title, subtitle, author)
	if len(blocks) == 0 {
		return
	}
	first := Pos{Path: []int{0}}
	e.apply([]action{e.replaceBlocks(0, 0, blocks)}, Selection{first, first}, timeZero)
}

func (e *Editor) EditSections(edit func([]docx.Section) []docx.Section) {
	before := slices.Clone(e.Document.Sections)
	after := edit(slices.Clone(before))
	e.apply([]action{{changed: []int{0}, apply: func(undo bool) {
		if undo {
			e.Document.SetSections(before)
		} else {
			e.Document.SetSections(after)
		}
	}}}, e.Selection, timeZero)
}

func (e *Editor) SectionIndex() int {
	focus := e.Selection.Focus
	if len(focus.Path) == 0 {
		return 0
	}
	for i, s := range e.Document.Sections {
		if s.EndBlock == 0 || focus.Path[0] < s.EndBlock {
			return i
		}
	}
	return max(0, len(e.Document.Sections)-1)
}

func (e *Editor) InsertSection(landscape bool) {
	e.InsertSectionBreak("nextPage", landscape)
}

func (e *Editor) InsertSectionBreak(kind string, landscape bool) {
	focus := e.Selection.Focus
	if len(focus.Path) == 0 {
		return
	}
	i := e.SectionIndex()
	at := focus.Path[0] + 1
	if end := e.Document.Sections[i].EndBlock; end != 0 && at >= end {
		return
	}
	e.EditSections(func(sections []docx.Section) []docx.Section {
		original := sections[i]
		sections[i].EndBlock = at
		next := original
		next.Landscape = landscape
		next.BreakType = kind
		return slices.Insert(sections, i+1, next)
	})
}

func (e *Editor) DeleteSectionBreak() {
	index := e.SectionIndex()
	if index == len(e.Document.Sections)-1 {
		index--
	}
	if index < 0 {
		return
	}
	e.EditSections(func(sections []docx.Section) []docx.Section {
		// The following section's formatting applies to the joined section.
		sections[index+1].BreakType = sections[index].BreakType
		return slices.Delete(sections, index, index+1)
	})
}

func (e *Editor) SetHeaderFooter(section int, where string, footer bool, text string, number bool) error {
	if section < 0 || section >= len(e.Document.Sections) {
		return i18n.Error("docview.invalidSection")
	}
	sec := e.Document.Sections[section]
	ref, blocks := sec.HeaderRefs[where], e.Document.Headers
	if footer {
		ref, blocks = sec.FooterRefs[where], e.Document.Footers
	}
	before := blocks[ref]
	para := &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: text, Props: docx.RunProps{Color: "9ca3af"}}}}
	if number {
		para.Inlines = append(para.Inlines, &docx.Field{Kind: "simple", Instruction: "PAGE"})
	}
	after := []docx.Block{para}
	var appliedErr error
	e.apply([]action{{changed: []int{0}, apply: func(undo bool) {
		target := after
		if undo {
			target = before
		}
		appliedErr = e.Document.SetHeaderFooter(section, where, footer, target)
	}}}, e.Selection, timeZero)
	return appliedErr
}

func (e *Editor) InsertNote(endnote bool, text string) int {
	notes := e.Document.Footnotes
	if endnote {
		notes = e.Document.Endnotes
	}
	id := 1
	for key := range notes {
		id = max(id, key+1)
	}
	edit, caret, ok := e.insertInlineAction(&docx.FootnoteRef{ID: id, Endnote: endnote})
	if !ok {
		return 0
	}
	body := []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: text}}}}
	note := action{changed: edit.changed, apply: func(undo bool) {
		if undo {
			e.Document.SetNote(id, endnote, nil)
		} else {
			e.Document.SetNote(id, endnote, body)
		}
	}}
	e.apply([]action{note, edit}, Selection{caret, caret}, timeZero)
	return id
}

func (e *Editor) SetNoteNumbering(endnote bool, options docx.NoteNumbering) {
	before := e.Document.NoteNumbering(endnote)
	if before == options {
		return
	}
	e.apply([]action{{changed: []int{0}, apply: func(undo bool) {
		value := options
		if undo {
			value = before
		}
		e.Document.SetNoteNumbering(endnote, value)
	}}}, e.Selection, timeZero)
}

func (e *Editor) NoteLocation(id int, endnote bool) (page int, anchor Pos, found bool) {
	for _, ref := range e.paragraphs {
		offset := 0
		for _, item := range ref.p.Inlines {
			if note, ok := item.(*docx.FootnoteRef); ok && note.ID == id && note.Endnote == endnote {
				anchor = Pos{ref.pos.Path, offset}
				page, _, _, found = e.VisualCaret(anchor)
				if endnote && found {
					page = len(e.Layout.Pages) - 1
				}
				return
			}
			offset += inlineSize(item)
		}
	}
	return
}

func (e *Editor) InsertTOC(levels int) {
	i := e.Selection.Focus.Path[0] + 1
	para := &docx.Paragraph{Inlines: []docx.Inline{&docx.Field{
		Instruction: fmt.Sprintf(`TOC \o "1-%d"`, min(9, max(1, levels))), Kind: "simple",
	}}}
	e.apply([]action{e.replaceBlocks(i, i, []docx.Block{para})}, e.Selection, timeZero)
}

func (e *Editor) InsertFigureTable(sequence string) {
	focus := e.Selection.Focus
	if len(focus.Path) == 0 {
		return
	}
	at := focus.Path[0] + 1
	field := &docx.Field{
		Instruction: fmt.Sprintf("TOC \\c %q", sequence), Kind: "simple",
		Inlines: []docx.Inline{&docx.Run{Text: e.Layout.FigureTable(sequence)}},
	}
	p := &docx.Paragraph{Inlines: []docx.Inline{field}}
	e.apply([]action{e.replaceBlocks(at, at, []docx.Block{p})}, e.Selection, timeZero)
}

func (e *Editor) UpdateTOC() {
	e.Layout.Relayout([]int{0})
	if e.Document.Settings.ReadOnly {
		return
	}
	var edits []action
	for _, ref := range e.paragraphs {
		var updated []docx.Inline
		for i, item := range ref.p.Inlines {
			field, ok := item.(*docx.Field)
			if !ok || field.Kind != "simple" {
				continue
			}
			label := layout.FigureTableSequence(field.Instruction)
			if label == "" {
				continue
			}
			value := e.Layout.FigureTable(label)
			if len(field.Inlines) == 1 {
				run, ok := field.Inlines[0].(*docx.Run)
				if ok && run.VisibleText() == value {
					continue
				}
			}
			if updated == nil {
				updated = slices.Clone(ref.p.Inlines)
			}
			next := *field
			next.Inlines = []docx.Inline{&docx.Run{Text: value}}
			updated[i] = &next
		}
		if updated != nil {
			edits = append(edits, e.setParagraph(ref.pos, ref.p, ref.p.Props, updated))
		}
	}
	e.apply(edits, e.Selection, timeZero)
}

func (e *Editor) SetRevisionDisplay(v layout.RevisionView) {
	if e.options.Revisions == v {
		return
	}
	e.options.Revisions = v
	e.Layout = layout.LayoutDoc(e.Document, e.shaper, e.options)
	e.refreshWeb()
}

type NoteAnchor struct {
	ID      int
	Endnote bool
	Pos     Pos
}

func (e *Editor) NoteAnchors() []NoteAnchor {
	var out []NoteAnchor
	for _, ref := range e.paragraphs {
		offset := 0
		for _, item := range ref.p.Inlines {
			if note, ok := item.(*docx.FootnoteRef); ok {
				out = append(out, NoteAnchor{note.ID, note.Endnote, Pos{ref.pos.Path, offset}})
			}
			offset += inlineSize(item)
		}
	}
	return out
}

func (e *Editor) CurrentEquation() *docx.Equation {
	pos := e.Selection.Focus
	p := e.Paragraph(pos)
	if p == nil {
		return nil
	}
	offset := 0
	for _, item := range p.Inlines {
		end := offset + inlineSize(item)
		if eq, ok := item.(*docx.Equation); ok && pos.Offset >= offset && pos.Offset <= end {
			return eq
		}
		offset = end
	}
	return nil
}

func (e *Editor) ReplaceEquation(old, next *docx.Equation) {
	for _, ref := range e.paragraphs {
		for i, item := range ref.p.Inlines {
			if item != old {
				continue
			}
			changed := slices.Clone(ref.p.Inlines)
			changed[i] = next
			e.apply([]action{e.setParagraph(ref.pos, ref.p, ref.p.Props, changed)}, e.Selection, timeZero)
			return
		}
	}
}

func (e *Editor) InsertCaption(label, text string) {
	at := min(len(e.Document.Body), e.Selection.Focus.Path[0]+1)
	paragraph := &docx.Paragraph{Inlines: e.Document.NewCaption(label, text)}
	pos := Pos{Path: []int{at}, Offset: inlinesSize(paragraph.Inlines)}
	e.apply([]action{{changed: []int{at}, apply: func(undo bool) {
		if undo {
			e.Document.ReplaceBlocks(at, at+1, nil)
		} else {
			e.Document.ReplaceBlocks(at, at, []docx.Block{paragraph})
		}
	}}}, Selection{pos, pos}, timeZero)
}
