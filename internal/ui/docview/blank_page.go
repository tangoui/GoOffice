package docview

import (
	"slices"

	"onepage-office/internal/core/ooxml/docx"
)

func (e *Editor) InsertBlankPage(landscape bool) {
	focus := e.Selection.Focus
	if len(focus.Path) != 1 {
		return
	}
	current := e.SectionIndex()
	original := e.Document.Sections[current]
	if landscape == original.Landscape {
		e.InsertInline(&docx.Run{Text: "\n\n", Props: e.CurrentFont(), BreakTypes: map[int]string{0: "page", 1: "page"}})
		return
	}
	paragraph := e.Paragraph(focus)
	if paragraph == nil {
		return
	}
	at := focus.Path[0]
	head, tail := splitInlines(paragraph.Inlines, focus.Offset)
	afterParagraph := &docx.Paragraph{Props: paragraph.Props, Inlines: tail}
	afterParagraph.Props.PageBreakBefore = false
	blocks := []docx.Block{&docx.Paragraph{}, afterParagraph}
	insert := e.replaceBlocks(at+1, at+1, blocks)
	before := slices.Clone(e.Document.Sections)
	sectionEdit := action{changed: []int{at}, apply: func(undo bool) {
		if undo {
			e.Document.SetSections(before)
			return
		}
		sections := slices.Clone(e.Document.Sections)
		resume := sections[current]
		blank := original
		blank.Landscape, blank.BreakType, blank.EndBlock = landscape, "nextPage", at+2
		resume.BreakType = "nextPage"
		sections[current].EndBlock = at + 1
		e.Document.SetSections(slices.Insert(sections, current+1, blank, resume))
	}}
	pos := Pos{Path: []int{at + 1}}
	e.apply([]action{e.setParagraph(focus, paragraph, paragraph.Props, head), insert, sectionEdit}, Selection{pos, pos}, timeZero)
}
