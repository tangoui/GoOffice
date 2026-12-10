package docview

import (
	"strings"
	"time"
	"unicode"
)

func (e *Editor) TypeWithOptions(text string, now time.Time, chineseQuotes, autoLists bool) {
	if autoLists && e.startTypedList(text) {
		e.cancelComposition()
		return
	}
	if chineseQuotes && strings.ContainsAny(text, `"'`) {
		start, _ := e.Selection.Ordered()
		before := visible(e.Paragraph(start))
		var prev rune
		if start.Offset > 0 && start.Offset <= len(before) {
			prev = before[start.Offset-1]
		}
		text = strings.Map(func(r rune) rune {
			open := prev == 0 || unicode.IsSpace(prev) || strings.ContainsRune("([{（【《〈“‘「『：:，、。！？", prev)
			switch r {
			case '"':
				if open || prev == '’' {
					r = '“'
				} else {
					r = '”'
				}
			case '\'':
				if open || prev == '”' {
					r = '‘'
				} else {
					r = '’'
				}
			}
			prev = r
			return r
		}, text)
	}
	e.Type(text, now)
}

func (e *Editor) startTypedList(text string) bool {
	if text != " " && text != "1. " && text != "- " {
		return false
	}
	if !e.Selection.Empty() || e.Document.Settings.TrackChanges || e.Document.Settings.ReadOnly {
		return false
	}
	pos := e.Selection.Focus
	p := e.Paragraph(pos)
	if p == nil || p.Props.NumID != 0 {
		return false
	}
	content := visible(p)
	if pos.Offset != len(content) {
		return false
	}
	var format, pattern string
	switch string(content) + text {
	case "1. ":
		format, pattern = "decimal", "%1."
	case "- ":
		format, pattern = "bullet", "•"
	default:
		return false
	}
	props := p.Props
	props.NumID, props.NumLevel = e.listNumbering(format, pattern), 0
	caret := Pos{Path: pos.Path}
	inlines := replaceInlineText(p.Inlines, 0, pos.Offset, "", nil, "")
	e.apply([]action{e.setParagraph(pos, p, props, inlines)}, Selection{caret, caret}, timeZero)
	return true
}
