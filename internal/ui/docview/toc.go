package docview

import (
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/docx"
)

// RemoveTOC removes generated heading tables and leaves figure tables in place.
func (e *Editor) RemoveTOC() {
	var actions []action
	for i := len(e.Document.Body) - 1; i >= 0; i-- {
		p, ok := e.Document.Body[i].(*docx.Paragraph)
		if !ok {
			continue
		}
		kept := slices.DeleteFunc(slices.Clone(p.Inlines), headingTOC)
		if len(kept) == len(p.Inlines) {
			continue
		}
		actions = append(actions, e.setParagraph(Pos{Path: []int{i}}, p, p.Props, kept))
	}
	e.apply(actions, e.Selection, timeZero)
}

func headingTOC(item docx.Inline) bool {
	field, ok := item.(*docx.Field)
	if !ok || field.Kind != "simple" {
		return false
	}
	fields := strings.Fields(field.Instruction)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "TOC") {
		return false
	}
	return !slices.ContainsFunc(fields, func(value string) bool { return strings.EqualFold(value, `\c`) })
}
