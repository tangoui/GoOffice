package layout

import (
	"cmp"
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/docx"
)

// TableEdge is a resolved border segment in table-local points.
type TableEdge struct {
	X1, Y1, X2, Y2 float64
	Border         docx.Border
	Guide          bool
}

type borderLine struct {
	horizontal bool
	position   float64
}

type borderSide struct {
	start, end float64
	border     docx.Border
	specified  bool
}

func tableEdges(t measuredTable, columns []float64, borders map[string]docx.Border) []TableEdge {
	lines := map[borderLine][2][]borderSide{}
	add := func(line borderLine, side int, start, end float64, b docx.Border, specified bool) {
		sides := lines[line]
		sides[side] = append(sides[side], borderSide{start, end, b, specified})
		lines[line] = sides
	}
	for _, cell := range t.cells {
		left, right := columns[cell.Column], columns[cell.Column+cell.ColumnSpan]
		first, last := cell.OriginRow, cell.OriginRow+len(cell.merged)
		top, specified := cell.Cell.Borders["top"]
		add(borderLine{true, t.rows[first].Y}, 0, left, right, top, specified)
		bottom, specified := cell.Cell.Borders["bottom"]
		if last > first {
			if b, ok := cell.merged[len(cell.merged)-1].Borders["bottom"]; ok {
				bottom, specified = b, true
			}
		}
		lastRow := t.rows[last]
		add(borderLine{true, lastRow.Y + lastRow.Height}, 1, left, right, bottom, specified)
		for _, edge := range []struct {
			x           float64
			side        int
			name, alias string
		}{{left, 0, "left", "start"}, {right, 1, "right", "end"}} {
			b, ok := cellBorder(cell.Cell, edge.name, edge.alias)
			row := t.rows[first]
			add(borderLine{false, edge.x}, edge.side, row.Y, row.Y+row.Height, b, ok)
			for i, continuation := range cell.merged {
				border, specified := cellBorder(continuation, edge.name, edge.alias)
				if !specified {
					border, specified = b, ok
				}
				row := t.rows[first+i+1]
				add(borderLine{false, edge.x}, edge.side, row.Y, row.Y+row.Height, border, specified)
			}
		}
	}
	order := make([]borderLine, 0, len(lines))
	for line := range lines {
		order = append(order, line)
	}
	slices.SortFunc(order, func(a, b borderLine) int {
		if a.horizontal != b.horizontal {
			if a.horizontal {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.position, b.position)
	})
	var edges []TableEdge
	for _, line := range order {
		// A merged cell can meet multiple neighbors. Partition the line at
		// each endpoint before resolving the two sides of each segment.
		sides := lines[line]
		var stops []float64
		for _, side := range sides {
			slices.SortFunc(side, func(a, b borderSide) int { return cmp.Compare(a.start, b.start) })
			for _, span := range side {
				stops = append(stops, span.start, span.end)
			}
		}
		slices.Sort(stops)
		stops = slices.Compact(stops)
		var cursor [2]int
		for i, start := range stops[:len(stops)-1] {
			end := stops[i+1]
			var touching [2]borderSide
			var found bool
			for j, side := range sides {
				for cursor[j] < len(side) && side[cursor[j]].end <= start {
					cursor[j]++
				}
				if cursor[j] < len(side) && side[cursor[j]].start <= start {
					touching[j], found = side[cursor[j]], true
				}
			}
			if !found {
				continue
			}
			border := strongerBorder(touching[0].border, touching[1].border)
			specified := touching[0].specified || touching[1].specified
			if !specified {
				border, specified = borders[tableBorderName(line, t.width, t.height())]
			}
			if specified && !visibleBorder(border) {
				continue
			}
			edge := TableEdge{X1: line.position, X2: line.position, Y1: start, Y2: end, Border: border, Guide: !specified}
			if line.horizontal {
				edge.X1, edge.X2, edge.Y1, edge.Y2 = start, end, line.position, line.position
			}
			edges = append(edges, edge)
		}
	}
	return edges
}

func cellBorder(cell *docx.TableCell, side, alias string) (docx.Border, bool) {
	if border, ok := cell.Borders[alias]; ok {
		return border, true
	}
	border, ok := cell.Borders[side]
	return border, ok
}

func tableBorderName(line borderLine, width, height float64) string {
	if line.horizontal {
		switch line.position {
		case 0:
			return "top"
		case height:
			return "bottom"
		default:
			return "insideH"
		}
	}
	switch line.position {
	case 0:
		return "left"
	case width:
		return "right"
	default:
		return "insideV"
	}
}

func visibleBorder(b docx.Border) bool {
	return b.Style != "" && b.Style != "nil" && b.Style != "none"
}

var borderPrecedence = []string{
	"", "single", "thick", "double", "dotted", "dashed", "dotDash", "dotDotDash", "triple",
	"thinThickSmallGap", "thickThinSmallGap", "thinThickThinSmallGap", "thinThickMediumGap",
	"thickThinMediumGap", "thinThickThinMediumGap", "thinThickLargeGap", "thickThinLargeGap",
	"thinThickThinLargeGap", "wave", "doubleWave", "dashSmallGap", "dashDotStroked",
	"threeDEmboss", "threeDEngrave", "outset", "inset",
}

func strongerBorder(a, b docx.Border) docx.Border {
	if !visibleBorder(a) {
		return b
	}
	if !visibleBorder(b) {
		return a
	}
	rankA := max(1, slices.Index(borderPrecedence, a.Style))
	rankB := max(1, slices.Index(borderPrecedence, b.Style))
	weightA, weightB := rankA*max(2, a.SizeEighthPt), rankB*max(2, b.SizeEighthPt)
	if weightA != weightB {
		if weightA > weightB {
			return a
		}
		return b
	}
	if rankA != rankB {
		if rankA > rankB {
			return a
		}
		return b
	}
	if borderBrightness(a.Color) <= borderBrightness(b.Color) {
		return a
	}
	return b
}

func borderBrightness(color string) uint64 {
	rgb, _ := strconv.ParseUint(color, 16, 24)
	r, g, b := rgb>>16, rgb>>8&255, rgb&255
	return (r+b+2*g)<<18 | (b+2*g)<<8 | g
}

func appendTableEdges(out, edges []TableEdge, start, end, dy float64) []TableEdge {
	for _, edge := range edges {
		if edge.Y1 == edge.Y2 {
			if edge.Y1 < start || edge.Y1 > end {
				continue
			}
		} else {
			edge.Y1, edge.Y2 = max(start, edge.Y1), min(end, edge.Y2)
			if edge.Y1 >= edge.Y2 {
				continue
			}
		}
		edge.Y1 += dy - start
		edge.Y2 += dy - start
		out = append(out, edge)
	}
	return out
}
