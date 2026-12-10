package slideview

import (
	"slices"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

const historyLimit = 80

type snapshot struct {
	shapes     []pptx.Shape
	timing     *pptx.Timing
	transition *pptx.Transition
	notes      string
	background dml.Paint
	layout     *pptx.Layout
	hidden     bool
	selected   []int
	parents    []int
}

func (v *View) capture() snapshot {
	s := snapshot{layout: v.Slide.Layout, hidden: v.Slide.Hidden, shapes: CloneShapes(v.Slide.Shapes), notes: v.Slide.Notes,
		background: v.Slide.Background, selected: slices.Clone(v.Selected), parents: slices.Clone(v.parents)}
	if v.Slide.Timing != nil {
		t := *v.Slide.Timing
		t.Effects = slices.Clone(t.Effects)
		s.timing = &t
	}
	if v.Slide.Transition != nil {
		t := *v.Slide.Transition
		s.transition = &t
	}
	return s
}

func (v *View) restore(s snapshot) {
	v.Slide.Shapes, v.Slide.Timing, v.Slide.Transition = s.shapes, s.timing, s.transition
	v.Slide.Notes, v.Slide.Background = s.notes, s.background
	v.Slide.Layout, v.Slide.Hidden = s.layout, s.hidden
	v.Selected, v.parents = s.selected, s.parents
	v.Slide.Touch()
}

func (v *View) Checkpoint() {
	if v.OnCheckpoint != nil {
		v.OnCheckpoint()
	}
	v.undo = append(v.undo, v.capture())
	if len(v.undo) > historyLimit {
		v.undo = slices.Delete(v.undo, 0, 1)
	}
	v.redo = nil
}

func (v *View) Undo() bool { return v.restoreHistory(&v.undo, &v.redo) }
func (v *View) Redo() bool { return v.restoreHistory(&v.redo, &v.undo) }

func (v *View) restoreHistory(from, to *[]snapshot) bool {
	n := len(*from)
	if n == 0 {
		return false
	}
	*to = append(*to, v.capture())
	s := (*from)[n-1]
	*from = slices.Delete(*from, n-1, n)
	v.restore(s)
	return true
}

func CloneText(original *dml.TextBody) *dml.TextBody {
	if original == nil {
		return nil
	}
	out := *original
	out.Paras = slices.Clone(original.Paras)
	for i := range out.Paras {
		out.Paras[i].Runs = slices.Clone(out.Paras[i].Runs)
	}
	return &out
}

func CloneShapes(shapes []pptx.Shape) []pptx.Shape {
	out := make([]pptx.Shape, 0, len(shapes))
	for _, s := range shapes {
		switch q := s.(type) {
		case *pptx.SpShape:
			p := *q
			p.Text = CloneText(q.Text)
			out = append(out, &p)
		case *pptx.Pic:
			p := *q
			out = append(out, &p)
		case *pptx.Group:
			p := *q
			p.Shapes = CloneShapes(q.Shapes)
			out = append(out, &p)
		case *pptx.GraphicFrame:
			p := *q
			if q.Table != nil {
				t := *q.Table
				t.ColumnWidthsEMU = slices.Clone(t.ColumnWidthsEMU)
				t.Rows = slices.Clone(t.Rows)
				for i := range t.Rows {
					t.Rows[i].Cells = slices.Clone(t.Rows[i].Cells)
					for j := range t.Rows[i].Cells {
						t.Rows[i].Cells[j].Text = CloneText(t.Rows[i].Cells[j].Text)
					}
				}
				p.Table = &t
			}
			out = append(out, &p)
		default:
			out = append(out, s)
		}
	}
	return out
}

// SaveState captures the editable fields so a deck-wide operation can undo them together.
func (v *View) SaveState() func() {
	saved := v.capture()
	return func() {
		copy := saved
		copy.shapes = CloneShapes(saved.shapes)
		copy.selected = slices.Clone(saved.selected)
		copy.parents = slices.Clone(saved.parents)
		if saved.timing != nil {
			t := *saved.timing
			t.Effects = slices.Clone(t.Effects)
			copy.timing = &t
		}
		if saved.transition != nil {
			t := *saved.transition
			copy.transition = &t
		}
		v.restore(copy)
	}
}
