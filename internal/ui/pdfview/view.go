// Package pdfview holds the layout and editing state of a PDF document.
package pdfview

import (
	"math"
	"sort"
)

const (
	pageWidth     = 600.0 // .pg --pw at 100%
	a4WidthPt     = 210.0 * 72 / 25.4
	a4HeightPt    = 297.0 * 72 / 25.4
	pageGap       = 18 // .pages gap
	paddingX      = 20 // .pages inline padding
	paddingTop    = 24
	paddingBottom = 40
)

// ZoomSteps are the PDF zoom menu presets. The zoom slider moves by 10%.
var ZoomSteps = []int{50, 67, 75, 90, 100, 110, 125, 150, 175, 200}

type Layout struct {
	Pages         []PageBox
	Width, Height float32
}

type PageBox struct {
	Index                   int
	X, Y, W, H              float32
	Rotation                int
	pointWidth, pointHeight float64 // The engine reports dimensions in display order.
}

// Compute arranges pages from the engine's display dimensions in reading order.
// The canvas can scroll horizontally when a single page exceeds the viewport.
func Compute(sizes [][2]float64, rotations []int, zoom int, dual bool, viewportW float32) Layout {
	l := Layout{Width: viewportW, Pages: make([]PageBox, len(sizes))}
	if len(sizes) == 0 {
		return l
	}
	scale := pageWidth / a4WidthPt * float64(max(1, zoom)) / 100
	if dual {
		scale *= .6
	}
	for i, size := range sizes {
		if size[0] <= 0 || size[1] <= 0 {
			size = [2]float64{a4WidthPt, a4HeightPt}
		}
		page := PageBox{Index: i, W: float32(size[0] * scale), H: float32(size[1] * scale), pointWidth: size[0], pointHeight: size[1]}
		if i < len(rotations) {
			page.Rotation = (rotations[i]%360 + 360) % 360
		}
		l.Pages[i] = page
		l.Width = max(l.Width, page.W+2*paddingX)
	}
	y := float32(paddingTop)
	for i := 0; i < len(l.Pages); i++ {
		p := &l.Pages[i]
		p.X, p.Y = (l.Width-p.W)/2, y
		h := p.H
		if dual && i+1 < len(l.Pages) {
			next := &l.Pages[i+1]
			if width := p.W + pageGap + next.W; width+2*paddingX <= l.Width {
				p.X = (l.Width - width) / 2
				next.X, next.Y = p.X+p.W+pageGap, y
				h = max(h, next.H)
				i++
			}
		}
		y += h + pageGap
	}
	l.Height = y - pageGap + paddingBottom
	return l
}

func (l Layout) Visible(scrollY, viewportH float32, margin int) []int {
	if viewportH <= 0 {
		return nil
	}
	margin = min(max(margin, 0), len(l.Pages))
	var pages []int
	last := -1
	for i := l.firstPossible(scrollY); i < len(l.Pages); i++ {
		p := l.Pages[i]
		if p.Y >= scrollY+viewportH {
			break
		}
		if p.Y+p.H <= scrollY {
			continue
		}
		for j := max(last+1, i-margin); j <= min(i+margin, len(l.Pages)-1); j++ {
			pages = append(pages, j)
			last = j
		}
	}
	return pages
}

func (l Layout) firstPossible(y float32) int {
	first := sort.Search(len(l.Pages), func(i int) bool { return l.Pages[i].Y >= y })
	return max(0, first-2) // The previous row has at most two pages.
}

// FitWidth follows the prototype's 48 px breathing room and 10% increments.
func FitWidth(viewportW float32) int {
	return fitPercent(float64(viewportW-48) / pageWidth)
}

func FitPage(viewportW, viewportH float32) int {
	return min(FitWidth(viewportW), fitPercent(float64(viewportH-paddingTop-paddingBottom)/(pageWidth*a4HeightPt/a4WidthPt)))
}

func fitPercent(ratio float64) int {
	return min(200, max(50, int(math.Floor(ratio*10))*10))
}
