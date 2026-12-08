package pdfview

import (
	"sort"

	"gooffice/internal/pdf/engine"
)

type View struct {
	Session              *Session
	Sizes                [][2]float64
	Rotations            []int
	Metadata             engine.Metadata
	Outline              []engine.OutlineItem
	Layout               Layout
	ScrollX, ScrollY     float32
	ViewportW, ViewportH float32
	Current              int
	Dual, Reading        bool
	HideAnnots           bool
	Zoom                 int
	Revision             int
	layoutDual           bool
}

func (v *View) LoadPages() error {
	return v.Session.WithDoc(func(doc engine.Doc) error {
		v.Sizes = make([][2]float64, doc.PageCount())
		v.Rotations = make([]int, len(v.Sizes))
		for i := range v.Sizes {
			v.Sizes[i][0], v.Sizes[i][1] = doc.PageSize(i)
			v.Rotations[i] = doc.PageRotation(i)
		}
		v.Metadata, v.Outline = doc.Metadata(), doc.Outline()
		v.Zoom = 0 // Recompute page placement on the next frame.
		return nil
	})
}

func (v *View) Place(width, height float32, zoom int, dual bool) {
	if v.Zoom != zoom || v.ViewportW != width || v.layoutDual != dual {
		v.Layout = Compute(v.Sizes, v.Rotations, zoom, dual, width)
		v.Zoom, v.layoutDual = zoom, dual
	}
	v.ViewportW, v.ViewportH = width, height
}

func (v *View) SetScroll(x, y float32) {
	v.ScrollX, v.ScrollY = x, y
	v.Current = max(0, sort.Search(len(v.Layout.Pages), func(i int) bool {
		return v.Layout.Pages[i].Y >= y+.4*v.ViewportH
	})-1)
	for v.Current > 0 && v.Layout.Pages[v.Current-1].Y == v.Layout.Pages[v.Current].Y {
		v.Current--
	}
}
