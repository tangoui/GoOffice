package docview

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func (e *Editor) CurrentFont() docx.RunProps {
	if e.pendingStyle != nil {
		return *e.pendingStyle
	}
	start, _ := e.Selection.Ordered()
	p := e.Paragraph(start)
	if p == nil {
		return docx.RunProps{}
	}
	return layout.EffectiveRunProps(e.Document, p, styleAt(p.Inlines, start.Offset))
}

func (e *Editor) CurrentParagraph() docx.ParaProps {
	if p := e.Paragraph(e.Selection.Focus); p != nil {
		return p.Props
	}
	return docx.ParaProps{}
}

func (e *Editor) selectedParagraphs() []paragraphRef {
	a, b := e.Selection.Ordered()
	start, end := e.positionIndex(a), e.positionIndex(b)
	if start >= len(e.paragraphs) {
		return nil
	}
	if end > start && b.Offset == 0 {
		end--
	}
	return e.paragraphs[start:min(end+1, len(e.paragraphs))]
}

func (e *Editor) FormatParagraphs(format func(*docx.ParaProps)) {
	var edits []action
	for _, ref := range e.selectedParagraphs() {
		props := ref.p.Props
		format(&props)
		edits = append(edits, e.setParagraph(ref.pos, ref.p, props, ref.p.Inlines))
	}
	e.apply(edits, e.Selection, timeZero)
}

func (e *Editor) FormatText(format func(*docx.RunProps)) {
	if e.Selection.Empty() {
		p := e.CurrentFont()
		format(&p)
		e.pendingStyle = &p
		e.groupTime = timeZero
		return
	}
	a, b := e.Selection.Ordered()
	var edits []action
	for _, ref := range e.selectedParagraphs() {
		lo, hi := 0, inlinesSize(ref.p.Inlines)
		if slices.Equal(ref.pos.Path, a.Path) {
			lo = a.Offset
		}
		if slices.Equal(ref.pos.Path, b.Path) {
			hi = b.Offset
		}
		next := formatInlines(ref.p.Inlines, lo, hi, format)
		edits = append(edits, e.setParagraph(ref.pos, ref.p, ref.p.Props, next))
	}
	e.apply(edits, e.Selection, timeZero)
}

func formatInlines(inlines []docx.Inline, lo, hi int, format func(*docx.RunProps)) []docx.Inline {
	next := make([]docx.Inline, 0, len(inlines))
	offset := 0
	for _, item := range inlines {
		n := inlineSize(item)
		a, b := max(lo-offset, 0), min(hi-offset, n)
		offset += n
		if a >= b {
			next = append(next, item)
			continue
		}
		switch v := item.(type) {
		case *docx.Run:
			if a > 0 {
				next = append(next, docx.RunSlice(v, 0, a, true))
			}
			r := docx.RunSlice(v, a, b, a == 0)
			props := r.Props
			format(&props)
			r.SetProps(props)
			next = append(next, r)
			if b < n {
				next = append(next, docx.RunSlice(v, b, n, false))
			}
		case *docx.Ins:
			cp := *v
			cp.Inlines = formatInlines(v.Inlines, a, b, format)
			next = append(next, &cp)
		case *docx.Hyperlink:
			cp := *v
			cp.Inlines = formatInlines(v.Inlines, a, b, format)
			next = append(next, &cp)
		default:
			next = append(next, item)
		}
	}
	return next
}

func BuiltinParagraphStyle(styleID string) docx.Style {
	s := docx.Style{ID: styleID, Name: styleID, Kind: "paragraph", BasedOn: "Normal", Next: "Normal"}
	if styleID == "Normal" {
		s.BasedOn = ""
		s.Run.SizeHalfPt = 22
	} else if n, ok := strings.CutPrefix(styleID, "Heading"); ok && len(n) == 1 && n[0] >= '1' && n[0] <= '9' {
		level := int(n[0] - '1')
		s.Name = fmt.Sprintf("heading %d", level+1)
		s.Run.Bold, s.Run.SizeHalfPt = true, max(22, 36-level*4)
		s.Paragraph.OutlineSet, s.Paragraph.OutlineLevel = true, level
		s.Paragraph.KeepNext = true
		s.Paragraph.SpacingBeforeTwips, s.Paragraph.SpacingAfterTwips = 240, 100
	} else if styleID == "Quote" {
		s.Run.Color, s.Run.Italic = "4e5969", true
		s.Paragraph.IndentLeftTwips = 280
	}
	return s
}

func (e *Editor) ApplyStyle(styleID string) {
	if e.Document.Settings.ReadOnly {
		return
	}
	e.Document.EnsureStyle(BuiltinParagraphStyle(styleID))
	var edits []action
	for _, ref := range e.selectedParagraphs() {
		props := ref.p.Props
		props.StyleID, props.OutlineSet, props.OutlineLevel = styleID, false, -1
		next := formatInlines(ref.p.Inlines, 0, inlinesSize(ref.p.Inlines), func(p *docx.RunProps) {
			p.StyleID, p.SizeHalfPt, p.Bold, p.Italic = "", 0, false, false
			p.BoldOff, p.ItalicOff = false, false
		})
		edits = append(edits, e.setParagraph(ref.pos, ref.p, props, next))
	}
	e.pendingStyle = nil
	e.apply(edits, e.Selection, timeZero)
}

func (e *Editor) EditParagraphStyle(style docx.Style) {
	var old *docx.Style
	if e.Document.Styles != nil {
		if value, found := e.Document.Styles.ByID[style.ID]; found {
			old = &value
		}
	}
	e.apply([]action{{changed: []int{0}, apply: func(undo bool) {
		if undo {
			e.Document.SetStyle(style.ID, old)
		} else {
			e.Document.SetStyle(style.ID, &style)
		}
	}}}, e.Selection, timeZero)
}

type IndentHandle int

const (
	LeftIndent IndentHandle = iota
	FirstIndent
	RightIndent
)

func (e *Editor) SetRulerIndent(handle IndentHandle, points float64) {
	value := int(math.Round(points * 20))
	e.FormatParagraphs(func(p *docx.ParaProps) {
		switch handle {
		case LeftIndent:
			p.IndentLeftTwips = max(0, value)
		case RightIndent:
			p.IndentRightTwips = max(0, value)
		case FirstIndent:
			p.IndentFirstTwips = value
		}
	})
}

type painterState struct {
	font      docx.RunProps
	paragraph docx.ParaProps
	sticky    bool
}

func (e *Editor) StartPainter(sticky bool) {
	e.painter = &painterState{e.CurrentFont(), e.CurrentParagraph(), sticky}
}

func (e *Editor) PainterActive() bool { return e.painter != nil }
func (e *Editor) CancelPainter()      { e.painter = nil }

func (e *Editor) ApplyPainter() bool {
	p := e.painter
	if p == nil {
		return false
	}
	var edits []action
	a, b := e.Selection.Ordered()
	for _, ref := range e.selectedParagraphs() {
		lo, hi := 0, inlinesSize(ref.p.Inlines)
		if !e.Selection.Empty() {
			if slices.Equal(ref.pos.Path, a.Path) {
				lo = a.Offset
			}
			if slices.Equal(ref.pos.Path, b.Path) {
				hi = b.Offset
			}
		}
		runs := formatInlines(ref.p.Inlines, lo, hi, func(s *docx.RunProps) { *s = p.font })
		edits = append(edits, e.setParagraph(ref.pos, ref.p, p.paragraph, runs))
	}
	e.apply(edits, e.Selection, timeZero)
	if !p.sticky {
		e.CancelPainter()
	}
	return true
}

func (e *Editor) SetList(format, pattern string) {
	id := e.listNumbering(format, pattern)
	e.FormatParagraphs(func(p *docx.ParaProps) { p.NumID, p.NumLevel = id, 0 })
}

func (e *Editor) listNumbering(format, pattern string) int {
	id := 0
	if format != "" {
		levels := make([]docx.NumberLevel, 9)
		for i := range levels {
			text := strings.ReplaceAll(pattern, "%1", fmt.Sprintf("%%%d", i+1))
			levels[i] = docx.NumberLevel{Start: 1, Format: format, Text: text,
				Paragraph: docx.ParaProps{IndentLeftTwips: 720 + 360*i, IndentFirstTwips: -360, TabStopsTwips: []int{720 + 360*i}}}
		}
		id = e.Document.AddNumbering(levels)
	}
	return id
}

type WordStats struct {
	Words, CJK, Western, Paragraphs int
	Characters, NonSpace            int
}

func (e *Editor) WordCount() WordStats {
	var count WordStats
	for _, ref := range e.paragraphs {
		p := paragraphWordStats(ref.p)
		count.Paragraphs++
		count.Characters += p.Characters
		count.NonSpace += p.NonSpace
		count.CJK += p.CJK
		count.Western += p.Western
	}
	count.Words = count.Western + count.CJK
	return count
}

// StatusWords returns the cached count for status-bar draws.
func (e *Editor) StatusWords() int {
	if !e.statusWordsValid {
		e.statusWords = e.WordCount().Words
		e.statusWordsValid = true
	}
	return e.statusWords
}

func paragraphWordStats(p *docx.Paragraph) WordStats {
	text := visible(p)
	count := WordStats{Characters: len(text)}
	latin := false
	for _, r := range text {
		if !unicode.IsSpace(r) {
			count.NonSpace++
		}
		word := r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
		if r >= '一' && r <= '鿿' {
			count.CJK++
		}
		if word && !latin {
			count.Western++
		}
		latin = word
	}
	count.Words = count.Western + count.CJK
	return count
}

func (e *Editor) SetPageBackground(color string) {
	before := e.Document.PageBackground
	if before == color {
		return
	}
	e.apply([]action{{apply: func(undo bool) {
		if undo {
			e.Document.SetPageBackground(before)
		} else {
			e.Document.SetPageBackground(color)
		}
	}}}, e.Selection, timeZero)
}

func (e *Editor) SetWatermark(block int, value docx.Watermark) error {
	if e.Document.Settings.ReadOnly {
		return i18n.Error("docview.editingIsRestrictedInThisDocument")
	}
	if err := e.Document.SetWatermark(block, value); err != nil {
		return err
	}
	e.nextVersion++
	e.version = e.nextVersion
	e.refresh(nil, e.Selection)
	return nil
}
