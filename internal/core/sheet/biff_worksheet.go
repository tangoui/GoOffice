package sheet

import (
	"bytes"
	"math"

	"github.com/xuri/excelize/v2"
)

type biffWorksheet struct {
	importer *biffImporter
	sheet    *Sheet
	seen     [65536]bool
	shared   map[Ref][]byte
	waiting  []biffPendingFormula
	notes    map[uint16]biffNote
	texts    map[uint16]string
	obj      uint16
	drawing  bytes.Buffer
}

type biffPendingFormula struct {
	at, anchor Ref
	cell       Cell
}

type biffNote struct {
	at     Ref
	author string
}

func (m *biffImporter) readWorksheet(s *Sheet) error {
	rec, err := m.reader.next()
	if err != nil {
		return err
	}
	if rec.id != 0x809 || len(rec.data) < 4 || bu16(rec.data) != 0x0600 || bu16(rec.data[2:]) != 0x10 {
		return biffError("invalid worksheet BOF")
	}
	w := biffWorksheet{importer: m, sheet: s, shared: make(map[Ref][]byte), notes: make(map[uint16]biffNote), texts: make(map[uint16]string)}
	depth := 1
	for {
		rec, err := m.reader.next()
		if err != nil {
			return err
		}
		switch rec.id {
		case 0x809:
			depth++
		case 0x0a:
			depth--
			if depth == 0 {
				return w.finish()
			}
		default:
			if depth == 1 {
				if err := w.record(rec); err != nil {
					return err
				}
			}
		}
	}
}

func (w *biffWorksheet) record(rec biffRecord) error {
	b := rec.data
	m, s := w.importer, w.sheet
	m.checkRecord(rec.id)
	switch rec.id {
	case 0x203, 0x27e, 0xfd, 0x204, 0xd6, 0x205, 0x201, 0x06:
		if len(b) < 6 {
			return biffError("truncated cell header")
		}
		at := Ref{Row: int(bu16(b)), Col: int(bu16(b[2:]))}
		cell := Cell{StyleID: m.formats.id(bu16(b[4:]))}
		switch rec.id {
		case 0x203:
			if len(b) < 14 {
				return biffError("truncated NUMBER cell")
			}
			cell.Value = biffNumber(biffFloat(b[6:14]))
		case 0x27e:
			if len(b) < 10 {
				return biffError("truncated RK cell")
			}
			cell.Value = biffNumber(biffRK(bu32(b[6:])))
		case 0xfd:
			if len(b) < 10 || uint64(bu32(b[6:])) >= uint64(len(m.sst)) {
				return biffError("invalid SST reference")
			}
			cell.Value = Value{Kind: String, Str: m.sst[bu32(b[6:])]}
		case 0x204, 0xd6:
			seg := biffSegments{chunks: [][]byte{b}, pos: 6}
			value, ok := seg.richString()
			if !ok {
				return biffError("truncated LABEL cell")
			}
			cell.Value = Value{Kind: String, Str: value}
		case 0x205:
			if len(b) < 8 {
				return biffError("truncated BOOLERR cell")
			}
			cell.Value = biffBoolErr(b[6], b[7])
		case 0x06:
			return w.readFormula(at, cell, b)
		}
		return w.write(at, cell)
	case 0xbd, 0xbe:
		if len(b) < 6 {
			return biffError("truncated multiple-cell record")
		}
		row, col := int(bu16(b)), int(bu16(b[2:]))
		last := int(bu16(b[len(b)-2:]))
		unit := 2
		if rec.id == 0xbd {
			unit = 6
		}
		if last < col || last > 255 || (last-col+1)*unit != len(b)-6 {
			return biffError("invalid multiple-cell range")
		}
		for k := col; k <= last; k++ {
			raw := b[4+(k-col)*unit:]
			cell := Cell{StyleID: m.formats.id(bu16(raw))}
			if unit == 6 {
				cell.Value = biffNumber(biffRK(bu32(raw[2:])))
			}
			if err := w.write(Ref{Row: row, Col: k}, cell); err != nil {
				return err
			}
		}
	case 0x4bc:
		if len(b) >= 10 && int(bu16(b[8:])) <= len(b)-10 {
			at := Ref{Row: int(bu16(b)), Col: int(b[4])}
			w.shared[at] = b[10 : 10+int(bu16(b[8:]))]
		}
	case 0xe5:
		if len(b) < 2 || int(bu16(b)) > (len(b)-2)/8 {
			return biffError("invalid merge ranges")
		}
		for i := range int(bu16(b)) {
			raw := b[2+i*8:]
			a := Ref{Row: int(bu16(raw)), Col: int(bu16(raw[4:]))}
			z := Ref{Row: int(bu16(raw[2:])), Col: int(bu16(raw[6:]))}
			if z.Row < a.Row || z.Col < a.Col || z.Col > 255 || a == z {
				m.partial = true
				continue
			}
			if err := m.book.file.MergeCell(s.name, FormatRef(a), FormatRef(z)); err != nil {
				return err
			}
			s.merges = append(s.merges, Range{Start: a, End: z})
		}
	case 0x208:
		if len(b) >= 16 && b[12]&0x60 != 0 {
			row := int(bu16(b))
			if b[12]&0x40 != 0 {
				height := float64(bu16(b[6:])&0x7fff) / 20
				if err := m.book.file.SetRowHeight(s.name, row+1, height); err != nil {
					return err
				}
				if s.rowHeights == nil {
					s.rowHeights = make(map[int]float64)
				}
				s.rowHeights[row] = height
			}
			if b[12]&0x20 != 0 {
				if err := m.book.file.SetRowVisible(s.name, row+1, false); err != nil {
					return err
				}
				if s.hiddenRows == nil {
					s.hiddenRows = make(map[int]bool)
				}
				s.hiddenRows[row] = true
			}
		}
	case 0x7d:
		if len(b) >= 10 {
			first, last := int(bu16(b)), int(bu16(b[2:]))
			if first <= last && last <= 255 {
				width := float64(bu16(b[4:])) / 256
				if err := m.book.file.SetColWidth(s.name, columnName(first), columnName(last), width); err != nil {
					return err
				}
				if s.colWidths == nil {
					s.colWidths = make(map[int]float64)
				}
				for i := first; i <= last; i++ {
					s.colWidths[i] = width
				}
				if b[8]&1 != 0 {
					if err := m.book.file.SetColVisible(s.name, columnName(first)+":"+columnName(last), false); err != nil {
						return err
					}
					if s.hiddenCols == nil {
						s.hiddenCols = make(map[int]bool)
					}
					for i := first; i <= last; i++ {
						s.hiddenCols[i] = true
					}
				}
			}
		}
	case 0xec:
		parts, err := m.reader.continuations(b)
		if err != nil {
			return err
		}
		for _, p := range parts {
			w.drawing.Write(p)
		}
	case 0x5d:
		if len(b) >= 8 && bu16(b) == 0x15 {
			w.obj = bu16(b[6:])
		}
	case 0x1b6:
		parts, err := m.reader.continuations(b)
		if err != nil {
			return err
		}
		if len(b) >= 14 && len(parts) > 1 && len(parts[1]) > 0 {
			seg := biffSegments{chunks: parts[1:], pos: 1}
			if value, ok := seg.characters(int(bu16(b[10:])), parts[1][0]&1 != 0); ok {
				w.texts[w.obj] = value
			}
		}
	case 0x1c:
		if len(b) >= 11 {
			n := int(bu16(b[8:]))
			seg := biffSegments{chunks: [][]byte{b}, pos: 11}
			author, _ := seg.characters(n, b[10]&1 != 0)
			w.notes[bu16(b[6:])] = biffNote{Ref{Row: int(bu16(b)), Col: int(bu16(b[2:]))}, author}
		}
	}
	return nil
}

func (w *biffWorksheet) write(at Ref, cell Cell) error {
	if at.Col > 255 {
		return biffError("cell outside the BIFF8 grid")
	}
	m := w.importer
	if !w.seen[at.Row] {
		w.seen[at.Row] = true
		m.rows++
		if m.rows%2048 == 0 {
			m.progress(m.reader.position)
		}
	}
	return m.book.writeCell(w.sheet, at.Row, at.Col, cell)
}

func (w *biffWorksheet) readFormula(at Ref, cell Cell, b []byte) error {
	m := w.importer
	if len(b) < 22 || int(bu16(b[20:])) > len(b)-22 {
		return biffError("invalid FORMULA record")
	}
	if b[12] == 0xff && b[13] == 0xff {
		switch b[6] {
		case 0:
			rec, err := m.reader.next()
			if err != nil {
				return err
			}
			// A shared/array formula definition may precede the string result.
			if rec.id == 0x4bc || rec.id == 0x221 {
				if err := w.record(rec); err != nil {
					return err
				}
				rec, err = m.reader.next()
				if err != nil {
					return err
				}
			}
			if rec.id != 0x207 {
				return biffError("missing formula string result")
			}
			parts, err := m.reader.continuations(rec.data)
			if err != nil {
				return err
			}
			seg := biffSegments{chunks: parts}
			value, ok := seg.richString()
			if !ok {
				return biffError("invalid formula string result")
			}
			cell.Value = Value{Kind: String, Str: value}
		case 1:
			cell.Value = biffBoolErr(b[8], 0)
		case 2:
			cell.Value = biffBoolErr(b[8], 1)
		case 3:
			cell.Value = Value{Kind: String}
		}
	} else {
		cell.Value = biffNumber(biffFloat(b[6:14]))
	}
	tokens := b[22 : 22+int(bu16(b[20:]))]
	if len(tokens) == 5 && tokens[0] == 1 {
		anchor := Ref{Row: int(bu16(tokens[1:])), Col: int(bu16(tokens[3:]))}
		w.waiting = append(w.waiting, biffPendingFormula{at, anchor, cell})
		return nil
	}
	if expression, ok := m.formula(tokens, at.Row, at.Col); ok {
		cell.Formula = expression
	} else {
		m.partial = true
	}
	return w.write(at, cell)
}

func (w *biffWorksheet) finish() error {
	m := w.importer
	for _, pending := range w.waiting {
		if err := m.reader.ctx.Err(); err != nil {
			return err
		}
		if expression, ok := m.formula(w.shared[pending.anchor], pending.at.Row, pending.at.Col); ok {
			pending.cell.Formula = expression
		} else {
			m.partial = true
		}
		if err := w.write(pending.at, pending.cell); err != nil {
			return err
		}
	}
	for id, note := range w.notes {
		if value, ok := w.texts[id]; ok && note.at.Col <= 255 {
			if err := m.book.file.AddComment(w.sheet.name, excelize.Comment{Cell: FormatRef(note.at), Author: note.author, Text: value}); err != nil {
				m.partial = true
			}
		}
	}
	w.importPictures()
	return nil
}

func biffBoolErr(value, isError byte) Value {
	if isError != 0 {
		return Value{Kind: Error, Str: biffErrorText(value)}
	}
	return Value{Kind: Bool, Bool: value != 0}
}

func biffFloat(b []byte) float64 { return math.Float64frombits(biffOrder.Uint64(b)) }
