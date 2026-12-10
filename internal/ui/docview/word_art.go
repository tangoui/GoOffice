package docview

import (
	"slices"

	"onepage-office/internal/core/ooxml/docx"
)

func (e *Editor) CurrentWordArt() *docx.WordArt {
	pos := e.Selection.Focus
	p := e.Paragraph(pos)
	if p == nil {
		return nil
	}
	offset := 0
	for _, item := range p.Inlines {
		if art, ok := item.(*docx.WordArt); ok && (pos.Offset == offset || pos.Offset == offset+1) {
			return art
		}
		offset += inlineSize(item)
	}
	return nil
}

func (e *Editor) UpdateWordArt(before, after *docx.WordArt) {
	if before == nil {
		e.InsertInline(after)
		return
	}
	pos := e.Selection.Focus
	p := e.Paragraph(pos)
	if p != nil {
		if index := slices.Index(p.Inlines, docx.Inline(before)); index >= 0 {
			values := slices.Clone(p.Inlines)
			values[index] = after
			e.apply([]action{e.setParagraph(pos, p, p.Props, values)}, e.Selection, timeZero)
		}
	}
}
