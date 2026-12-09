package sheet

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// OpenCSV opens a comma, semicolon or tab-delimited file. UTF-8, UTF-8 with a
// BOM and GBK are detected automatically. Fields keep their original text.
func OpenCSV(ctx context.Context, path string) (*Workbook, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(contextReader{ctx, file})
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		data, err = simplifiedchinese.GBK.NewDecoder().Bytes(data)
		if err != nil {
			return nil, err
		}
	}
	r := csvReader(contextReader{ctx, bytes.NewReader(data)}, detectDelimiter(data))
	w := NewWorkbook()
	s := w.sheets[0]
	for row := 0; ; row++ {
		fields, err := r.Read()
		if err == io.EOF {
			return w, nil
		}
		if err != nil || row >= MaxRows || len(fields) > MaxCols {
			_ = w.Close()
			if err == nil {
				err = fmt.Errorf("CSV exceeds spreadsheet limits")
			}
			return nil, err
		}
		for col, field := range fields {
			if field != "" {
				if err := w.writeCell(s, row, col, Cell{Value: Value{Kind: String, Str: field}}); err != nil {
					_ = w.Close()
					return nil, err
				}
			}
		}
	}
}

func csvReader(reader io.Reader, delimiter rune) *csv.Reader {
	r := csv.NewReader(reader)
	r.Comma = delimiter
	r.FieldsPerRecord = -1
	r.ReuseRecord = true
	return r
}

func detectDelimiter(data []byte) rune {
	bestDelimiter, bestScore := ',', 0
	for _, delimiter := range []rune{',', ';', '\t'} {
		r := csvReader(bytes.NewReader(data), delimiter)
		counts := make(map[int]int)
		records := 0
		for records < 24 {
			fields, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				records = 0
				break
			}
			counts[len(fields)]++
			records++
		}
		for width, count := range counts {
			if records > 0 && width > 1 {
				score := count*100/records*100 + min(width, 99)
				if score > bestScore {
					bestDelimiter, bestScore = delimiter, score
				}
			}
		}
	}
	return bestDelimiter
}

func (w *Workbook) writeCSV(out io.Writer) error {
	writer := csv.NewWriter(out)
	s := w.ActiveSheet()
	rows, cols := s.Bounds()
	record := make([]string, cols)
	for r := range rows {
		clear(record)
		for c, value := range s.spill[r] {
			record[c] = valueText(value)
		}
		for c, cell := range s.cells[r].each {
			if cell.Value.Kind != Empty || cell.Formula != "" {
				record[c] = valueText(cell.Value)
			}
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func valueText(v Value) string {
	switch v.Kind {
	case Number:
		return strconv.FormatFloat(v.Num, 'g', -1, 64)
	case String, Error:
		return v.Str
	case Bool:
		return strings.ToUpper(strconv.FormatBool(v.Bool))
	default:
		return ""
	}
}

func numberValue(s string) (Value, bool) {
	n, err := strconv.ParseFloat(s, 64)
	return Value{Kind: Number, Num: n}, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}
