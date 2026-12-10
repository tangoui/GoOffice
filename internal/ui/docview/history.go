package docview

import (
	"time"

	"onepage-office/internal/core/ooxml/docx"
)

const undoLimit = 80
const typingInterval = 900 * time.Millisecond

var timeZero time.Time

type action struct {
	apply        func(undo bool)
	changed      []int
	bodyTextOnly bool
}

type change struct {
	actions       []action
	before, after Selection
	id, parent    uint64
}

func (e *Editor) apply(actions []action, after Selection, typedAt time.Time) {
	if e.Document.Settings.ReadOnly || len(actions) == 0 {
		return
	}
	before := e.Selection
	localText := len(actions) == 1 && actions[0].bodyTextOnly && len(actions[0].changed) == 1
	cachedCount := e.statusWordsValid && localText
	var oldWords int
	if cachedCount {
		p := e.Document.Body[actions[0].changed[0]].(*docx.Paragraph)
		oldWords = paragraphWordStats(p).Words
	}
	var changed []int
	for _, op := range actions {
		op.apply(false)
		changed = append(changed, op.changed...)
	}
	group := len(e.past) > 0 && len(e.future) == 0 && before.Empty() &&
		!e.groupTime.IsZero() && !typedAt.IsZero() && typedAt.Sub(e.groupTime) >= 0 &&
		typedAt.Sub(e.groupTime) < typingInterval && e.version != e.saved
	e.future = nil
	e.groupTime = typedAt
	e.nextVersion++
	if group {
		last := &e.past[len(e.past)-1]
		last.after, last.id = after, e.nextVersion
		last.actions = append(last.actions, actions...)
	} else {
		e.past = append(e.past, change{actions, before, after, e.nextVersion, e.version})
		if len(e.past) > undoLimit {
			e.past = e.past[1:]
		}
	}
	e.version = e.nextVersion
	e.refreshLayout(changed, after, localText)
	if cachedCount {
		p := e.Document.Body[changed[0]].(*docx.Paragraph)
		e.statusWords += paragraphWordStats(p).Words - oldWords
		e.statusWordsValid = true
	}
}

func (e *Editor) refresh(changed []int, selection Selection) {
	e.refreshLayout(changed, selection, false)
}

func (e *Editor) refreshLayout(changed []int, selection Selection, bodyTextOnly bool) {
	e.statusWordsValid = false
	e.cancelComposition()
	if bodyTextOnly && len(changed) == 1 {
		e.Layout.RelayoutParagraphText(changed[0])
	} else {
		e.paragraphs = e.paragraphs[:0]
		paragraphs(e.Document.Body, nil, &e.paragraphs)
		e.Layout.Relayout(changed)
	}
	e.refreshWeb()
	e.Selection = Selection{e.clamped(selection.Anchor), e.clamped(selection.Focus)}
	e.verticalMove = false
}

func (e *Editor) Dirty() bool { return e.version != e.saved }

func (e *Editor) MarkSaved() {
	e.saved = e.version
	e.groupTime = timeZero
}

func (e *Editor) Undo() bool {
	if e.Document.Settings.ReadOnly || len(e.past) == 0 {
		return false
	}
	last := e.past[len(e.past)-1]
	e.past = e.past[:len(e.past)-1]
	e.future = append(e.future, last)
	e.applyHistory(last, true)
	return true
}

func (e *Editor) Redo() bool {
	if e.Document.Settings.ReadOnly || len(e.future) == 0 {
		return false
	}
	next := e.future[len(e.future)-1]
	e.future = e.future[:len(e.future)-1]
	e.past = append(e.past, next)
	e.applyHistory(next, false)
	return true
}

func (e *Editor) applyHistory(c change, undo bool) {
	var changed []int
	e.groupTime = timeZero
	for i := range c.actions {
		j := i
		if undo {
			j = len(c.actions) - 1 - i
		}
		op := c.actions[j]
		op.apply(undo)
		changed = append(changed, op.changed...)
	}
	if undo {
		e.version = c.parent
		e.refresh(changed, c.before)
	} else {
		e.version = c.id
		e.refresh(changed, c.after)
	}
}

func (e *Editor) SetReadOnly(on bool) bool {
	if !e.Document.SetReadOnly(on) {
		return false
	}
	e.cancelComposition()
	e.past, e.future, e.groupTime = nil, nil, timeZero
	e.nextVersion++
	e.version = e.nextVersion
	return true
}
