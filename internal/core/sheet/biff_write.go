package sheet

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"unicode/utf16"

	"onepage-office/internal/core/cfb"
)

var ErrBIFFExport = errors.New("无法完整保存为 .xls，请另存为 .xlsx")

// SaveBIFF8 exports workbooks whose contents fit the binary writer. Unsupported
// features fail before replacing the destination.
func (w *Workbook) SaveBIFF8(ctx context.Context, path string) error {
	if err := w.WriteBIFF8Copy(ctx, path); err != nil {
		return err
	}
	w.MarkSaved()
	return nil
}

// WriteBIFF8Copy writes a snapshot without advancing the saved revision.
func (w *Workbook) WriteBIFF8Copy(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	globals, err := w.biffGlobals(ctx)
	if err != nil {
		return err
	}
	var stream bytes.Buffer
	stream.Write(globals.data)
	for i, s := range w.sheets {
		if uint64(stream.Len()) > math.MaxUint32 {
			return fmt.Errorf("%w：工作簿过大", ErrBIFFExport)
		}
		biffOrder.PutUint32(stream.Bytes()[globals.offsets[i]:], uint32(stream.Len()))
		if err := w.writeBIFFSheet(ctx, s, &stream, globals.stringIDs); err != nil {
			return err
		}
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".onepage-office-xls-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if info, err := os.Stat(path); err == nil {
		if err := file.Chmod(info.Mode().Perm()); err != nil {
			return err
		}
	}
	if err := cfb.Write(contextWriter{ctx, file}, 512, map[string][]byte{"Workbook": stream.Bytes()}); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	return nil
}

type biffGlobals struct {
	data      []byte
	offsets   []int
	stringIDs map[string]uint32
}

func (w *Workbook) biffGlobals(ctx context.Context) (biffGlobals, error) {
	if len(w.sheets) == 0 || len(w.sheets) > 4096 || len(w.DefinedNames()) != 0 {
		return biffGlobals{}, fmt.Errorf("%w：工作表数量超限或包含定义名称", ErrBIFFExport)
	}
	var out bytes.Buffer
	writeBIFFBOF(&out, 5)
	var window [18]byte
	biffOrder.PutUint16(window[8:], 0x0038)
	biffOrder.PutUint16(window[10:], uint16(w.active))
	biffOrder.PutUint16(window[14:], 1)
	biffOrder.PutUint16(window[16:], 600)
	writeBIFFRecord(&out, 0x003d, window[:])
	writeBIFFRecord(&out, 0x0042, []byte{0xb0, 0x04})
	if props, err := w.file.GetWorkbookProps(); err == nil && props.Date1904 != nil && *props.Date1904 {
		writeBIFFRecord(&out, 0x0022, []byte{1, 0})
	}
	font := make([]byte, 16)
	biffOrder.PutUint16(font, 220)
	biffOrder.PutUint16(font[4:], 0x7fff)
	biffOrder.PutUint16(font[6:], 400)
	font[14] = 5
	writeBIFFRecord(&out, 0x0031, append(font, "Arial"...))
	// Reserve the standard built-in style XF indices and one default cell XF.
	xf := make([]byte, 20)
	biffOrder.PutUint16(xf[4:], 0xfff5)
	for range 16 {
		writeBIFFRecord(&out, 0x00e0, xf)
	}
	biffOrder.PutUint16(xf[4:], 1)
	writeBIFFRecord(&out, 0x00e0, xf)
	writeBIFFRecord(&out, 0x0293, []byte{0, 0x80, 0, 0xff})
	offsets := make([]int, 0, len(w.sheets))
	for _, s := range w.sheets {
		units := utf16.Encode([]rune(s.name))
		if len(units) < 1 || len(units) > 31 {
			return biffGlobals{}, fmt.Errorf("%w：工作表名称超长", ErrBIFFExport)
		}
		b := make([]byte, 8+len(units)*2)
		if !w.SheetVisible(s.name) {
			b[4] = 1
		}
		b[6], b[7] = byte(len(units)), 1
		putBIFFWide(b[8:], units)
		offsets = append(offsets, out.Len()+4)
		writeBIFFRecord(&out, 0x85, b)
	}
	strings, err := w.writeBIFFStrings(ctx, &out)
	if err != nil {
		return biffGlobals{}, err
	}
	writeBIFFRecord(&out, 0x0a, nil)
	return biffGlobals{out.Bytes(), offsets, strings}, nil
}

func (w *Workbook) writeBIFFStrings(ctx context.Context, out *bytes.Buffer) (map[string]uint32, error) {
	ids := make(map[string]uint32)
	var unique []string
	var count uint32
	for _, s := range w.sheets {
		rows, cols := s.Bounds()
		var canceled error
		s.Iter(rectangle(0, 0, max(0, rows-1), max(0, cols-1)), func(_, _ int, cell Cell) bool {
			if canceled = ctx.Err(); canceled != nil {
				return false
			}
			if cell.Value.Kind == String {
				count++
				value := cell.Value.Str
				if _, exists := ids[value]; !exists {
					ids[value] = uint32(len(unique))
					unique = append(unique, value)
				}
			}
			return true
		})
		if canceled != nil {
			return nil, canceled
		}
	}
	if count == 0 {
		return ids, nil
	}
	data := make([]byte, 8, 8224)
	biffOrder.PutUint32(data, count)
	biffOrder.PutUint32(data[4:], uint32(len(unique)))
	id := uint16(0xfc)
	for _, value := range unique {
		units := utf16.Encode([]rune(value))
		if len(units) > 4107 {
			return nil, fmt.Errorf("%w：文本单元格超过旧格式记录容量", ErrBIFFExport)
		}
		size := 3 + len(units)*2
		if len(data)+size > cap(data) {
			writeBIFFRecord(out, id, data)
			data, id = data[:0], 0x3c
		}
		at := len(data)
		data = data[:at+size]
		biffOrder.PutUint16(data[at:], uint16(len(units)))
		data[at+2] = 1
		putBIFFWide(data[at+3:], units)
	}
	writeBIFFRecord(out, id, data)
	return ids, nil
}

func (w *Workbook) writeBIFFSheet(ctx context.Context, s *Sheet, out *bytes.Buffer, stringIDs map[string]uint32) error {
	rows, cols := s.Bounds()
	if rows > 65536 || cols > 256 {
		return fmt.Errorf("%w：%s 超出 65,536 行或 256 列", ErrBIFFExport, s.name)
	}
	if s.Protected() || len(s.conditions) != 0 || s.filter != nil || len(s.rowHeights)+len(s.colWidths)+len(s.hiddenRows)+len(s.hiddenCols) != 0 ||
		s.defaultRowHeight != 0 || s.defaultColWidth != 0 || s.frozenRows != 0 || s.frozenCols != 0 || s.tabColor != "" ||
		len(w.SheetNotes(s.name)) != 0 || len(w.DrawingObjects(s.name)) != 0 {
		return fmt.Errorf("%w：%s 含有批注、图形或工作表设置", ErrBIFFExport, s.name)
	}
	writeBIFFBOF(out, 0x10)
	var dimensions [14]byte
	biffOrder.PutUint32(dimensions[4:], uint32(rows))
	biffOrder.PutUint16(dimensions[10:], uint16(cols))
	writeBIFFRecord(out, 0x0200, dimensions[:])
	var writeErr error
	s.IterStyled(rectangle(0, 0, max(0, rows-1), max(0, cols-1)), func(row, col int, cell Cell) bool {
		writeErr = ctx.Err()
		if writeErr == nil {
			if w.SheetLink(s.name, Ref{Row: row, Col: col}) != "" {
				writeErr = fmt.Errorf("%w：%s 包含超链接", ErrBIFFExport, s.name)
			} else {
				writeErr = writeBIFFCell(out, row, col, cell, w, stringIDs)
			}
		}
		return writeErr == nil
	})
	if writeErr != nil {
		return writeErr
	}
	for first := 0; first < len(s.merges); first += 1027 {
		group := s.merges[first:min(first+1027, len(s.merges))]
		b := make([]byte, 2+len(group)*8)
		biffOrder.PutUint16(b, uint16(len(group)))
		for i, m := range group {
			t, l, d, r := m.Limits()
			if t < 0 || l < 0 || d > 65535 || r > 255 {
				return fmt.Errorf("%w：合并区域超出工作表范围", ErrBIFFExport)
			}
			rng := b[2+i*8:]
			biffOrder.PutUint16(rng, uint16(t))
			biffOrder.PutUint16(rng[2:], uint16(d))
			biffOrder.PutUint16(rng[4:], uint16(l))
			biffOrder.PutUint16(rng[6:], uint16(r))
		}
		writeBIFFRecord(out, 0x00e5, b)
	}
	window := make([]byte, 18)
	biffOrder.PutUint16(window, 0x06b6)
	writeBIFFRecord(out, 0x023e, window)
	writeBIFFRecord(out, 0x0a, nil)
	return nil
}

func writeBIFFCell(out *bytes.Buffer, row, col int, cell Cell, book *Workbook, stringIDs map[string]uint32) error {
	// The importer may create a local style for a legacy workbook's default XF.
	defaultStyle := cell.StyleID == 0 || book.Style(cell.StyleID) == book.Style(0)
	if cell.Formula != "" || !defaultStyle {
		return fmt.Errorf("%w：%s 含有公式或自定义单元格格式", ErrBIFFExport, FormatRef(Ref{Row: row, Col: col}))
	}
	var b [14]byte
	biffOrder.PutUint16(b[0:], uint16(row))
	biffOrder.PutUint16(b[2:], uint16(col))
	biffOrder.PutUint16(b[4:], 16)
	switch v := cell.Value; v.Kind {
	case Empty:
	case String:
		biffOrder.PutUint32(b[6:], stringIDs[v.Str])
		writeBIFFRecord(out, 0x00fd, b[:10])
	case Number:
		biffOrder.PutUint64(b[6:], math.Float64bits(v.Num))
		writeBIFFRecord(out, 0x0203, b[:])
	case Bool:
		if v.Bool {
			b[6] = 1
		}
		writeBIFFRecord(out, 0x0205, b[:8])
	case Error:
		for _, code := range []byte{0, 7, 15, 23, 29, 36, 42} {
			if biffErrorText(code) == v.Str {
				b[6], b[7] = code, 1
				writeBIFFRecord(out, 0x0205, b[:8])
				return nil
			}
		}
		return fmt.Errorf("%w：无法保存此错误值", ErrBIFFExport)
	}
	return nil
}

func putBIFFWide(b []byte, units []uint16) {
	for i, unit := range units {
		biffOrder.PutUint16(b[i*2:], unit)
	}
}

func writeBIFFBOF(out *bytes.Buffer, kind uint16) {
	b := []byte{0, 6, 0, 0, 0x11, 0x0d, 0xcc, 0x07, 0, 0, 0, 0, 6, 0, 0, 0}
	biffOrder.PutUint16(b[2:], kind)
	writeBIFFRecord(out, 0x0809, b)
}

func writeBIFFRecord(out *bytes.Buffer, op uint16, payload []byte) {
	var header [4]byte
	biffOrder.PutUint16(header[:], op)
	biffOrder.PutUint16(header[2:], uint16(len(payload)))
	out.Write(header[:])
	out.Write(payload)
}
