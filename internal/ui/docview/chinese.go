package docview

import (
	"slices"
	"strings"
	"unicode/utf8"

	"onepage-office/internal/core/chinesetype"
	"onepage-office/internal/core/ooxml/docx"
)

// ConvertChinese edits adjacent selected text as a phrase, then distributes
// the result over the original styled runs. Objects and fields stay in place.
func (e *Editor) ConvertChinese(mode string) error {
	if e.Selection.Empty() || e.Document.Settings.ReadOnly {
		return nil
	}
	start, end := e.Selection.Ordered()
	after := end
	var edits []action
	for _, ref := range e.selectedParagraphs() {
		from, to := 0, inlinesSize(ref.p.Inlines)
		if slices.Equal(ref.pos.Path, start.Path) {
			from = start.Offset
		}
		if slices.Equal(ref.pos.Path, end.Path) {
			to = end.Offset
		}
		left, rest := splitInlines(ref.p.Inlines, from)
		selected, right := splitInlines(rest, to-from)
		var next []docx.Inline
		for i := 0; i < len(selected); {
			r, ok := selected[i].(*docx.Run)
			if !ok || strings.ContainsAny(r.VisibleText(), "\n\t") {
				next = append(next, selected[i])
				i++
				continue
			}
			j := i
			var text strings.Builder
			for ; j < len(selected); j++ {
				run, ok := selected[j].(*docx.Run)
				if !ok || strings.ContainsAny(run.VisibleText(), "\n\t") {
					break
				}
				text.WriteString(run.VisibleText())
			}
			result, err := chinesetype.Convert(mode, text.String())
			if err != nil {
				return err
			}
			if result == text.String() {
				next = append(next, selected[i:j]...)
			} else {
				replacement := []rune(result)
				originalLen := utf8.RuneCountInString(text.String())
				used, offset := 0, 0
				for _, item := range selected[i:j] {
					run := item.(*docx.Run)
					n := utf8.RuneCountInString(run.VisibleText())
					offset += n
					until := offset * len(replacement) / originalLen
					next = append(next, docx.ReplaceRunText(run, 0, n, string(replacement[used:until])))
					used = until
				}
			}
			i = j
		}
		if slices.Equal(selected, next) {
			continue
		}
		if slices.Equal(ref.pos.Path, end.Path) {
			after.Offset = from + inlinesSize(next)
		}
		edits = append(edits, e.setParagraph(ref.pos, ref.p, ref.p.Props, append(append(left, next...), right...)))
	}
	e.apply(edits, Selection{start, after}, timeZero)
	return nil
}
