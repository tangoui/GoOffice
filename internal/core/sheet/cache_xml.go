package sheet

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"regexp"
	"strconv"
)

type cacheZipWriter struct {
	ctx context.Context
	*zip.Writer
	parts   map[string]map[Ref]Value
	target  io.Writer
	pending map[Ref]Value
	xml     bytes.Buffer
}

func (w *cacheZipWriter) Create(name string) (io.Writer, error) {
	if err := w.flush(); err != nil {
		return nil, err
	}
	if err := w.ctx.Err(); err != nil {
		return nil, err
	}
	part, err := w.Writer.Create(name)
	if err != nil {
		return nil, err
	}
	if values := w.parts[name]; len(values) > 0 {
		w.target, w.pending = part, values
		return contextWriter{w.ctx, &w.xml}, nil
	}
	return contextWriter{w.ctx, part}, nil
}

func (w *cacheZipWriter) Close() error {
	if err := w.flush(); err != nil {
		return err
	}
	return w.Writer.Close()
}

func (w *cacheZipWriter) flush() error {
	if w.target == nil {
		return nil
	}
	err := writeCachedValues(w.ctx, w.target, w.xml.Bytes(), w.pending)
	w.target, w.pending = nil, nil
	w.xml.Reset()
	return err
}

var cellTypeAttr = regexp.MustCompile(`\s+t\s*=\s*(?:"[^"]*"|'[^']*')`)

// writeCachedValues updates only the cell type and value in a worksheet part.
func writeCachedValues(ctx context.Context, dst io.Writer, data []byte, values map[Ref]Value) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	offset, depth := 0, 0
	row, col := -1, 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		start := int(d.InputOffset())
		token, err := d.RawToken()
		if err == io.EOF {
			_, err = dst.Write(data[offset:])
			return err
		}
		if err != nil {
			return err
		}
		switch item := token.(type) {
		case xml.StartElement:
			depth++
			if depth == 3 && item.Name.Local == "row" {
				row++
				col = 0
				if index, err := strconv.Atoi(attribute(item.Attr, "r")); err == nil {
					row = index - 1
				}
			}
			if depth != 4 || item.Name.Local != "c" {
				continue
			}
			ref := Ref{Row: row, Col: col}
			if explicit, err := ParseRef(attribute(item.Attr, "r")); err == nil {
				ref = explicit
				col = ref.Col
			}
			col++
			value, ok := values[ref]
			if !ok {
				continue
			}
			end := int(d.InputOffset())
			if _, err := dst.Write(data[offset:start]); err != nil {
				return err
			}
			offset, err = writeCachedCell(dst, data, d, start, end, value)
			if err != nil {
				return err
			}
			depth--
		case xml.EndElement:
			depth--
		}
	}
}

func writeCachedCell(dst io.Writer, data []byte, d *xml.Decoder, start, content int, value Value) (int, error) {
	kind := "n"
	raw := valueText(value)
	switch value.Kind {
	case String:
		kind = "str"
	case Bool:
		kind, raw = "b", "0"
		if value.Bool {
			raw = "1"
		}
	case Error:
		kind = "e"
	}
	tag := cellTypeAttr.ReplaceAll(data[start:content], nil)
	var out bytes.Buffer
	// Excelize emits an explicit closing tag for a cell with a formula or value.
	out.Write(tag[:len(tag)-1])
	out.WriteString(` t="` + kind + `">`)
	depth, valueStart, valueEnd, afterFormula := 0, -1, -1, content
	for {
		before := int(d.InputOffset())
		token, err := d.RawToken()
		if err != nil {
			return 0, err
		}
		switch item := token.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 && item.Name.Local == "v" {
				valueStart = before
			}
		case xml.EndElement:
			if depth == 0 {
				if valueStart == -1 {
					valueStart, valueEnd = afterFormula, afterFormula
				}
				out.Write(data[content:valueStart])
				out.WriteString("<v>")
				if err := xml.EscapeText(&out, []byte(raw)); err != nil {
					return 0, err
				}
				out.WriteString("</v>")
				end := int(d.InputOffset())
				out.Write(data[valueEnd:end])
				_, err := dst.Write(out.Bytes())
				return end, err
			}
			if depth == 1 {
				switch item.Name.Local {
				case "f":
					afterFormula = int(d.InputOffset())
				case "v":
					valueEnd = int(d.InputOffset())
				}
			}
			depth--
		}
	}
}

func (w *Workbook) cachedParts(ctx context.Context) (map[string]map[Ref]Value, error) {
	parts := make(map[string]map[Ref]Value)
	for _, sheet := range w.sheets {
		var values map[Ref]Value
		for r, cells := range sheet.cells {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for c, cell := range cells.each {
				if cell.Value.Kind != Error && (cell.Formula == "" || cell.Value.Kind == Empty) {
					continue
				}
				if values == nil {
					values = make(map[Ref]Value)
				}
				values[Ref{Row: r, Col: c}] = cell.Value
			}
		}
		if len(values) > 0 {
			parts[sheet.part] = values
		}
	}
	return parts, nil
}
