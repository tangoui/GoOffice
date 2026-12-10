package docview

import (
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/docx"
)

func (e *Editor) MarkIndexEntry(term string) {
	_, at := e.Selection.Ordered()
	p := e.Paragraph(at)
	term = strings.TrimSpace(term)
	if p == nil || term == "" {
		return
	}
	head, tail := splitInlines(p.Inlines, at.Offset)
	next := append(append(head, docx.NewIndexEntry(term)), tail...)
	e.apply([]action{e.setParagraph(at, p, p.Props, next)}, e.Selection, timeZero)
}

func (e *Editor) InsertIndex() {
	if len(e.Selection.Focus.Path) == 0 {
		return
	}
	at := e.Selection.Focus.Path[0] + 1
	field := &docx.Field{Kind: "simple", Instruction: "INDEX", Inlines: []docx.Inline{&docx.Run{Text: e.Layout.IndexText()}}}
	p := &docx.Paragraph{Inlines: []docx.Inline{field}}
	e.apply([]action{e.replaceBlocks(at, at, []docx.Block{p})}, e.Selection, timeZero)
}

func (e *Editor) UpdateIndex() {
	e.Layout.Relayout([]int{0})
	if e.Document.Settings.ReadOnly {
		return
	}
	value := e.Layout.IndexText()
	var edits []action
	for _, ref := range e.paragraphs {
		var updated []docx.Inline
		for i, item := range ref.p.Inlines {
			field, ok := item.(*docx.Field)
			if !ok || field.Kind != "simple" {
				continue
			}
			parts := strings.Fields(field.Instruction)
			if len(parts) == 0 || !strings.EqualFold(parts[0], "INDEX") {
				continue
			}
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
