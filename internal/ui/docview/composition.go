package docview

import (
	"slices"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

type composition struct {
	text    string
	cursor  int
	start   Pos
	preview *layout.DocLayout
}

func (e *Editor) SetComposition(text string, cursor int) {
	if text == "" {
		e.cancelComposition()
		return
	}
	if e.composition != nil && e.composition.text == text {
		e.composition.cursor = min(max(0, cursor), utf8.RuneCountInString(text))
		return
	}
	a, b := e.Selection.Ordered()
	p := e.Paragraph(a)
	if p == nil {
		return
	}
	if !slices.Equal(a.Path, b.Path) {
		b = a
	}
	copyDoc := *e.Document
	copyDoc.Body = replacePreviewParagraph(e.Document.Body, a.Path, text, a.Offset, b.Offset)
	e.composition = &composition{
		text: text, cursor: min(max(0, cursor), utf8.RuneCountInString(text)), start: a,
		preview: layout.LayoutDoc(&copyDoc, e.shaper, e.options),
	}
}

func replacePreviewParagraph(blocks []docx.Block, path []int, s string, from, to int) []docx.Block {
	if len(path) == 0 {
		return blocks
	}
	out := slices.Clone(blocks)
	i := path[0]
	switch b := blocks[i].(type) {
	case *docx.Paragraph:
		clone := *b
		clone.Inlines = replaceInlineText(b.Inlines, from, to, s, nil, "single")
		out[i] = &clone
	case *docx.SDT:
		clone := *b
		clone.Blocks = replacePreviewParagraph(b.Blocks, path[1:], s, from, to)
		out[i] = &clone
	case *docx.Table:
		clone := *b
		r, c := path[1], path[2]
		clone.Rows = slices.Clone(b.Rows)
		clone.Rows[r].Cells = slices.Clone(b.Rows[r].Cells)
		clone.Rows[r].Cells[c].Blocks = replacePreviewParagraph(b.Rows[r].Cells[c].Blocks, path[3:], s, from, to)
		out[i] = &clone
	}
	return out
}

func (e *Editor) cancelComposition() { e.composition = nil }

func (e *Editor) VisibleLayout() *layout.DocLayout {
	if e.composition != nil {
		return e.composition.preview
	}
	if e.web != nil {
		return e.web
	}
	return e.Layout
}

func (e *Editor) DisplayCaret() Pos {
	if c := e.composition; c != nil {
		return Pos{c.start.Path, c.start.Offset + c.cursor}
	}
	return e.Selection.Focus
}
