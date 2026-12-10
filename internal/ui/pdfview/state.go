package pdfview

import (
	"slices"
	"sort"

	"onepage-office/internal/core/pdf/engine"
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
	SideTab              int
	PageSelection        map[int]bool
	SelectedAnnot        string
	FindOpen             bool
	Query                string
	Hits                 []engine.Hit
	Hit                  int
	Selection            TextSelection
	JumpPage             int
	JumpOffset           float64
	JumpLeft             float64
	JumpHorizontal       bool
	JumpCenter, HasJump  bool
	Tool                 string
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

func (v *View) LoadFirstPage() error {
	return v.Session.WithDoc(func(doc engine.Doc) error {
		v.Sizes = make([][2]float64, doc.PageCount())
		v.Rotations = make([]int, len(v.Sizes))
		w, h := doc.PageSize(0)
		for i := range v.Sizes {
			v.Sizes[i] = [2]float64{w, h}
		}
		v.Rotations[0] = doc.PageRotation(0)
		v.Metadata, v.Outline = doc.Metadata(), doc.Outline()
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

type TextSelection struct {
	Page  int
	Rects []engine.Rect
	Text  string
}

func (v *View) SelectPage(page int, multi, extend bool) {
	if !multi && !extend {
		v.PageSelection = nil
		v.Jump(page, 0, false)
		return
	}
	if v.PageSelection == nil {
		v.PageSelection = make(map[int]bool)
	}
	if extend {
		for i := min(page, v.Current); i <= max(page, v.Current); i++ {
			v.PageSelection[i] = true
		}
	} else if v.PageSelection[page] {
		delete(v.PageSelection, page)
	} else {
		v.PageSelection[page] = true
	}
}

func (v *View) SelectedPages() []int {
	if len(v.PageSelection) == 0 {
		return []int{v.Current + 1}
	}
	pages := make([]int, 0, len(v.PageSelection))
	for page := range v.PageSelection {
		pages = append(pages, page+1)
	}
	slices.Sort(pages)
	return pages
}

func (v *View) Jump(page int, offset float64, center bool) {
	if page >= 0 && page < len(v.Sizes) {
		v.Current, v.JumpPage = page, page
		v.JumpOffset, v.JumpCenter, v.HasJump = offset, center, true
		v.JumpHorizontal = false
	}
}

func (v *View) JumpToBookmark(item engine.OutlineItem) {
	if item.Page < 0 || item.Page >= len(v.Sizes) {
		return
	}
	v.Jump(item.Page, item.Y, false)
	v.JumpLeft, v.JumpHorizontal = item.X, true
}

func (v *View) JumpX() float32 {
	if !v.JumpHorizontal {
		return v.ScrollX
	}
	page := v.Layout.Pages[v.JumpPage]
	x := page.X + float32(v.JumpLeft/page.pointWidth)*page.W
	return max(0, min(x, v.Layout.Width-v.ViewportW))
}

func (v *View) JumpY() float32 {
	page := v.Layout.Pages[v.JumpPage]
	y := page.Y + float32(v.JumpOffset/page.pointHeight)*page.H
	if v.JumpCenter {
		y -= v.ViewportH / 2
	} else if v.JumpPage == 0 && v.JumpOffset == 0 {
		y = 0
	}
	return max(0, min(y, v.Layout.Height-v.ViewportH))
}

func (v *View) StepHit(delta int) {
	if n := len(v.Hits); n > 0 {
		v.Hit = (v.Hit + delta + n) % n
		hit := v.Hits[v.Hit]
		if len(hit.Rects) > 0 {
			v.Jump(hit.Page, hit.Rects[0].Min.Y, true)
		} else {
			v.Jump(hit.Page, 0, false)
		}
	}
}

func (v *View) SelectText(page int, text engine.PageText, start, end engine.Point) {
	first, last := text.RangeAt(start, end)
	v.Selection = TextSelection{Page: page, Rects: text.Rects(first, last), Text: string(text.Runes[first:last])}
}
