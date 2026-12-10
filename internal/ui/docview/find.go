package docview

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/docx"
)

type FindOptions struct {
	Query                              string
	CaseSensitive, WholeWord, Wildcard bool
}

func findRE(opt FindOptions) *regexp.Regexp {
	if opt.Query == "" {
		return nil
	}
	pattern := regexp.QuoteMeta(opt.Query)
	if opt.Wildcard {
		var out strings.Builder
		escaped := false
		for _, r := range opt.Query {
			switch {
			case escaped:
				out.WriteString(regexp.QuoteMeta(string(r)))
				escaped = false
			case r == '\\':
				escaped = true
			case r == '?':
				out.WriteString(".")
			case r == '*':
				out.WriteString(".*?")
			default:
				out.WriteString(regexp.QuoteMeta(string(r)))
			}
		}
		if escaped {
			out.WriteString(`\\`)
		}
		pattern = out.String()
	}
	if !opt.CaseSensitive {
		pattern = "(?i)" + pattern
	}
	patternRE, _ := regexp.Compile(pattern)
	return patternRE
}

func (e *Editor) Find(opt FindOptions) []Selection {
	re := findRE(opt)
	if re == nil {
		return nil
	}
	var out []Selection
	for _, ref := range e.paragraphs {
		raw := visible(ref.p)
		text := string(raw)
		lastByte, lastRune := 0, 0
		for _, pair := range re.FindAllStringIndex(text, -1) {
			start := lastRune + utf8.RuneCountInString(text[lastByte:pair[0]])
			end := start + utf8.RuneCountInString(text[pair[0]:pair[1]])
			lastByte, lastRune = pair[1], end
			if end == start || opt.WholeWord && !isWholeWord(raw, start, end) {
				continue
			}
			out = append(out, Selection{Pos{ref.pos.Path, start}, Pos{ref.pos.Path, end}})
		}
	}
	return out
}

func isWholeWord(text []rune, start, end int) bool {
	word := func(r rune) bool {
		return r == '_' || unicode.IsDigit(r) || unicode.IsLetter(r) && !unicode.Is(unicode.Han, r)
	}
	return (start == 0 || !word(text[start-1]) || !word(text[start])) &&
		(end == len(text) || !word(text[end]) || !word(text[end-1]))
}

func (e *Editor) ReplaceAll(opt FindOptions, value string) int {
	matches := e.Find(opt)
	if len(matches) == 0 {
		return 0
	}
	var edits []action
	var p *docx.Paragraph
	var inlines []docx.Inline
	var pos Pos
	for _, m := range reverseMatches(matches) {
		a, b := m.Ordered()
		q := e.Paragraph(a)
		if q != p {
			if p != nil {
				edits = append(edits, e.setParagraph(pos, p, p.Props, inlines))
			}
			p, pos, inlines = q, a, q.Inlines
		}
		if e.Document.Settings.TrackChanges {
			del := e.Document.NewRevision(docx.RevisionDelete)
			var ins *docx.Revision
			if value != "" {
				r := e.Document.NewRevision(docx.RevisionInsert)
				ins = &r
			}
			inlines = trackInlines(inlines, a.Offset, b.Offset, value, nil, &del, ins)
		} else {
			inlines = replaceInlineText(inlines, a.Offset, b.Offset, value, nil, "")
		}
	}
	edits = append(edits, e.setParagraph(pos, p, p.Props, inlines))
	e.apply(edits, e.Selection, timeZero)
	return len(matches)
}
