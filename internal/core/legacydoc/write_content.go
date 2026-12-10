package legacydoc

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"math"

	"onepage-office/internal/core/ooxml/docx"
)

func (w *wordExport) table(table *docx.Table) error {
	for _, row := range table.Rows {
		if len(row.Cells) == 0 || len(row.Cells) > 63 {
			return fmt.Errorf("每个 .doc 表格行须包含 1 至 63 个单元格")
		}
		widths := make([]int, 0, len(row.Cells))
		column := 0
		for _, cell := range row.Cells {
			span := max(1, cell.GridSpan)
			if span > 63 || cell.VMerge != "" {
				return fmt.Errorf("复杂合并单元格请另存为 .docx")
			}
			width := 0
			for range span {
				n := 1440
				if column < len(table.Grid) {
					n = table.Grid[column]
				}
				width += max(1, min(31680, n))
				column++
			}
			widths = append(widths, width)
			if len(cell.Blocks) == 0 {
				if err := w.paragraph(&docx.Paragraph{}, 7, true); err != nil {
					return err
				}
			}
			for i, child := range cell.Blocks {
				p, ok := child.(*docx.Paragraph)
				if !ok {
					return fmt.Errorf("嵌套表格请另存为 .docx")
				}
				mark := uint16(13)
				if i == len(cell.Blocks)-1 {
					mark = 7
				}
				if err := w.paragraph(p, mark, true); err != nil {
					return err
				}
			}
		}
		start := w.fc()
		w.appendChars([]uint16{7}, nil)
		props := prop8([]byte{0, 0}, 0x2416, 1)
		props = prop8(props, 0x2417, 1)
		props = prop32(props, 0x6649, 1)
		props = prop16(props, 0x9602, 108) // Half the default inter-cell spacing.
		if row.Header {
			props = prop8(props, 0x3404, 1)
		}
		grid := []byte{byte(len(widths))}
		x := clampSigned(table.Props.IndentTwips)
		grid = order.AppendUint16(grid, uint16(x))
		for _, width := range widths {
			x += width
			if x > math.MaxInt16 {
				return fmt.Errorf("表格宽度超过 .doc 格式容量")
			}
			grid = order.AppendUint16(grid, uint16(x))
		}
		for _, width := range widths {
			tc := make([]byte, 20)
			order.PutUint16(tc, 3<<9) // ftsWidth = twips.
			order.PutUint16(tc[2:], uint16(width))
			if len(table.Props.Borders) == 0 {
				// A visible grid is the default for imported and new tables.
				for i := range 4 {
					tc[4+i*4], tc[5+i*4] = 4, 1
				}
			}
			grid = append(grid, tc...)
		}
		props = order.AppendUint16(props, 0xd608)
		props = order.AppendUint16(props, uint16(len(grid)+1))
		props = append(props, grid...)
		w.finishParagraph(start, props)
	}
	return nil
}

func (w *wordExport) sections(main *[]byte, sections []exportSection) []byte {
	positions := order.AppendUint32(nil, 0)
	var entries []byte
	for _, section := range sections {
		s := section.settings
		positions = order.AppendUint32(positions, uint32(section.end))
		entry := make([]byte, 12)
		order.PutUint32(entry[2:], uint32(len(*main)))
		order.PutUint32(entry[8:], math.MaxUint32)
		entries = append(entries, entry...)
		kind := byte(2)
		for i, name := range []string{"continuous", "nextColumn", "nextPage", "evenPage", "oddPage"} {
			if s.BreakType == name {
				kind = byte(i)
			}
		}
		props := prop8(nil, 0x3009, kind)
		props = prop8(props, 0x300a, wordBool(s.TitlePg))
		props = prop8(props, 0x301d, wordBool(s.Landscape)+1)
		props = prop16(props, 0x500b, max(0, min(44, s.Cols-1)))
		if s.ColumnGapTwips > 0 {
			props = prop16(props, 0x900c, clampSigned(s.ColumnGapTwips))
		}
		for _, field := range []struct {
			id    uint16
			value int
		}{
			{0xb017, s.HeaderTwips}, {0xb018, s.FooterTwips},
			{0xb021, s.Margins[3]}, {0xb022, s.Margins[1]}, {0x9023, s.Margins[0]}, {0x9024, s.Margins[2]},
		} {
			props = prop16(props, field.id, clampSigned(field.value))
		}
		if s.PageWTwips > 0 {
			props = prop16(props, 0xb01f, max(576, min(31680, s.PageWTwips)))
		}
		if s.PageHTwips > 0 {
			props = prop16(props, 0xb020, max(576, min(31680, s.PageHTwips)))
		}
		*main = order.AppendUint16(*main, uint16(len(props)))
		*main = append(*main, props...)
	}
	return append(positions, entries...)
}

func (w *wordExport) headers(sections []exportSection) ([]byte, error) {
	if len(w.doc.Headers) == 0 && len(w.doc.Footers) == 0 {
		return nil, nil
	}
	base := len(w.chars)
	positions := make([]byte, 6*4)
	for _, section := range sections {
		s := section.settings
		for i, name := range []string{"even", "default", "even", "default", "first", "first"} {
			positions = order.AppendUint32(positions, uint32(len(w.chars)-base))
			content := w.doc.Headers[s.HeaderRefs[name]]
			if i == 2 || i == 3 || i == 5 {
				content = w.doc.Footers[s.FooterRefs[name]]
			}
			if len(content) == 0 {
				continue
			}
			for _, b := range content {
				if err := w.block(b); err != nil {
					return nil, err
				}
			}
			start := w.fc()
			w.appendChars([]uint16{13}, nil)
			w.finishParagraph(start, nil)
		}
	}
	length := len(w.chars) - base
	positions = order.AppendUint32(positions, uint32(length))
	if length == 0 {
		return nil, nil
	}
	start := w.fc()
	w.appendChars([]uint16{13}, nil)
	w.finishParagraph(start, nil)
	return order.AppendUint32(positions, uint32(length+1)), nil
}

func (w *wordExport) image(image *docx.Image) error {
	if image.Floating || image.SmartArt != nil || image.Crop != [4]int{} {
		return fmt.Errorf("浮动图片、裁剪图片或 SmartArt 请另存为 .docx")
	}
	data := w.doc.ImageData(image)
	var typ, instance uint16
	var kind byte
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		typ, instance, kind = 0xf01e, 0x6e0, 6
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		typ, instance, kind = 0xf01d, 0x46a, 5
	default:
		return fmt.Errorf("嵌入图片须为 PNG 或 JPEG 才能写入 .doc")
	}
	if len(data) > math.MaxInt32-len(w.data)-256 {
		return fmt.Errorf("嵌入图片超过 .doc 容量")
	}
	w.hasPictures = true
	offset := uint32(len(w.data))
	var header [68]byte
	order.PutUint16(header[4:], 68)
	order.PutUint16(header[6:], 0x0064)
	order.PutUint16(header[28:], wordPictureSize(image.WidthEMU))
	order.PutUint16(header[30:], wordPictureSize(image.HeightEMU))
	order.PutUint16(header[32:], 1000)
	order.PutUint16(header[34:], 1000)
	uid := md5.Sum(data)
	blip := make([]byte, 17, len(data)+17)
	copy(blip, uid[:])
	blip[16] = 0xff
	blip = wordDrawingRecord(typ, instance<<4, append(blip, data...))
	bse := make([]byte, 36, len(blip)+36)
	bse[0], bse[1], bse[18] = kind, kind, 0xff
	copy(bse[2:], uid[:])
	order.PutUint32(bse[20:], uint32(len(blip)))
	order.PutUint32(bse[24:], 1)
	order.PutUint32(bse[28:], math.MaxUint32)
	bse = wordDrawingRecord(0xf007, uint16(kind)<<4|2, append(bse, blip...))
	shape := make([]byte, 8)
	order.PutUint32(shape, 1025+uint32(len(w.chp)))
	order.PutUint32(shape[4:], 0x0a00)
	options := prop32(nil, 0x4104, 1)
	shape = wordDrawingRecord(0xf00a, 75<<4|2, shape)
	shape = append(shape, wordDrawingRecord(0xf00b, 0x0013, options)...)
	shape = wordDrawingRecord(0xf004, 15, shape)
	order.PutUint32(header[:], uint32(len(header)+len(shape)+len(bse)))
	w.data = append(w.data, header[:]...)
	w.data = append(w.data, shape...)
	w.data = append(w.data, bse...)
	w.appendChars([]uint16{1}, prop32(prop8(nil, 0x0855, 1), 0x6a03, offset))
	return nil
}

func wordDrawingRecord(id, options uint16, payload []byte) []byte {
	b := order.AppendUint16(nil, options)
	b = order.AppendUint16(b, id)
	b = order.AppendUint32(b, uint32(len(payload)))
	return append(b, payload...)
}

func wordPictureSize(emu int64) uint16 {
	return uint16(max(15, min(31680, (emu+317)/635)))
}
