package docview

import (
	"strings"

	"github.com/go-text/typesetting/segmenter"

	"onepage-office/internal/core/ooxml/docx"
)

func (e *Editor) SetDropCap(mode string) {
	focus := e.Selection.Focus
	if len(focus.Path) != 1 {
		return
	}
	at := focus.Path[0]
	p := e.Paragraph(focus)
	if p == nil {
		return
	}
	if at > 0 && p.Props.DropCap == "" {
		if before, ok := e.Document.Body[at-1].(*docx.Paragraph); ok && before.Props.DropCap != "" {
			at, p = at-1, before
		}
	}
	caret := Pos{Path: []int{at}}
	if p.Props.DropCap != "" {
		if mode != "" {
			props := p.Props
			props.DropCap = mode
			e.apply([]action{e.setParagraph(caret, p, props, p.Inlines)}, e.Selection, timeZero)
			return
		}
		if at+1 >= len(e.Document.Body) {
			return
		}
		next, ok := e.Document.Body[at+1].(*docx.Paragraph)
		if !ok {
			return
		}
		nextPos := Pos{Path: []int{at + 1}}
		font := styleAt(next.Inlines, 0)
		inserted := &docx.Run{Text: p.Text(), Props: font}
		inlines := append([]docx.Inline{inserted}, next.Inlines...)
		props := next.Props
		props.PageBreakBefore = props.PageBreakBefore || p.Props.PageBreakBefore
		e.apply([]action{e.setParagraph(nextPos, next, props, inlines), e.replaceBlocks(at, at+1, nil)},
			Selection{caret, caret}, timeZero)
		return
	}
	if mode == "" || len(p.Inlines) == 0 {
		return
	}
	first, ok := p.Inlines[0].(*docx.Run)
	if !ok || strings.TrimSpace(first.VisibleText()) == "" {
		return
	}
	runes := []rune(first.VisibleText())
	var seg segmenter.Segmenter
	seg.Init(runes)
	iter := seg.GraphemeIterator()
	if !iter.Next() {
		return
	}
	initial := iter.Grapheme().Text
	if strings.TrimSpace(string(initial)) == "" {
		return
	}
	head, tail := splitInlines(p.Inlines, len(initial))
	if inlinesSize(tail) == 0 {
		return
	}
	capRun := *head[0].(*docx.Run)
	capRun.Props.SizeHalfPt = max(22, e.CurrentFont().SizeHalfPt) * 3
	cap := &docx.Paragraph{Props: docx.ParaProps{DropCap: mode, DropCapLines: 3, PageBreakBefore: p.Props.PageBreakBefore},
		Inlines: []docx.Inline{&capRun}}
	props := p.Props
	props.PageBreakBefore = false
	next := Pos{Path: []int{at + 1}}
	e.apply([]action{e.setParagraph(caret, p, props, tail), e.replaceBlocks(at, at, []docx.Block{cap})},
		Selection{next, next}, timeZero)
}
