package mailmerge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/odf"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/sheet"
)

type Recipients struct {
	Fields  []string
	Records []map[string]string
}

func Open(ctx context.Context, path, password string) (*Recipients, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	format, err := kind.Sniff(f, info.Size(), path)
	if err != nil {
		return nil, err
	}
	var book *sheet.Workbook
	switch format {
	case kind.FormatCSV:
		book, err = sheet.OpenCSV(ctx, path)
	case kind.FormatODS:
		book, err = odf.OpenSheet(ctx, path)
	case kind.FormatXLS:
		var read sheet.BIFFResult
		read, err = sheet.ReadBIFF8(ctx, f, info.Size(), sheet.BIFFOptions{Password: password})
		book = read.Workbook
	case kind.FormatXLSX, kind.FormatEncryptedOOXML:
		book, err = sheet.OpenWithPassword(ctx, path, password)
	default:
		return nil, errors.New("unsupported mail merge data source")
	}
	if book != nil {
		defer book.Close()
	}
	if err != nil {
		return nil, err
	}
	ws := book.ActiveSheet()
	rows, cols := ws.Bounds()
	d := &Recipients{Fields: make([]string, 0, cols)}
	fieldAt := map[int]string{}
	used := map[string]bool{}
	for c := 0; c < cols; c++ {
		name := strings.TrimSpace(cellText(ws.Cell(0, c).Value))
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if used[key] {
			return nil, fmt.Errorf("duplicate mail merge column %q", name)
		}
		used[key], fieldAt[c] = true, name
		d.Fields = append(d.Fields, name)
	}
	if len(d.Fields) == 0 {
		return nil, errors.New("first row has no column names")
	}
	records := map[int]map[string]string{}
	var order []int
	ws.Iter(sheet.Range{Start: sheet.Ref{Row: 1}, End: sheet.Ref{Row: rows - 1, Col: cols - 1}}, func(r, c int, cell sheet.Cell) bool {
		name := fieldAt[c]
		if value := cellText(cell.Value); r > 0 && name != "" && value != "" {
			record := records[r]
			if record == nil {
				record = map[string]string{}
				records[r] = record
				order = append(order, r)
			}
			record[name] = value
		}
		return ctx.Err() == nil
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sort.Ints(order)
	for _, row := range order {
		d.Records = append(d.Records, records[row])
	}
	return d, nil
}

func cellText(value sheet.Value) string {
	switch value.Kind {
	case sheet.String, sheet.Error:
		return value.Str
	case sheet.Number:
		return strconv.FormatFloat(value.Num, 'g', -1, 64)
	case sheet.Bool:
		if value.Bool {
			return "TRUE"
		}
		return "FALSE"
	}
	return ""
}

func (d *Recipients) Filter(field, query string) []int {
	var key string
	for _, name := range d.Fields {
		if strings.EqualFold(name, field) {
			key = name
			break
		}
	}
	query = strings.ToLower(strings.TrimSpace(query))
	var result []int
	for i, record := range d.Records {
		matches := query == "" || key != "" && strings.Contains(strings.ToLower(record[key]), query)
		if key == "" && query != "" {
			for _, value := range record {
				if strings.Contains(strings.ToLower(value), query) {
					matches = true
					break
				}
			}
		}
		if matches {
			result = append(result, i)
		}
	}
	return result
}

func SaveSeparate(ctx context.Context, template *docx.Document, records []map[string]string, directory, prefix string) (err error) {
	if len(records) == 0 || prefix == "" || prefix == "." || prefix == ".." || filepath.Base(prefix) != prefix ||
		strings.ContainsAny(prefix, `<>:"/\|?*`) {
		return errors.New("invalid mail merge file prefix or empty recipient list")
	}
	var paths []string
	defer func() {
		if err != nil {
			for _, path := range paths {
				_ = os.Remove(path)
			}
		}
	}()
	for i, record := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		path := filepath.Join(directory, fmt.Sprintf("%s-%03d.docx", prefix, i+1))
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		paths = append(paths, path)
		if err := file.Close(); err != nil {
			return err
		}
		doc, err := template.MergeRecords(ctx, []map[string]string{record})
		if err != nil {
			return err
		}
		if err := doc.Save(ctx, path); err != nil {
			return err
		}
	}
	return nil
}
