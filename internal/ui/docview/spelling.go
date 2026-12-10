package docview

import "onepage-office/internal/core/spelling"

type SpellingIssue struct {
	Word  string
	Range Selection
}

func (e *Editor) SpellingIssues() []SpellingIssue {
	var out []SpellingIssue
	for _, ref := range e.paragraphs {
		for _, issue := range spelling.Check(string(visible(ref.p))) {
			out = append(out, SpellingIssue{issue.Word, Selection{
				Pos{ref.pos.Path, issue.Start}, Pos{ref.pos.Path, issue.End},
			}})
		}
	}
	return out
}

func (e *Editor) SpellingAt(path []int) []spelling.Mistake {
	content := string(visible(e.Paragraph(Pos{Path: path})))
	if result, ok := e.spellingCache[content]; ok {
		return result
	}
	if len(e.spellingCache) >= 256 {
		clear(e.spellingCache)
	}
	if e.spellingCache == nil {
		e.spellingCache = make(map[string][]spelling.Mistake)
	}
	result := spelling.Check(content)
	e.spellingCache[content] = result
	return result
}
