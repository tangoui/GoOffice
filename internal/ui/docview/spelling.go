package docview

import (
	"strings"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/spelling"
	"onepage-office/internal/ui/layout"
)

type SpellingIssue struct {
	Word  string
	Range Selection
}

func (e *Editor) SpellingIssues() []SpellingIssue {
	var out []SpellingIssue
	for _, ref := range e.paragraphs {
		for _, issue := range e.spellingFor(ref.p) {
			out = append(out, SpellingIssue{issue.Word, Selection{
				Pos{ref.pos.Path, issue.Start}, Pos{ref.pos.Path, issue.End},
			}})
		}
	}
	return out
}

func (e *Editor) SpellingAt(path []int) []spelling.Mistake {
	return e.spellingFor(e.Paragraph(Pos{Path: path}))
}

func (e *Editor) spellingFor(paragraph *docx.Paragraph) []spelling.Mistake {
	if paragraph == nil {
		return nil
	}
	content := string(visible(paragraph))
	result, cached := e.spellingCache[content]
	if !cached {
		if len(e.spellingCache) >= 256 {
			clear(e.spellingCache)
		}
		if e.spellingCache == nil {
			e.spellingCache = make(map[string][]spelling.Mistake)
		}
		result = spelling.Check(content)
		e.spellingCache[content] = result
	}
	var english []spelling.Mistake
	for _, issue := range result {
		props := layout.EffectiveRunProps(e.Document, paragraph, styleAt(paragraph.Inlines, issue.Start+1))
		tag, _, _ := strings.Cut(strings.ToLower(props.Language), "-")
		if tag == "" || tag == "en" {
			english = append(english, issue)
		}
	}
	return english
}
