package pdf

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"onepage-office/internal/core/pdf/engine"
)

type line struct {
	text string
	r    engine.Rect
}

type item struct {
	text    string
	heading int
	rows    [][]string
}

type pageContent struct {
	header, footer string
	items          []item
}

func pageLines(p engine.PageText) []line {
	var lines []line
	start, prev := 0, -1
	var r engine.Rect
	flush := func(end int) {
		if prev < 0 {
			return
		}
		if t := strings.TrimSpace(string(p.Runes[start:end])); t != "" {
			lines = append(lines, line{t, r})
		}
		prev = -1
	}
	for i, ch := range p.Runes {
		if ch == '\n' || ch == '\r' {
			flush(i)
			continue
		}
		if i >= len(p.Boxes) {
			continue
		}
		b := p.Boxes[i]
		if b.Max.X <= b.Min.X || b.Max.Y <= b.Min.Y || unicode.IsSpace(ch) {
			continue
		}
		if prev >= 0 {
			gap := b.Min.X - p.Boxes[prev].Max.X
			height := max(r.Max.Y-r.Min.Y, b.Max.Y-b.Min.Y)
			if gap > max(15, height*1.65) || math.Abs(b.Min.Y-r.Min.Y) > height*.7 || b.Max.X < p.Boxes[prev].Min.X-5 {
				flush(i)
			}
		}
		if prev < 0 {
			start, r = i, b
		} else {
			r.Min.X, r.Max.X = min(r.Min.X, b.Min.X), max(r.Max.X, b.Max.X)
			r.Min.Y, r.Max.Y = min(r.Min.Y, b.Min.Y), max(r.Max.Y, b.Max.Y)
		}
		prev = i
	}
	flush(len(p.Runes))
	return lines
}

func groupRows(lines []line) [][]line {
	slices.SortStableFunc(lines, func(a, b line) int { return cmp.Compare(a.r.Min.Y, b.r.Min.Y) })
	var rows [][]line
	for _, l := range lines {
		if len(rows) == 0 || math.Abs(rows[len(rows)-1][0].r.Min.Y-l.r.Min.Y) > 3.5 {
			rows = append(rows, nil)
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], l)
	}
	for _, r := range rows {
		slices.SortStableFunc(r, func(a, b line) int { return cmp.Compare(a.r.Min.X, b.r.Min.X) })
	}
	return rows
}

func analyzePage(text engine.PageText, width, height float64) pageContent {
	var page pageContent
	var lines []line
	for _, l := range pageLines(text) {
		switch {
		case l.r.Max.Y < height*.04:
			page.header = joinText(page.header, l.text)
		case l.r.Min.Y > height*.94:
			page.footer = joinText(page.footer, l.text)
		default:
			lines = append(lines, l)
		}
	}
	var heights []float64
	for _, l := range lines {
		heights = append(heights, l.r.Max.Y-l.r.Min.Y)
	}
	normal := 10.0
	if len(heights) != 0 {
		slices.Sort(heights)
		normal = heights[len(heights)/2]
	}
	rows := groupRows(lines)
	for i := 0; i < len(rows); {
		j := i + 1
		if tabularRow(rows[i], normal) {
			for j < len(rows) && tabularRow(rows[j], normal) && alignedRows(rows[i], rows[j], normal) &&
				rows[j][0].r.Min.Y-rows[j-1][0].r.Max.Y < 3*normal {
				j++
			}
			if j-i >= 2 {
				var table [][]string
				for _, row := range rows[i:j] {
					var values []string
					for _, l := range row {
						values = append(values, l.text)
					}
					table = append(table, values)
				}
				page.items = append(page.items, item{rows: table})
				i = j
				continue
			}
		}
		if pairedColumns(rows[i], width) {
			for j < len(rows) && pairedColumns(rows[j], width) &&
				rows[j][0].r.Min.Y-rows[j-1][0].r.Max.Y < 4*normal {
				j++
			}
			if j-i >= 2 {
				for column := range 2 {
					var columnLines []line
					for _, row := range rows[i:j] {
						columnLines = append(columnLines, row[column])
					}
					page.items = append(page.items, paragraphs(columnLines, normal)...)
				}
				i = j
				continue
			}
		}
		j = i + 1
		for j < len(rows) && len(rows[j-1]) == 1 && len(rows[j]) == 1 &&
			rows[j][0].r.Min.Y-rows[j-1][0].r.Max.Y < 2*normal {
			j++
		}
		var group []line
		for _, row := range rows[i:j] {
			group = append(group, row...)
		}
		page.items = append(page.items, paragraphs(group, normal)...)
		i = j
	}
	return page
}

func tabularRow(r []line, normal float64) bool {
	if len(r) < 2 || len(r) > 16 {
		return false
	}
	for i, l := range r {
		if len([]rune(l.text)) > 26 || l.r.Max.Y-l.r.Min.Y > 1.4*normal ||
			i > 0 && l.r.Min.X-r[i-1].r.Max.X < normal {
			return false
		}
	}
	return true
}

func alignedRows(a, b []line, size float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if min(math.Abs(a[i].r.Min.X-b[i].r.Min.X), math.Abs(a[i].r.Max.X-b[i].r.Max.X)) > size {
			return false
		}
	}
	return true
}

func pairedColumns(r []line, width float64) bool {
	return len(r) == 2 && r[0].r.Min.X < width*.3 && r[1].r.Min.X > width*.39 &&
		r[1].r.Min.X-r[0].r.Max.X > width*.025
}

func paragraphs(input []line, normal float64) []item {
	var result []item
	previous := line{}
	for _, l := range input {
		ratio := (l.r.Max.Y - l.r.Min.Y) / max(1, normal)
		heading := 0
		switch {
		case ratio > 1.55:
			heading = 1
		case ratio > 1.28:
			heading = 2
		}
		gap := l.r.Min.Y - previous.r.Max.Y
		if len(result) > 0 && heading == 0 && result[len(result)-1].heading == 0 &&
			gap > -normal*.45 && gap < normal*1.2 && math.Abs(l.r.Min.X-previous.r.Min.X) < normal*1.6 &&
			!startsBullet(l.text) {
			result[len(result)-1].text = joinText(result[len(result)-1].text, l.text)
		} else {
			result = append(result, item{text: l.text, heading: heading})
		}
		previous = l
	}
	return result
}

func startsBullet(s string) bool {
	return strings.HasPrefix(s, "•") || strings.HasPrefix(s, "- ") || strings.HasPrefix(s, "– ")
}

func joinText(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	ar, br := []rune(a), []rune(b)
	if unicode.Is(unicode.Han, ar[len(ar)-1]) && unicode.Is(unicode.Han, br[0]) {
		return a + b
	}
	return a + " " + b
}
