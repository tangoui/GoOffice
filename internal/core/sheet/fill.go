package sheet

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/sheet/formula"
)

type Dir uint8

const (
	Down Dir = iota
	Up
	Right
	Left
)

// FillCopies extends a range by repeating cells and translating relative formulas.
func FillCopies(src [][]Cell, dir Dir, n int) [][]Cell {
	return fillSeries(src, dir, n, func([]Cell) func(int) Value { return nil })
}

// FillSeries returns n new rows or columns in spreadsheet order. The result
// excludes the source rectangle. Date strings accept YYYY-MM-DD or YYYY/M/D.
func FillSeries(src [][]Cell, dir Dir, n int) [][]Cell {
	return fillSeries(src, dir, n, seriesGenerator)
}

// FillSeries also recognizes date serials through the workbook's cell styles.
func (w *Workbook) FillSeries(src [][]Cell, dir Dir, n int) [][]Cell {
	props, _ := w.file.GetWorkbookProps()
	date1904 := props.Date1904 != nil && *props.Date1904
	return fillSeries(src, dir, n, func(line []Cell) func(int) Value {
		dates := make([]time.Time, len(line))
		for i, cell := range line {
			if cell.Formula != "" || cell.Value.Kind != Number || !dateFormat(w.Style(cell.StyleID).NumFmt) {
				return seriesGenerator(line)
			}
			date, err := excelize.ExcelDateToTime(cell.Value.Num, date1904)
			if err != nil {
				return seriesGenerator(line)
			}
			dates[i] = date
		}
		next := dateSeries(dates)
		return func(n int) Value {
			date := next(n)
			epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
			if date1904 {
				epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
			} else if date.Before(time.Date(1900, 3, 1, 0, 0, 0, 0, time.UTC)) {
				epoch = epoch.AddDate(0, 0, 1)
			}
			return Value{Kind: Number, Num: float64(date.Unix()-epoch.Unix()) / 86400}
		}
	})
}

func dateFormat(format string) bool {
	quoted, escaped := false, false
	for _, ch := range strings.ToLower(format) {
		switch {
		case escaped:
			escaped = false
		case ch == '\\':
			escaped = true
		case ch == '"':
			quoted = !quoted
		case !quoted && (ch == 'y' || ch == 'd'):
			return true
		}
	}
	return false
}

func fillSeries(src [][]Cell, dir Dir, n int, generator func([]Cell) func(int) Value) [][]Cell {
	width := matrixWidth(src)
	if len(src) == 0 || width == 0 || n <= 0 || dir > Left {
		return nil
	}
	vertical := dir == Down || dir == Up
	reverse := dir == Up || dir == Left
	lines, length := width, len(src)
	rows, cols := n, width
	if !vertical {
		lines, length = len(src), width
		rows, cols = len(src), n
	}
	out := make([][]Cell, rows)
	for i := range out {
		out[i] = make([]Cell, cols)
	}
	for line := range lines {
		sequence := make([]Cell, length)
		for i := range sequence {
			pos := i
			if reverse {
				pos = length - 1 - i
			}
			if vertical {
				sequence[i] = matrixCell(src, pos, line)
			} else {
				sequence[i] = matrixCell(src, line, pos)
			}
		}
		generate := generator(sequence)
		for i := range n {
			base := i % length
			cell := sequence[base]
			delta := length + i - base
			pos := i
			if reverse {
				delta = -delta
				pos = n - 1 - i
			}
			if cell.Formula != "" {
				dr, dc := delta, 0
				if !vertical {
					dr, dc = 0, delta
				}
				cell.Formula = formula.Translate(cell.Formula, dr, dc)
				cell.Value = Value{}
			} else if generate != nil {
				cell.Value = generate(i + 1)
			}
			if vertical {
				out[pos][line] = cell
			} else {
				out[line][pos] = cell
			}
		}
	}
	return out
}

func matrixWidth(matrix [][]Cell) int {
	width := 0
	for _, row := range matrix {
		width = max(width, len(row))
	}
	return width
}

func matrixCell(matrix [][]Cell, r, c int) Cell {
	if c >= len(matrix[r]) {
		return Cell{}
	}
	return matrix[r][c]
}

func seriesGenerator(src []Cell) func(int) Value {
	kind := src[0].Value.Kind
	for _, cell := range src {
		if cell.Formula != "" || cell.Value.Kind != kind {
			return nil
		}
	}
	switch kind {
	case Number:
		last := src[len(src)-1].Value.Num
		step := 1.0
		if len(src) > 1 {
			step = (last - src[0].Value.Num) / float64(len(src)-1)
		}
		return func(n int) Value { return Value{Kind: Number, Num: last + step*float64(n)} }
	case String:
		return textSeries(src)
	}
	return nil
}

var numberedText = regexp.MustCompile(`^(.*?)([0-9]+)([^0-9]*)$`)

func textSeries(src []Cell) func(int) Value {
	for _, layout := range []string{"2006-01-02", "2006/1/2", "2006/01/02"} {
		dates := make([]time.Time, len(src))
		valid := true
		for i, cell := range src {
			date, err := time.Parse(layout, cell.Value.Str)
			if err != nil || date.Format(layout) != cell.Value.Str {
				valid = false
				break
			}
			dates[i] = date
		}
		if valid {
			next := dateSeries(dates)
			return func(n int) Value { return Value{Kind: String, Str: next(n).Format(layout)} }
		}
	}
	first := numberedText.FindStringSubmatch(src[0].Value.Str)
	if first == nil {
		return nil
	}
	values := make([]int64, len(src))
	for i, cell := range src {
		parts := numberedText.FindStringSubmatch(cell.Value.Str)
		if parts == nil || parts[1] != first[1] || parts[3] != first[3] {
			return nil
		}
		n, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return nil
		}
		values[i] = n
	}
	last := values[len(values)-1]
	step := int64(1)
	if len(values) > 1 {
		step = last - values[len(values)-2]
	}
	width := 0
	if len(first[2]) > 1 && first[2][0] == '0' {
		width = len(first[2])
	}
	return func(n int) Value {
		value := last + step*int64(n)
		if first[1] == "" && first[3] == "月" && last >= 1 && last <= 12 {
			value = ((value-1)%12+12)%12 + 1
		}
		return Value{Kind: String, Str: first[1] + fmt.Sprintf("%0*d", width, value) + first[3]}
	}
}

func dateSeries(src []time.Time) func(int) time.Time {
	last := src[len(src)-1]
	days, months := 1, 0
	if len(src) > 1 {
		prev := src[len(src)-2]
		days = int(last.Sub(prev).Hours() / 24)
		months = 12*(last.Year()-prev.Year()) + int(last.Month()-prev.Month())
		if prev.Day() != last.Day() && !(endOfMonth(prev) && endOfMonth(last)) {
			months = 0
		}
	}
	return func(n int) time.Time {
		date := last.AddDate(0, 0, n*days)
		if months != 0 {
			first := time.Date(last.Year(), last.Month()+time.Month(n*months), 1, last.Hour(), last.Minute(), last.Second(), last.Nanosecond(), last.Location())
			end := first.AddDate(0, 1, -1)
			day := min(last.Day(), end.Day())
			if endOfMonth(last) {
				day = end.Day()
			}
			date = first.AddDate(0, 0, day-1)
		}
		return date
	}
}

func endOfMonth(date time.Time) bool { return date.AddDate(0, 0, 1).Day() == 1 }
