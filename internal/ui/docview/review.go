package docview

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
)

func (e *Editor) SetTrackChanges(value bool) {
	before := e.Document.Settings.TrackChanges
	if before == value {
		return
	}
	e.apply([]action{{apply: func(undo bool) {
		if undo {
			e.Document.SetTrackChanges(before)
		} else {
			e.Document.SetTrackChanges(value)
		}
	}}}, e.Selection, timeZero)
}

func (e *Editor) trackedReplace(a, b Pos, value string, typedAt time.Time) {
	first, last := e.positionIndex(a), e.positionIndex(b)
	if first >= len(e.paragraphs) || last >= len(e.paragraphs) {
		return
	}
	canMerge := len(a.Path) == 1 && len(b.Path) == 1 && first != last && e.allBodyParagraphs(a.Path[0], b.Path[0])
	var deletion, insertion *docx.Revision
	if Compare(a, b) < 0 {
		r := e.Document.NewRevision(docx.RevisionDelete)
		deletion = &r
	}
	if value != "" {
		r := e.Document.NewRevision(docx.RevisionInsert)
		insertion = &r
	}
	var actions []action
	for i := first; i <= last; i++ {
		ref := e.paragraphs[i]
		start, end, text := 0, inlinesSize(ref.p.Inlines), ""
		var ins *docx.Revision
		if i == first {
			start, text, ins = a.Offset, value, insertion
		}
		if i == last {
			end = b.Offset
		}
		out := trackInlines(ref.p.Inlines, start, end, text, e.pendingStyle, deletion, ins)
		actions = append(actions, e.setParagraph(ref.pos, ref.p, ref.p.Props, out))
		if i < last && canMerge {
			prev := ref.p.EndDeletion
			p := ref.p
			actions = append(actions, action{changed: []int{ref.pos.Path[0]}, apply: func(undo bool) {
				if undo {
					e.Document.SetParagraphEndDeletion(p, prev)
				} else {
					e.Document.SetParagraphEndDeletion(p, deletion)
				}
			}})
		}
	}
	pos := Pos{a.Path, a.Offset + utf8.RuneCountInString(value)}
	e.apply(actions, Selection{pos, pos}, typedAt)
}

func trackInlines(inlines []docx.Inline, start, end int, text string, font *docx.RunProps, del, ins *docx.Revision) []docx.Inline {
	head, rest := splitInlines(inlines, start)
	deleted, tail := splitInlines(rest, end-start)
	var pending []docx.Inline
	flush := func() {
		if len(pending) > 0 {
			head = append(head, &docx.Del{ID: del.ID, Author: del.Author, Date: del.Date, Inlines: pending})
			pending = nil
		}
	}
	for _, item := range deleted {
		if del == nil || inlineSize(item) == 0 {
			flush()
			head = append(head, item)
		} else {
			pending = append(pending, item)
		}
	}
	flush()
	if ins != nil {
		props := styleAt(inlines, start)
		if font != nil {
			props = *font
		}
		head = append(head, &docx.Ins{ID: ins.ID, Author: ins.Author, Date: ins.Date, Inlines: []docx.Inline{&docx.Run{Text: text, Props: props}}})
	}
	return append(head, tail...)
}

func (e *Editor) documentReview(edit func()) action {
	restoreBefore := e.Document.ReviewSnapshot()
	var restoreAfter func()
	return action{changed: []int{0}, apply: func(undo bool) {
		switch {
		case undo:
			restoreBefore()
		case restoreAfter != nil:
			restoreAfter()
		default:
			edit()
			restoreAfter = e.Document.ReviewSnapshot()
		}
	}}
}

func (e *Editor) ResolveRevision(id int, all, accept bool) {
	d := e.Document
	e.apply([]action{e.documentReview(func() {
		switch {
		case all && accept:
			d.AcceptAll()
		case all:
			d.RejectAll()
		case accept:
			d.Accept(id)
		default:
			d.Reject(id)
		}
	})}, e.Selection, timeZero)
}

func (e *Editor) ResolveMatchingRevisions(accept bool, match func(docx.Revision) bool) {
	changes := slices.DeleteFunc(e.Document.Revisions(), func(revision docx.Revision) bool { return !match(revision) })
	if len(changes) == 0 {
		return
	}
	e.apply([]action{e.documentReview(func() {
		for _, change := range changes {
			if accept {
				e.Document.Accept(change.ID)
			} else {
				e.Document.Reject(change.ID)
			}
		}
	})}, e.Selection, timeZero)
}

func (e *Editor) RevisionLocation(id int) (Selection, bool) {
	for _, ref := range e.paragraphs {
		if a, b, ok := revisionRange(ref.p.Inlines, id); ok {
			return Selection{Pos{ref.pos.Path, a}, Pos{ref.pos.Path, b}}, true
		}
		if ref.p.EndDeletion != nil && ref.p.EndDeletion.ID == id {
			at := Pos{ref.pos.Path, inlinesSize(ref.p.Inlines)}
			return Selection{at, at}, true
		}
	}
	return Selection{}, false
}

func revisionRange(inlines []docx.Inline, id int) (int, int, bool) {
	offset := 0
	for _, in := range inlines {
		size := inlineSize(in)
		switch v := in.(type) {
		case *docx.Ins:
			if v.ID == id {
				return offset, offset + size, true
			}
			if a, b, ok := revisionRange(v.Inlines, id); ok {
				return offset + a, offset + b, true
			}
		case *docx.Del:
			if v.ID == id {
				return offset, offset, true
			}
		case *docx.Hyperlink:
			if a, b, ok := revisionRange(v.Inlines, id); ok {
				return offset + a, offset + b, true
			}
		}
		offset += size
	}
	return 0, 0, false
}

func commentParts(inlines []docx.Inline, start, end int) ([]docx.Inline, int, int) {
	head, tail := splitInlines(inlines, start)
	middle, tail := splitInlines(tail, end-start)
	total := func(in []docx.Inline) int {
		n := 0
		for _, it := range in {
			if _, ok := it.(*docx.CommentRange); !ok {
				n++
			}
		}
		return n
	}
	return append(append(head, middle...), tail...), total(head), total(head) + total(middle)
}

func (e *Editor) AddComment(author, text string) int {
	if strings.TrimSpace(text) == "" {
		return -1
	}
	a, b := e.Selection.Ordered()
	p, q := e.Paragraph(a), e.Paragraph(b)
	if p == nil || q == nil || len(a.Path) != 1 || len(b.Path) != 1 {
		return -1
	}
	id := -1
	e.apply([]action{e.documentReview(func() {
		first, lo, hi := commentParts(p.Inlines, a.Offset, b.Offset)
		if p != q {
			first, lo, _ = commentParts(p.Inlines, a.Offset, a.Offset)
			second, _, end := commentParts(q.Inlines, 0, b.Offset)
			e.Document.EditParagraph(q, q.Props, second)
			hi = end
		}
		e.Document.EditParagraph(p, p.Props, first)
		id = e.Document.AddComment(docx.RangeRef{StartBlock: a.Path[0], StartInline: lo, EndBlock: b.Path[0], EndInline: hi}, author, text)
	})}, e.Selection, timeZero)
	return id
}

func (e *Editor) CommentLocation(id int) (Selection, bool) {
	var a, b Pos
	for _, ref := range e.paragraphs {
		offset := 0
		for _, in := range ref.p.Inlines {
			if mark, ok := in.(*docx.CommentRange); ok && mark.ID == id {
				switch mark.Kind {
				case "start":
					a = Pos{ref.pos.Path, offset}
				case "end":
					b = Pos{ref.pos.Path, offset}
				}
			}
			offset += inlineSize(in)
		}
	}
	if len(a.Path) == 0 || len(b.Path) == 0 {
		return Selection{}, false
	}
	return Selection{a, b}, true
}

func (e *Editor) DeleteComment(id int) {
	e.apply([]action{e.documentReview(func() { e.Document.DeleteComment(id) })}, e.Selection, timeZero)
}

func (e *Editor) EditComment(id int, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	e.apply([]action{e.documentReview(func() { e.Document.UpdateComment(id, text) })}, e.Selection, timeZero)
}

func (e *Editor) SelectMatch(selection Selection) {
	e.SetCaret(selection.Anchor, false)
	e.SetCaret(selection.Focus, true)
}

func (e *Editor) ReplaceMatch(match Selection, text string) {
	e.SelectMatch(match)
	e.replaceText(text, timeZero)
}

func reverseMatches(matches []Selection) []Selection {
	out := slices.Clone(matches)
	slices.Reverse(out)
	return out
}

func (e *Editor) ReplyToComment(id int, text string) {
	e.apply([]action{e.documentReview(func() { e.Document.ReplyToComment(id, i18n.T("docview.me"), text) })}, e.Selection, timeZero)
}

func (e *Editor) ResolveComment(id int, resolved bool) {
	e.apply([]action{e.documentReview(func() { e.Document.ResolveComment(id, resolved) })}, e.Selection, timeZero)
}
