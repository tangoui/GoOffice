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
