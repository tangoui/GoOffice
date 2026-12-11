package sheet

import (
	"bytes"
	"context"
	"io"
	"strconv"

	"onepage-office/internal/core/sheet/internal/address"
)

// indexPlainRows indexes simple rows in the inflated worksheet without
// allocating cells. Stop at the first row that needs the XML decoder.
func (s *Sheet) indexPlainRows(ctx context.Context, data []byte, input *bytes.Reader, nextRow int) (int, error) {
	rows := data[len(data)-input.Len():]
	initial := len(rows)
	for {
		if err := ctx.Err(); err != nil {
			return nextRow, err
		}
		body, ok := bytes.CutPrefix(rows, []byte(`<row r="`))
		if !ok {
			break
		}
		id, body, ok := bytes.Cut(body, []byte(`">`))
		row, err := strconv.Atoi(string(id))
		if !ok || err != nil || row <= nextRow || row > MaxRows {
			break
		}
		bodyEnd, last, ok := indexPlainCells(body, row-1)
		if !ok {
			break
		}
		s.cells[row-1] = cellRow{xml: body[:bodyEnd]}
		s.extendBounds(row-1, last)
		nextRow = row
		rows = body[bodyEnd+len("</row>"):]
	}
	_, err := input.Seek(int64(initial-len(rows)), io.SeekCurrent)
	return nextRow, err
}

func indexPlainCells(body []byte, row int) (size, last int, ok bool) {
	rest := body
	last = -1
	for range narrowRowLimit {
		cell, tail, matched := cutPlainCell(rest)
		if !matched || cell.ref.Row != row || cell.ref.Col <= last {
			return 0, 0, false
		}
		last, rest = cell.ref.Col, tail
		if bytes.HasPrefix(rest, []byte("</row>")) {
			return len(body) - len(rest), last, true
		}
	}
	return 0, 0, false
}

type plainXMLCell struct {
	ref    Ref
	text   []byte
	inline bool
}

func (c plainXMLCell) cell() Cell {
	if c.inline {
		return Cell{Value: Value{Kind: String, Str: string(c.text)}}
	}
	value, _ := (cellXML{Value: string(c.text)}).typedValue(nil)
	return Cell{Value: value}
}

func cutPlainCell(data []byte) (plainXMLCell, []byte, bool) {
	rest, ok := bytes.CutPrefix(data, []byte(`<c r="`))
	if !ok {
		return plainXMLCell{}, nil, false
	}
	axis, rest, ok := bytes.Cut(rest, []byte(`"`))
	if !ok {
		return plainXMLCell{}, nil, false
	}
	ref, size := address.ReadCellRef(string(axis))
	if size == 0 || size != len(axis) {
		return plainXMLCell{}, nil, false
	}
	suffix := []byte("</v></c>")
	value, numeric := bytes.CutPrefix(rest, []byte("><v>"))
	if !numeric {
		value, ok = bytes.CutPrefix(rest, []byte(` t="inlineStr"><is><t>`))
		if !ok {
			return plainXMLCell{}, nil, false
		}
		suffix = []byte("</t></is></c>")
	}
	end := bytes.IndexByte(value, '<')
	if end < 0 || numeric && end == 0 || !bytes.HasPrefix(value[end:], suffix) {
		return plainXMLCell{}, nil, false
	}
	for _, b := range value[:end] {
		// The XML decoder handles escapes, Unicode and XML whitespace.
		if b < ' ' || b > '~' || b == '&' || b == '>' {
			return plainXMLCell{}, nil, false
		}
	}
	return plainXMLCell{ref: ref, text: value[:end], inline: !numeric}, value[end+len(suffix):], true
}
