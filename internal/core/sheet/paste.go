package sheet

import (
	"encoding/csv"
	"errors"
	"io"
	"strings"

	"onepage-office/internal/core/sheet/formula"
)

// Clip stores the copied cells and, when known, their original top-left cell.
type Clip struct {
	Cells  [][]Cell
	Origin *Ref
}

type PasteMode uint16

const (
	PasteAll    PasteMode = 0
	PasteValues PasteMode = 1 << (iota - 1)
	PasteFormulas
	PasteFormats
	PasteTranspose
	PasteAdd
	PasteSubtract
	PasteMultiply
	PasteDivide
	PasteSkipEmpty
)

type PasteSpecial struct {
	Sheet string
	At    Ref
	Src   Clip
	Mode  PasteMode
}

func (op PasteSpecial) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	rows, cols := len(op.Src.Cells), matrixWidth(op.Src.Cells)
	transpose := op.Mode&PasteTranspose != 0
	if transpose {
		rows, cols = cols, rows
	}
	if !op.At.Valid() || rows > MaxRows-op.At.Row || cols > MaxCols-op.At.Col {
		return nil, errors.New("paste exceeds worksheet limits")
	}
	content := op.Mode & (PasteValues | PasteFormulas | PasteFormats)
	arithmetic := op.Mode & (PasteAdd | PasteSubtract | PasteMultiply | PasteDivide)
	if content&(content-1) != 0 || arithmetic&(arithmetic-1) != 0 {
		return nil, errors.New("paste options conflict")
	}
	edits := cellEdits{sheet: s.name}
	for r := range rows {
		for c := range cols {
			srcRow, srcCol := r, c
			if transpose {
				srcRow, srcCol = c, r
			}
			src := matrixCell(op.Src.Cells, srcRow, srcCol)
			if op.Mode&PasteSkipEmpty != 0 && src.Value.Kind == Empty && src.Formula == "" {
				continue
			}
			dstRow, dstCol := op.At.Row+r, op.At.Col+c
			dst := s.Cell(dstRow, dstCol)
			if src.Formula != "" && op.Src.Origin != nil && (content == PasteAll || content == PasteFormulas) && arithmetic == 0 {
				src.Formula = formula.Translate(src.Formula, dstRow-op.Src.Origin.Row-srcRow, dstCol-op.Src.Origin.Col-srcCol)
				src.Value = Value{}
			}
			switch content {
			case PasteValues:
				src.Formula = ""
				src.StyleID = dst.StyleID
			case PasteFormulas:
				src.StyleID = dst.StyleID
			case PasteFormats:
				src = Cell{Value: dst.Value, Formula: dst.Formula, StyleID: src.StyleID}
			}
			if arithmetic != 0 && content != PasteFormats {
				if src.Value.Kind != Number || (dst.Value.Kind != Number && dst.Value.Kind != Empty) {
					continue
				}
				src.Value = pasteNumber(dst.Value.Num, src.Value.Num, arithmetic)
				src.Formula = ""
			}
			edits.edits = append(edits.edits, cellEdit{dstRow, dstCol, src})
		}
	}
	return edits.Apply(w)
}

func pasteNumber(dst, src float64, mode PasteMode) Value {
	out := Value{Kind: Number}
	switch mode {
	case PasteAdd:
		out.Num = dst + src
	case PasteSubtract:
		out.Num = dst - src
	case PasteMultiply:
		out.Num = dst * src
	case PasteDivide:
		if src == 0 {
			return Value{Kind: Error, Str: "#DIV/0!"}
		}
		out.Num = dst / src
	}
	return out
}

// ClipFromTSV decodes tab-delimited clipboard text, including quoted newlines.
// Clipboard text stays literal so values such as part numbers retain zeros.
func ClipFromTSV(text string) (Clip, error) {
	reader := csvReader(strings.NewReader(text), '\t')
	var clip Clip
	for {
		record, err := reader.Read()
		if err == io.EOF {
			return clip, nil
		}
		if err != nil {
			return Clip{}, err
		}
		if len(clip.Cells) >= MaxRows || len(record) > MaxCols {
			return Clip{}, errors.New("clipboard exceeds worksheet limits")
		}
		row := make([]Cell, len(record))
		for i, text := range record {
			if text != "" {
				row[i].Value = Value{Kind: String, Str: text}
			}
		}
		clip.Cells = append(clip.Cells, row)
	}
}

// ClipToTSV encodes the display values for an external clipboard.
func ClipToTSV(clip Clip) string {
	var out strings.Builder
	writer := csv.NewWriter(&out)
	writer.Comma = '\t'
	for _, row := range clip.Cells {
		fields := make([]string, len(row))
		for i, cell := range row {
			fields[i] = valueText(cell.Value)
		}
		_ = writer.Write(fields)
	}
	writer.Flush()
	return out.String()
}
