// Package sheetview holds spreadsheet interaction and viewport geometry.
package sheetview

import (
	"math"
	"sort"

	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/sheet"
)

// Area identifies the part of the grid under a pointer.
type Area uint8

const (
	Outside Area = iota
	Cell
	ColHeader
	RowHeader
	Corner
	FillHandle
	ColResize
	RowResize
)

const (
	defaultColumnWidth = 84 // Prototype DEFW.
	defaultRowHeight   = 25 // Prototype DEFH.
	rowHeaderWidth     = 42 // Column width used by renderSheet for row numbers.
	maxDigitWidth      = 9  // Edge canvas, prototype 11 pt font stack, rounded from 9.089 px.
	columnPadding      = 5  // Excel character-width conversion.
	resizeSlop         = 3  // Prototype .cr and .rz have a six-pixel hit area.
	handleSize         = 8  // Prototype .fh.
)

// View stores the first scrolling axis indices and their cropped pixel offsets.
type View struct {
	ScrollRow, ScrollCol        int
	OffsetX, OffsetY            float32
	Zoom                        int
	FrozenRows, FrozenCols      int
	HideHeaders                 bool
	OutlineWidth, OutlineHeight float32

	rows, cols []Track
	merges     []sheet.Range
}

// Track is one visible row or column in logical pixels. Start and End are
// clipped to the track's pane. Origin and Size describe its full extent.
type Track struct {
	Index        int
	Start, End   float32
	Origin, Size float32
	Frozen       bool
}

// Grid represents a viewport relative to its upper-left corner.
type Grid struct {
	Viewport                    geom.Size
	HeaderWidth, HeaderHeight   float32
	OutlineWidth, OutlineHeight float32
	FrozenX, FrozenY            float32

	rows, cols       []Track
	merges           []sheet.Range
	fill             geom.Rect
	fillRow, fillCol int
}

// Layout returns the initial viewport at the workbook's frozen position.
func Layout(s *sheet.Sheet, viewport geom.Size, zoom int) Grid {
	var v View
	return v.Layout(s, viewport, zoom)
}

// Layout updates the viewport and reuses its backing storage on subsequent
// frames. The returned tracks and merges are valid until the next layout.
func (v *View) Layout(s *sheet.Sheet, viewport geom.Size, zoom int) Grid {
	v.Zoom = max(50, min(200, zoom))
	v.FrozenRows, v.FrozenCols = s.Freeze()
	scale := float32(v.Zoom) / 100
	g := Grid{Viewport: viewport}
	g.OutlineWidth, g.OutlineHeight = v.OutlineWidth, v.OutlineHeight
	if !v.HideHeaders {
		g.HeaderWidth, g.HeaderHeight = rowHeaderWidth*scale, defaultRowHeight*scale
	}
	g.HeaderWidth += g.OutlineWidth
	g.HeaderHeight += g.OutlineHeight
	v.rows, g.FrozenY = layTracks(v.rows[:0], s, true, v.FrozenRows, v.ScrollRow, v.OffsetY, g.HeaderHeight, viewport.H, scale)
	v.cols, g.FrozenX = layTracks(v.cols[:0], s, false, v.FrozenCols, v.ScrollCol, v.OffsetX, g.HeaderWidth, viewport.W, scale)
	v.merges = s.AppendMerges(v.merges[:0])
	g.rows, g.cols, g.merges = v.rows, v.cols, v.merges
	return g
}

// RowPixels and ColPixels convert dimensions to pixels at 100% zoom.
func RowPixels(s *sheet.Sheet, row int) float32 {
	if height, ok := s.StoredRowHeight(row); ok {
		return float32(height * 4 / 3)
	}
	return defaultRowHeight
}

func ColPixels(s *sheet.Sheet, col int) float32 {
	if width, ok := s.StoredColWidth(col); ok {
		if width <= 0 {
			return 0
		}
		return float32(math.Round(width*maxDigitWidth + columnPadding))
	}
	return defaultColumnWidth
}

func trackSize(s *sheet.Sheet, isRow bool, index int) float32 {
	if isRow {
		if s.RowVisible(index) {
			return RowPixels(s, index)
		}
	} else if !s.Hidden(false, index) {
		return ColPixels(s, index)
	}
	return 0
}

func layTracks(dst []Track, s *sheet.Sheet, isRow bool, frozen, first int, offset, header, limit, scale float32) ([]Track, float32) {
	count := sheet.MaxCols
	if isRow {
		count = sheet.MaxRows
	}
	frozen = min(frozen, count)
	pos := header
	for i := 0; i < frozen && pos < limit; i++ {
		size := trackSize(s, isRow, i) * scale
		if size > 0 {
			dst = append(dst, Track{Index: i, Start: pos, End: min(limit, pos+size), Origin: pos, Size: size, Frozen: true})
			pos += size
		}
	}
	split := min(pos, limit)
	pos -= max(0, offset)
	for i := max(first, frozen); i < count && pos < limit && split < limit; i++ {
		size := trackSize(s, isRow, i) * scale
		if size > 0 {
			if pos+size > split {
				dst = append(dst, Track{Index: i, Start: max(pos, split), End: min(limit, pos+size), Origin: pos, Size: size})
			}
			pos += size
		}
	}
	return dst, split
}

// Rows and Cols return the visible tracks in display order.
func (g Grid) Rows() []Track         { return g.rows }
func (g Grid) Cols() []Track         { return g.cols }
func (g Grid) Merges() []sheet.Range { return g.merges }

// ScrollBy pans within the unfrozen pane. Offsets are in current zoom pixels.
func (v *View) ScrollBy(s *sheet.Sheet, dx, dy float32) {
	scale := float32(v.Zoom) / 100
	v.ScrollRow, v.OffsetY = pan(s, true, v.ScrollRow, v.FrozenRows, sheet.MaxRows, v.OffsetY, dy, scale)
	v.ScrollCol, v.OffsetX = pan(s, false, v.ScrollCol, v.FrozenCols, sheet.MaxCols, v.OffsetX, dx, scale)
}

func pan(s *sheet.Sheet, row bool, index, first, end int, offset, delta, scale float32) (int, float32) {
	if delta == 0 || scale <= 0 || first >= end {
		return index, offset
	}
	index = max(index, first)
	offset += delta
	for index > first && offset < 0 {
		index--
		offset += trackSize(s, row, index) * scale
	}
	offset = max(0, offset)
	for index < end-1 {
		size := trackSize(s, row, index) * scale
		if size > offset {
			return index, offset
		}
		index++
		offset -= size
	}
	return index, 0
}

// MergeAt finds the merged range covering the given cell.
func (g Grid) MergeAt(r, c int) (sheet.Range, bool) {
	for _, m := range g.merges {
		top, left, bottom, right := m.Limits()
		if r >= top && r <= bottom && c >= left && c <= right {
			return m, true
		}
	}
	return sheet.Range{}, false
}

// RectOf returns the visible rectangle of a cell, including its merge.
func (g Grid) RectOf(r, c int) geom.Rect {
	if m, ok := g.MergeAt(r, c); ok {
		return g.RangeRect(m)
	}
	ref := sheet.Ref{Row: r, Col: c}
	return g.RangeRect(sheet.Range{Start: ref, End: ref})
}

// RangeRect returns the bounding rectangle of the visible tracks in a range.
func (g Grid) RangeRect(rng sheet.Range) geom.Rect {
	top, left, bottom, right := rng.Limits()
	x, w := span(g.cols, left, right)
	y, h := span(g.rows, top, bottom)
	if w == 0 || h == 0 {
		return geom.Rect{}
	}
	return geom.R(x, y, w, h)
}

func span(tracks []Track, first, last int) (pos, size float32) {
	start := sort.Search(len(tracks), func(i int) bool { return tracks[i].Index >= first })
	end := sort.Search(len(tracks), func(i int) bool { return tracks[i].Index > last })
	if start < end {
		pos = tracks[start].Start
		size = tracks[end-1].End - pos
	}
	return pos, size
}

// WithFillHandle adds a handle at the selection's lower-right visible corner
// when the actual end of the selection is on screen.
func (g Grid) WithFillHandle(rng sheet.Range) Grid {
	g.fill = geom.Rect{}
	top, left, bottom, right := rng.Limits()
	r, c := lastTrack(g.rows, top, bottom), lastTrack(g.cols, left, right)
	if r == nil || c == nil || r.Index < bottom || c.Index < right ||
		r.End < r.Origin+r.Size || c.End < c.Origin+c.Size {
		return g
	}
	g.fill = geom.R(c.End-handleSize/2, r.End-handleSize/2, handleSize, handleSize)
	g.fillRow, g.fillCol = r.Index, c.Index
	return g
}

func lastTrack(tracks []Track, first, last int) *Track {
	i := sort.Search(len(tracks), func(i int) bool { return tracks[i].Index > last }) - 1
	if i >= 0 && tracks[i].Index >= first {
		return &tracks[i]
	}
	return nil
}

// HandleRect is empty when the grid has no visible fill handle.
func (g Grid) HandleRect() geom.Rect { return g.fill }

// CellAt returns zero-based coordinates. Header hits return -1 for the
// missing axis. A merge hit returns the visible row and column under p.
func (g Grid) CellAt(p geom.Point) (r, c int, area Area) {
	if !geom.R(0, 0, g.Viewport.W, g.Viewport.H).Contains(p) {
		return -1, -1, Outside
	}
	if g.fill.W > 0 && g.fill.Contains(p) {
		return g.fillRow, g.fillCol, FillHandle
	}
	switch {
	case p.X < g.HeaderWidth && p.Y < g.HeaderHeight:
		return -1, -1, Corner
	case p.Y < g.HeaderHeight:
		return axisHit(g.cols, p.X, ColHeader, ColResize, false)
	case p.X < g.HeaderWidth:
		return axisHit(g.rows, p.Y, RowHeader, RowResize, true)
	default:
		r, c := at(g.rows, p.Y), at(g.cols, p.X)
		if r < len(g.rows) && c < len(g.cols) {
			return g.rows[r].Index, g.cols[c].Index, Cell
		}
		return -1, -1, Outside
	}
}

func at(tracks []Track, pos float32) int {
	return sort.Search(len(tracks), func(i int) bool { return tracks[i].End > pos })
}

func axisHit(tracks []Track, pos float32, header, resize Area, row bool) (int, int, Area) {
	i := at(tracks, pos)
	area := header
	if i > 0 && nearEdge(tracks[i-1], pos) {
		i--
		area = resize
	} else if i < len(tracks) && nearEdge(tracks[i], pos) {
		area = resize
	}
	if i == len(tracks) {
		return -1, -1, Outside
	}
	if row {
		return tracks[i].Index, -1, area
	}
	return -1, tracks[i].Index, area
}

func nearEdge(t Track, pos float32) bool {
	end := t.Origin + t.Size
	return end == t.End && pos >= end-resizeSlop && pos < end+resizeSlop
}

// ScrollTo puts track index first in the unfrozen pane of one axis.
func (v *View) ScrollTo(row bool, index int) {
	if row {
		v.ScrollRow, v.OffsetY = max(v.FrozenRows, min(sheet.MaxRows-1, index)), 0
		return
	}
	v.ScrollCol, v.OffsetX = max(v.FrozenCols, min(sheet.MaxCols-1, index)), 0
}

// Scrolled returns how many unfrozen tracks of one axis the grid shows,
// counting partly visible ones.
func (g Grid) Scrolled(row bool) int {
	tracks := g.cols
	if row {
		tracks = g.rows
	}
	n := 0
	for _, t := range tracks {
		if !t.Frozen {
			n++
		}
	}
	return n
}
