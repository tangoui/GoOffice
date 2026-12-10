package docview

import (
	"slices"
	"strings"
	"unicode"
)

type SpeechSentence struct {
	Text  string
	Range Selection
}

func (e *Editor) SpeechSentences() []SpeechSentence {
	return e.SpeechSentencesFor(e.Selection)
}

func (e *Editor) SpeechSentencesFor(selection Selection) []SpeechSentence {
	var result []SpeechSentence
	start, end := selection.Ordered()
	for _, ref := range e.paragraphs {
		text := visible(ref.p)
		from, to := 0, len(text)
		if !selection.Empty() {
			if slices.Compare(ref.pos.Path, start.Path) < 0 || slices.Compare(ref.pos.Path, end.Path) > 0 {
				continue
			}
			if slices.Equal(ref.pos.Path, start.Path) {
				from = min(start.Offset, to)
			}
			if slices.Equal(ref.pos.Path, end.Path) {
				to = min(end.Offset, to)
			}
		}
		appendPart := func(a, b int) {
			for a < b && unicode.IsSpace(text[a]) {
				a++
			}
			for b > a && unicode.IsSpace(text[b-1]) {
				b--
			}
			if a < b {
				result = append(result, SpeechSentence{Text: string(text[a:b]),
					Range: Selection{Pos{ref.pos.Path, a}, Pos{ref.pos.Path, b}}})
			}
		}
		a := from
		for i := from; i < to; i++ {
			if isSpeechEnd(text, i, to) {
				b := i + 1
				for b < to && isSentenceSuffix(text[b]) {
					b++
				}
				appendPart(a, b)
				i, a = b-1, b
			}
		}
		appendPart(a, to)
	}
	return result
}

func isSpeechEnd(runes []rune, at, end int) bool {
	switch runes[at] {
	case '\n', '\r', '\u3002', '\uff01', '\uff1f', '!', '?':
		return true
	case '.':
		return at+1 >= end || unicode.IsSpace(runes[at+1]) || isSentenceSuffix(runes[at+1])
	}
	return false
}

func isSentenceSuffix(r rune) bool {
	return r == '"' || r == '\'' || r == '\u201d' || r == '\u2019' || r == '\u300d' || r == '\u300f' ||
		r == '\uff01' || r == '\uff1f' || r == '?' || r == '!'
}

func (e *Editor) DocumentText() string {
	var paragraphs []string
	for _, ref := range e.paragraphs {
		paragraphs = append(paragraphs, string(visible(ref.p)))
	}
	return strings.Join(paragraphs, "\n")
}
