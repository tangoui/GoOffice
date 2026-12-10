package sheet

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/xuri/excelize/v2"
)

type SplitWorksheetData struct {
	Sheet     string
	Region    Range
	KeyColumn int
	Header    bool
}

type WorksheetDataRange struct {
	Sheet  string
	Region Range
}

type MergeWorksheetData struct {
	Name    string
	Sources []WorksheetDataRange
}

func (op SplitWorksheetData) Apply(w *Workbook) (Op, error) {
	src, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	region, err := localRange(op.Region, src)
	if err != nil {
		return nil, err
	}
	top, left, bottom, right := region.Limits()
	rows, cols := src.Bounds()
	bottom, right = min(bottom, rows-1), min(right, cols-1)
	if bottom < top || op.KeyColumn < left || op.KeyColumn > right {
		return nil, errors.New("split column is outside the selected data")
	}
	header := top
	if op.Header {
		top++
	}
	groups := map[Value][]int{}
	var keys []Value
	for row := top; row <= bottom; row++ {
		key := src.Cell(row, op.KeyColumn).Value
		if _, found := groups[key]; !found {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], row)
	}
	if len(keys) == 0 {
		return nil, errors.New("no data rows to split")
	}
	if w.structureLocked {
		return nil, ErrWorkbookStructureLocked
	}
	return w.reshape(Change{Structural: true}, [2]string{}, func() error {
		for _, key := range keys {
			name := batchSheetName(w.file, valueText(key), src.name)
			if _, err := w.file.NewSheet(name); err != nil {
				return err
			}
			rows := groups[key]
			if op.Header {
				rows = append([]int{header}, rows...)
			}
			for dst, row := range rows {
				rng := rectangle(row, left, row, right)
				if err := w.copyDataRange(src, rng, name, dst); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (op MergeWorksheetData) Apply(w *Workbook) (Op, error) {
	if w.structureLocked {
		return nil, ErrWorkbookStructureLocked
	}
	if len(op.Sources) == 0 {
		return nil, errors.New("no worksheet ranges to merge")
	}
	name := strings.TrimSpace(op.Name)
	if name == "" || w.Sheet(name) != nil {
		return nil, errors.New("enter a unique destination sheet name")
	}
	return w.reshape(Change{Structural: true}, [2]string{}, func() error {
		if _, err := w.file.NewSheet(name); err != nil {
			return err
		}
		destRow := 0
		for _, source := range op.Sources {
			src, err := w.requireSheet(source.Sheet)
			if err != nil {
				return err
			}
			rng, err := localRange(source.Region, src)
			if err != nil {
				return err
			}
			top, _, bottom, _ := rng.Limits()
			count := bottom - top + 1
			if count > MaxRows-destRow {
				return errors.New("merged data exceeds the worksheet row limit")
			}
			if err := w.copyDataRange(src, rng, name, destRow); err != nil {
				return err
			}
			destRow += count
		}
		return nil
	})
}

func (w *Workbook) copyDataRange(src *Sheet, rng Range, dest string, startRow int) error {
	top, left, _, _ := rng.Limits()
	target := newSheet(dest)
	var writeErr error
	src.IterStyled(rng, func(row, col int, cell Cell) bool {
		cell.Formula = ""
		writeErr = w.writeCell(target, startRow+row-top, col-left, cell)
		return writeErr == nil
	})
	return writeErr
}

func batchSheetName(file *excelize.File, value, fallback string) string {
	base := strings.Trim(strings.Map(func(r rune) rune {
		if strings.ContainsRune("[]:*?/\\", r) || unicode.IsControl(r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(value)), "'")
	if base == "" {
		base = fallback
	}
	for suffix := 1; ; suffix++ {
		tail := ""
		if suffix > 1 {
			tail = fmt.Sprintf(" (%d)", suffix)
		}
		runes := []rune(base)
		name := string(runes[:min(len(runes), 31-len(tail))]) + tail
		if index, _ := file.GetSheetIndex(name); index < 0 {
			return name
		}
	}
}

// ExportWorksheets writes a separate workbook for every requested sheet.
// Each workbook keeps the original package parts associated with that sheet.
func (w *Workbook) ExportWorksheets(ctx context.Context, folder string, names []string) error {
	if len(names) == 0 {
		return errors.New("no worksheets to export")
	}
	source, err := w.file.WriteToBuffer()
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(folder, ".onepage-split-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	files := make([]string, 0, len(names))
	used := make(map[string]bool)
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		ws, err := w.requireSheet(name)
		if err != nil {
			return err
		}
		base := safeWorksheetFilename(ws.name)
		ext := ".xlsx"
		if len(w.MacroData()) > 0 {
			ext = ".xlsm"
		}
		candidate := base + ext
		for n := 2; used[strings.ToLower(candidate)]; n++ {
			candidate = fmt.Sprintf("%s (%d)%s", base, n, ext)
		}
		if _, err := os.Lstat(filepath.Join(folder, candidate)); err == nil || !errors.Is(err, os.ErrNotExist) {
			if err == nil {
				err = fmt.Errorf("%s: %w", candidate, os.ErrExist)
			}
			return err
		}
		used[strings.ToLower(candidate)] = true
		if err := exportSingleWorksheet(source.Bytes(), filepath.Join(stage, candidate), ws.name); err != nil {
			return err
		}
		files = append(files, candidate)
	}
	var published []string
	for _, name := range files {
		target := filepath.Join(folder, name)
		if err := os.Link(filepath.Join(stage, name), target); err != nil {
			for _, publishedPath := range published {
				_ = os.Remove(publishedPath)
			}
			return err
		}
		published = append(published, target)
	}
	return nil
}

func safeWorksheetFilename(name string) string {
	value := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune("<>:\"/\\|?*", r) {
			return '_'
		}
		return r
	}, name)
	value = strings.Trim(value, " .")
	if value == "" {
		value = "Sheet"
	}
	base, _, _ := strings.Cut(strings.ToUpper(value), ".")
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" ||
		len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9' {
		value = "_" + value
	}
	return value
}

func exportSingleWorksheet(source []byte, out, name string) error {
	file, err := excelize.OpenReader(bytes.NewReader(source))
	if err != nil {
		return err
	}
	defer file.Close()
	if err := file.SetSheetVisible(name, true); err != nil {
		return err
	}
	index, err := file.GetSheetIndex(name)
	if err != nil {
		return err
	}
	file.SetActiveSheet(index)
	for _, sheet := range file.GetSheetList() {
		if sheet != name {
			if err := file.DeleteSheet(sheet); err != nil {
				return err
			}
		}
	}
	target, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.WriteTo(target)
	return errors.Join(err, target.Close())
}
