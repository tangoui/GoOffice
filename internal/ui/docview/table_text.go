package docview

import (
	"onepage-office/internal/core/ooxml/docx"
)

func (e *Editor) CanConvertTextToTable() bool {
	a, b := e.Selection.Ordered()
	return !e.Selection.Empty() && len(a.Path) == 1 && len(b.Path) == 1 && e.allBodyParagraphs(a.Path[0], b.Path[0])
}

func (e *Editor) ConvertTextToTable(separator string) {
	if !e.CanConvertTextToTable() || separator == "" {
		return
	}
	a, b := e.Selection.Ordered()
	first, last := e.Paragraph(a), e.Paragraph(b)
	left, _ := splitInlines(first.Inlines, a.Offset)
	_, right := splitInlines(last.Inlines, b.Offset)
	var blocks []docx.Block
	if len(left) != 0 {
		p := *first
		p.Inlines = left
		blocks = append(blocks, &p)
	}
	tableIndex := a.Path[0] + len(blocks)
	blocks = append(blocks, docx.TableFromText(e.SelectedText(), separator))
	if len(right) != 0 {
		p := *last
		p.Inlines = right
		blocks = append(blocks, &p)
	} else if b.Path[0]+1 == len(e.Document.Body) {
		blocks = append(blocks, &docx.Paragraph{})
	}
	pos := Pos{Path: []int{tableIndex, 0, 0, 0}}
	e.apply([]action{e.replaceBlocks(a.Path[0], b.Path[0]+1, blocks)}, Selection{pos, pos}, timeZero)
}

func (e *Editor) ConvertTableToText(separator string) {
	table, _, _ := e.TableAtCaret()
	if table == nil || separator == "" {
		return
	}
	at := e.Selection.Focus.Path[0]
	pos := Pos{Path: []int{at}}
	e.apply([]action{e.replaceBlocks(at, at+1, docx.TableText(table, separator))}, Selection{pos, pos}, timeZero)
}
