package docview

import (
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/docx"
)

// RemovePageNumbers strips PAGE fields from the current section's headers and
// footers, preserving text, total-page fields and other content.
func (e *Editor) RemovePageNumbers() {
	index := e.SectionIndex()
	var edits []action
	for _, footer := range []bool{false, true} {
		refs, parts := e.Document.Sections[index].HeaderRefs, e.Document.Headers
		if footer {
			refs, parts = e.Document.Sections[index].FooterRefs, e.Document.Footers
		}
		for _, variant := range []string{"default", "first", "even"} {
			original := parts[refs[variant]]
			updated := slices.Clone(original)
			changed := false
			for i, item := range original {
				p, ok := item.(*docx.Paragraph)
				if !ok {
					continue
				}
				inlines := slices.DeleteFunc(slices.Clone(p.Inlines), func(item docx.Inline) bool {
					field, ok := item.(*docx.Field)
					if !ok || field.Kind != "simple" {
						return false
					}
					words := strings.Fields(field.Instruction)
					return len(words) > 0 && strings.EqualFold(words[0], "PAGE")
				})
				if len(inlines) != len(p.Inlines) {
					copy := *p
					copy.Inlines = inlines
					updated[i], changed = &copy, true
				}
			}
			if changed {
				edits = append(edits, action{changed: []int{0}, apply: func(undo bool) {
					target := updated
					if undo {
						target = original
					}
					_ = e.Document.SetHeaderFooter(index, variant, footer, target)
				}})
			}
		}
	}
	e.apply(edits, e.Selection, timeZero)
}
