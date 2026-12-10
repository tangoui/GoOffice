package docview

import (
	"bytes"

	"onepage-office/internal/core/macro"
	"onepage-office/internal/core/ooxml/docx"
)

func (e *Editor) SetMacroData(data []byte) {
	previous := e.Document.MacroData()
	if bytes.Equal(data, previous) {
		return
	}
	e.apply([]action{{apply: func(undo bool) {
		if undo {
			e.Document.SetMacroData(previous)
		} else {
			e.Document.SetMacroData(data)
		}
	}}}, e.Selection, timeZero)
}

func (e *Editor) ApplyMacroParagraphs(edits []macro.ParagraphChange) error {
	if len(edits) == 0 {
		return nil
	}
	if e.Document.Settings.ReadOnly {
		return macro.ErrBlocked
	}
	for _, edit := range edits {
		if edit.Block < 0 || edit.Block >= len(e.Document.Body) {
			return macro.ErrChanged
		}
		p, ok := e.Document.Body[edit.Block].(*docx.Paragraph)
		if !ok || p.Text() != edit.Before {
			return macro.ErrChanged
		}
	}
	ops := make([]action, 0, len(edits))
	for _, edit := range edits {
		p := e.Document.Body[edit.Block].(*docx.Paragraph)
		size := inlinesSize(p.Inlines)
		var next []docx.Inline
		if e.Document.Settings.TrackChanges {
			del := e.Document.NewRevision(docx.RevisionDelete)
			ins := e.Document.NewRevision(docx.RevisionInsert)
			next = trackInlines(p.Inlines, 0, size, edit.Text, nil, &del, &ins)
		} else {
			next = replaceInlineText(p.Inlines, 0, size, edit.Text, nil, "")
		}
		ops = append(ops, e.setParagraph(Pos{Path: []int{edit.Block}}, p, p.Props, next))
	}
	e.apply(ops, e.Selection, timeZero)
	return nil
}
