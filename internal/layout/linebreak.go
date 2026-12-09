package layout

import (
	"strings"
	"unicode"

	"github.com/go-text/typesetting/segmenter"
)

type breakKind uint8

const (
	insideGrapheme breakKind = iota
	emergencyBreak
	wordBreak
	forcedBreak
)

func lineBreaks(text []rune) []breakKind {
	result := make([]breakKind, len(text)+1)
	var seg segmenter.Segmenter
	seg.Init(text)
	graphemes := seg.GraphemeIterator()
	for graphemes.Next() {
		g := graphemes.Grapheme()
		at := g.Offset + len(g.Text)
		if at == len(text) || allowsCJKBreak(text[at-1], text[at]) {
			result[at] = emergencyBreak
		}
	}
	lines := seg.LineIterator()
	for lines.Next() {
		line := lines.Line()
		at := line.Offset + len(line.Text)
		if line.IsMandatoryBreak && at < len(text) {
			result[at] = forcedBreak
		} else if result[at] == emergencyBreak {
			result[at] = wordBreak
		}
	}
	return result
}

func allowsCJKBreak(left, right rune) bool {
	const noLineStart = "，。、；：？！）］｝〉》」』】〕〗〙〛’”…"
	const noLineEnd = "（［｛〈《「『【〔〖〘〚‘“"
	return !strings.ContainsRune(noLineStart, right) && !strings.ContainsRune(noLineEnd, left)
}

func isLineSeparator(r rune) bool {
	return strings.ContainsRune("\n\r\v\f\u0085\u2028\u2029", r)
}

func breakableSpace(r rune) bool {
	return unicode.IsSpace(r) && r != '\u00a0' && r != '\u202f' && !isLineSeparator(r)
}
