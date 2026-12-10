package shell

import (
	"slices"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/slideview"
)

type pptHistoryEntry struct {
	slide   *pptx.Slide
	local   *slideview.View
	restore func()
	reverse func()
}

func (v *pptDocument) record(entry pptHistoryEntry) {
	v.undo = append(v.undo, entry)
	if len(v.undo) > 80 {
		v.undo = slices.Delete(v.undo, 0, 1)
	}
	v.redo = nil
}

func (v *pptDocument) deckState() func() {
	order := slices.Clone(v.p.Slides)
	index := v.index
	selected := slices.Clone(v.selected)
	width, height := v.p.SlideWEMU, v.p.SlideHEMU
	theme := v.p.Theme
	themes := make([]*dml.Theme, len(v.p.Masters))
	for i, master := range v.p.Masters {
		themes[i] = master.Theme
	}
	states := make([]func(), 0, len(order))
	for _, slide := range order {
		states = append(states, v.viewFor(slide).SaveState())
	}
	return func() {
		v.p.SetSlideOrder(order)
		v.p.SlideWEMU, v.p.SlideHEMU = width, height
		v.p.SetTheme(theme)
		for i, master := range v.p.Masters {
			master.Theme = themes[i]
		}
		for _, restore := range states {
			restore()
		}
		v.index, v.selected = index, slices.Clone(selected)
		clear(v.images)
		clear(v.thumbs)
		for _, slide := range order {
			v.versions[slide]++
		}
	}
}

func (v *pptDocument) recordDeck() {
	v.record(pptHistoryEntry{restore: v.deckState()})
}

func (v *pptDocument) travel(redo bool) bool {
	from, to := &v.undo, &v.redo
	if redo {
		from, to = to, from
	}
	n := len(*from)
	if n == 0 {
		return false
	}
	entry := (*from)[n-1]
	*from = slices.Delete(*from, n-1, n)
	v.edit = nil
	other := entry
	if entry.restore != nil {
		if entry.reverse != nil {
			other.restore, other.reverse = entry.reverse, entry.restore
		} else {
			other.restore = v.deckState()
		}
		entry.restore()
	} else {
		index := slices.Index(v.p.Slides, entry.slide)
		if index < 0 {
			return false
		}
		v.goTo(index, false)
		if redo {
			entry.local.Redo()
		} else {
			entry.local.Undo()
		}
	}
	*to = append(*to, other)
	return true
}
