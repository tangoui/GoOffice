package docview

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/spelling"
	"onepage-office/internal/ui/layout"
)

type Editor struct {
	Document  *docx.Document
	Layout    *layout.DocLayout
	Selection Selection

	shaper                      layout.Shaper
	options                     layout.Options
	paragraphs                  []paragraphRef
	past, future                []change
	groupTime                   time.Time
	version, saved, nextVersion uint64
	composition                 *composition
	desiredX                    float64
	verticalMove                bool
	pendingStyle                *docx.RunProps
	painter                     *painterState
	web                         *layout.DocLayout
	webWidth                    float64
	statusWords                 int
	statusWordsValid            bool
	spellingCache               map[string][]spelling.Mistake
}

func New(d *docx.Document, sh layout.Shaper, opt layout.Options) *Editor {
	e := &Editor{Document: d, shaper: sh, options: opt}
	paragraphs(d.Body, nil, &e.paragraphs)
	if len(e.paragraphs) == 0 {
		d.InsertParagraph(len(d.Body), &docx.Paragraph{})
		paragraphs(d.Body, nil, &e.paragraphs)
	}
	e.Layout = layout.LayoutDoc(d, sh, opt)
	e.options.OnPage = nil
	e.Selection = Selection{e.paragraphs[0].pos, e.paragraphs[0].pos}
	return e
}

func appendVisible(text []rune, inline []docx.Inline) []rune {
	for _, item := range inline {
		switch v := item.(type) {
		case *docx.Run:
			text = append(text, []rune(v.VisibleText())...)
		case *docx.Equation:
			text = append(text, []rune(v.Text)...)
		case *docx.Ins:
			text = appendVisible(text, v.Inlines)
		case *docx.Hyperlink:
			text = appendVisible(text, v.Inlines)
		case *docx.Field:
			text = appendVisible(text, v.Inlines)
		case *docx.Image, *docx.TextBox, *docx.FootnoteRef:
			text = append(text, '\ufffc')
		}
	}
	return text
}

func visible(p *docx.Paragraph) []rune {
	if p == nil {
		return nil
	}
	return appendVisible(nil, p.Inlines)
}

func (e *Editor) Type(text string, t time.Time) {
	if text == "" {
		return
	}
	if e.composition != nil || !e.Selection.Empty() {
		t = timeZero
	}
	e.cancelComposition()
	e.replaceText(text, t)
}

func (e *Editor) Paste(text string) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	e.replaceText(text, timeZero)
}

// PasteWithFont replaces the selection using the supplied character properties.
func (e *Editor) PasteWithFont(text string, font docx.RunProps) {
	e.pendingStyle = &font
	e.Paste(text)
	e.pendingStyle = nil
}

func (e *Editor) replaceText(text string, t time.Time) {
	a, b := e.Selection.Ordered()
	if strings.ContainsRune(text, '\n') && !t.IsZero() {
		t = timeZero
	}
	if e.Document.Settings.TrackChanges {
		e.trackedReplace(a, b, text, t)
		return
	}
	if !slices.Equal(a.Path, b.Path) {
		e.replaceAcross(a, b, text)
		return
	}
	p := e.Paragraph(a)
	if p == nil {
		return
	}
	next := replaceInlineText(p.Inlines, a.Offset, b.Offset, text, e.pendingStyle, "")
	caret := Pos{a.Path, a.Offset + utf8.RuneCountInString(text)}
	edit := e.setParagraph(a, p, p.Props, next)
	edit.bodyTextOnly = len(a.Path) == 1 && plainTextRuns(p.Inlines) && plainTextRuns(next)
	e.apply([]action{edit}, Selection{caret, caret}, t)
}

func plainTextRuns(inlines []docx.Inline) bool {
	for _, inline := range inlines {
		if _, ok := inline.(*docx.Run); !ok {
			return false
		}
	}
	return true
}

func (e *Editor) Delete(backward bool) {
	if e.Selection.Empty() {
		pos := e.Selection.Focus
		move := Right
		if backward {
			move = Left
		}
		next := e.moveHorizontal(pos, move)
		if Compare(pos, next) == 0 {
			return
		}
		e.Selection.Focus = next
	}
	e.replaceText("", timeZero)
}

func (e *Editor) Enter(soft bool) {
	if soft {
		e.replaceText("\n", timeZero)
		return
	}
	a, b := e.Selection.Ordered()
	p, q := e.Paragraph(a), e.Paragraph(b)
	if p == nil || q == nil {
		return
	}
	left, _ := splitInlines(p.Inlines, a.Offset)
	_, right := splitInlines(q.Inlines, b.Offset)
	second := &docx.Paragraph{Props: p.Props, Inlines: right}
	next := Pos{Path: slices.Clone(a.Path)}
	next.Path[len(next.Path)-1]++
	actionList := []action{e.setParagraph(a, p, p.Props, left)}
	if len(a.Path) == 1 && len(b.Path) == 1 && e.allBodyParagraphs(a.Path[0], b.Path[0]) {
		actionList = append(actionList, e.replaceBlocks(a.Path[0]+1, b.Path[0]+1, []docx.Block{second}))
	} else if slices.Equal(a.Path, b.Path) {
		insertion, ok := e.insertInContainer(a, second)
		if !ok {
			return
		}
		actionList = append(actionList, insertion)
	} else {
		return
	}
	e.apply(actionList, Selection{next, next}, timeZero)
}

func (e *Editor) Tab(reverse bool) {
	a := e.Selection.Focus
	p := e.Paragraph(a)
	if p != nil && p.Props.NumID != 0 {
		props := p.Props
		step := 1
		if reverse {
			step = -1
		}
		props.NumLevel = max(0, min(8, props.NumLevel+step))
		if props.NumLevel != p.Props.NumLevel {
			e.apply([]action{e.setParagraph(a, p, props, p.Inlines)}, e.Selection, timeZero)
		}
		return
	}
	if !reverse {
		e.replaceText("\t", timeZero)
	}
}

func (e *Editor) insertInContainer(pos Pos, b docx.Block) (action, bool) {
	blocks := &e.Document.Body
	path := pos.Path[:len(pos.Path)-1]
	for i := 0; i < len(path); {
		switch owner := (*blocks)[path[i]].(type) {
		case *docx.SDT:
			blocks = &owner.Blocks
			i++
		case *docx.Table:
			blocks = &owner.Rows[path[i+1]].Cells[path[i+2]].Blocks
			i += 3
		default:
			return action{}, false
		}
	}
	before := *blocks
	after := slices.Insert(slices.Clone(before), pos.Path[len(pos.Path)-1]+1, b)
	return action{changed: []int{pos.Path[0]}, apply: func(undo bool) {
		if undo {
			*blocks = before
		} else {
			*blocks = after
		}
	}}, true
}

func (e *Editor) allBodyParagraphs(start, end int) bool {
	for _, b := range e.Document.Body[start : end+1] {
		if _, ok := b.(*docx.Paragraph); !ok {
			return false
		}
	}
	return true
}

func (e *Editor) replaceAcross(a, b Pos, text string) {
	p, q := e.Paragraph(a), e.Paragraph(b)
	if p == nil || q == nil {
		return
	}
	caret := Pos{a.Path, a.Offset + utf8.RuneCountInString(text)}
	var edits []action
	if len(a.Path) == 1 && len(b.Path) == 1 && e.allBodyParagraphs(a.Path[0], b.Path[0]) {
		left, _ := splitInlines(p.Inlines, a.Offset)
		_, right := splitInlines(q.Inlines, b.Offset)
		left = replaceInlineText(left, a.Offset, a.Offset, text, e.pendingStyle, "")
		edits = append(edits, e.setParagraph(a, p, p.Props, append(left, right...)))
		edits = append(edits, e.replaceBlocks(a.Path[0]+1, b.Path[0]+1, nil))
	} else {
		// Keep structural containers intact while clearing selected text.
		for i, j := e.positionIndex(a), e.positionIndex(b); i <= j; i++ {
			ref := e.paragraphs[i]
			from, to := 0, len(visible(ref.p))
			value := ""
			if i == e.positionIndex(a) {
				from, value = a.Offset, text
			}
			if i == j {
				to = b.Offset
			}
			next := replaceInlineText(ref.p.Inlines, from, to, value, e.pendingStyle, "")
			edits = append(edits, e.setParagraph(ref.pos, ref.p, ref.p.Props, next))
		}
	}
	e.apply(edits, Selection{caret, caret}, timeZero)
}

func (e *Editor) setParagraph(pos Pos, p *docx.Paragraph, props docx.ParaProps, inlines []docx.Inline) action {
	oldProps, oldInlines := p.Props, p.Inlines
	d := e.Document
	return action{changed: []int{pos.Path[0]}, apply: func(undo bool) {
		if undo {
			d.EditParagraph(p, oldProps, oldInlines)
		} else {
			d.EditParagraph(p, props, inlines)
		}
	}}
}

func (e *Editor) replaceBlocks(start, end int, blocks []docx.Block) action {
	old := slices.Clone(e.Document.Body[start:end])
	sections := slices.Clone(e.Document.Sections)
	return action{changed: []int{start}, apply: func(undo bool) {
		if undo {
			e.Document.ReplaceBlocks(start, start+len(blocks), old)
			e.Document.Sections = slices.Clone(sections)
		} else {
			e.Document.ReplaceBlocks(start, end, blocks)
		}
	}}
}
