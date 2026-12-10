package legacydoc

import (
	"math"
	"sort"
	"unicode/utf16"

	"onepage-office/internal/core/officeart"
	"onepage-office/internal/core/ooxml/docx"
)

func (m *importer) readBody() error {
	positions, items, count := plc(m.tablePart(6), 12)
	sections := make([]docx.Section, 0, max(1, count))
	var blocks []docx.Block
	first := 0
	end := m.lengths[0]
	for i := range count {
		last := int(u32(positions[(i+1)*4:]))
		if last < first || last > end {
			m.partial = true
			break
		}
		section := m.section(u32(items[i*12+2:]))
		contentEnd := last
		if last < end && last > first && m.text[last-1] == 12 {
			contentEnd--
		}
		blocks = append(blocks, m.blocks(first, contentEnd, true)...)
		if last < end {
			if len(blocks) > 0 {
				if _, ok := blocks[len(blocks)-1].(*docx.Paragraph); !ok {
					blocks = append(blocks, &docx.Paragraph{})
				}
			}
			section.EndBlock = len(blocks)
		}
		sections = append(sections, section)
		first = last
	}
	if first < end || len(sections) == 0 {
		blocks = append(blocks, m.blocks(first, end, true)...)
		sections = append(sections, m.section(math.MaxUint32))
	}
	if err := m.context.Err(); err != nil {
		return err
	}
	if len(blocks) == 0 {
		blocks = append(blocks, &docx.Paragraph{})
	}
	m.doc.ReplaceBlocks(0, len(m.doc.Body), blocks)
	m.doc.SetSections(sections)
	return nil
}

func (m *importer) section(offset uint32) docx.Section {
	s := m.doc.Sections[0]
	s.HeaderRefs, s.FooterRefs = nil, nil
	size := span(m.main, uint64(offset), 2)
	if size == nil {
		return s
	}
	sprms(span(m.main, uint64(offset)+2, uint64(u16(size))), func(op uint16, b []byte) {
		switch op {
		case 0x3009:
			if b[0] < 5 {
				s.BreakType = [...]string{"continuous", "nextColumn", "nextPage", "evenPage", "oddPage"}[b[0]]
			}
		case 0x300a:
			s.TitlePg = b[0] != 0
		case 0x500b:
			s.Cols = min(45, int(u16(b))+1)
		case 0x900c:
			s.ColumnGapTwips = max(0, i16(b))
		case 0xb017:
			s.HeaderTwips = int(u16(b))
		case 0xb018:
			s.FooterTwips = int(u16(b))
		case 0x301d:
			s.Landscape = b[0] == 2
		case 0xb01f:
			s.PageWTwips = max(1, int(u16(b)))
		case 0xb020:
			s.PageHTwips = max(1, int(u16(b)))
		case 0xb021:
			s.Margins[3] = int(u16(b))
		case 0xb022:
			s.Margins[1] = int(u16(b))
		case 0x9023:
			s.Margins[0] = max(0, i16(b))
		case 0x9024:
			s.Margins[2] = max(0, i16(b))
		}
	})
	return s
}

func (m *importer) readNotes(refPair, txtPair, base, length int, endnote bool) {
	if length == 0 {
		return
	}
	refs, _, n := plc(m.tablePart(refPair), 2)
	positions, _, texts := plc(m.tablePart(txtPair), 0)
	for i := range min(n, texts) {
		first, last := int(u32(positions[i*4:])), int(u32(positions[(i+1)*4:]))
		if first < 0 || last < first || last > length || int(u32(refs[i*4:])) >= m.lengths[0] {
			m.partial = true
			continue
		}
		id := i + 1
		m.notes[int(u32(refs[i*4:]))] = docx.FootnoteRef{ID: id, Endnote: endnote}
		m.doc.SetNote(id, endnote, m.blocks(base+first, base+last, false))
	}
}

func (m *importer) readHeaders() {
	positions, _, count := plc(m.tablePart(11), 0)
	base := m.lengths[0] + m.lengths[1]
	var previous [6]string
	for i := range m.doc.Sections {
		section := &m.doc.Sections[i]
		for j, where := range [...]string{"even", "default", "even", "default", "first", "first"} {
			story := 6 + i*6 + j
			if story >= count-1 {
				break
			}
			first, last := int(u32(positions[story*4:])), int(u32(positions[(story+1)*4:]))
			if first < 0 || last < first || last > m.lengths[2] {
				m.partial = true
				continue
			}
			footer := j == 2 || j == 3 || j == 5
			if first < last {
				last = trimGuard(m.text, base+first, base+last)
				if err := m.doc.SetHeaderFooter(i, where, footer, m.blocks(base+first, last, false)); err != nil {
					m.partial = true
					continue
				}
				if footer {
					previous[j] = section.FooterRefs[where]
				} else {
					previous[j] = section.HeaderRefs[where]
				}
			} else if previous[j] != "" {
				if footer {
					if section.FooterRefs == nil {
						section.FooterRefs = make(map[string]string)
					}
					section.FooterRefs[where] = previous[j]
				} else {
					if section.HeaderRefs == nil {
						section.HeaderRefs = make(map[string]string)
					}
					section.HeaderRefs[where] = previous[j]
				}
			}
		}
	}
}

func (m *importer) blocks(first, last int, body bool) []docx.Block {
	var out []docx.Block
	var table *docx.Table
	var row docx.Row
	var cell docx.TableCell
	var fields []bool
	nextProgress := first + 8192
	finishCell := func() {
		if len(cell.Blocks) > 0 {
			row.Cells = append(row.Cells, cell)
			cell = docx.TableCell{}
		}
	}
	finishRow := func() {
		finishCell()
		if len(row.Cells) > 0 {
			table.Rows = append(table.Rows, row)
			row = docx.Row{}
		}
	}
	finishTable := func() {
		if table != nil {
			finishRow()
			if len(table.Rows) > 0 {
				out = append(out, table)
			}
			table = nil
		}
	}
	for cp := first; cp < last; {
		if err := m.context.Err(); err != nil {
			return nil
		}
		end := cp
		for end < last && m.text[end] != '\r' && m.text[end] != 7 {
			end++
		}
		next := min(end+1, last)
		fc := m.offset(min(end, last-1))
		r, _ := formatAt(m.pap, fc)
		pap := m.paragraph(r.style, r.sprms)
		if pap.depth > 1 {
			m.partial = true
		}
		if pap.table || pap.depth != 0 || (end < last && m.text[end] == 7) {
			if table == nil {
				table = &docx.Table{Props: docx.TableProps{WidthType: "auto"}}
			}
			if pap.row {
				if len(pap.grid) > len(table.Grid) {
					table.Grid = pap.grid
				}
				row.Header = pap.header
				finishRow()
			} else {
				cell.Blocks = append(cell.Blocks, m.makeParagraph(cp, end, pap.props, &fields, body))
				if pap.cell || end < last && m.text[end] == 7 {
					finishCell()
				}
			}
		} else {
			finishTable()
			out = append(out, m.makeParagraph(cp, end, pap.props, &fields, body))
		}
		cp = next
		if body && cp >= nextProgress {
			m.report(25 + 70*cp/max(1, m.lengths[0]))
			nextProgress = cp + 8192
		}
	}
	finishTable()
	return out
}

func (m *importer) makeParagraph(first, last int, props docx.ParaProps, fields *[]bool, body bool) *docx.Paragraph {
	paragraph := &docx.Paragraph{Props: props}
	var visible []uint16
	var format characterFormat
	hidden := 0
	for _, result := range *fields {
		if !result {
			hidden++
		}
	}
	flush := func() {
		if len(visible) != 0 {
			paragraph.Inlines = append(paragraph.Inlines, &docx.Run{Text: string(utf16.Decode(visible)), Props: format.props})
			visible = visible[:0]
		}
	}
	for cp := first; cp < last; {
		i := sort.Search(len(m.pieces), func(i int) bool { return m.pieces[i].last > cp })
		piece := m.pieces[i]
		fc := piece.offset + (cp-piece.first)*piece.stride
		run, upcoming := formatAt(m.chap, fc)
		end := min(last, piece.last)
		if run.end > fc {
			end = min(end, cp+(run.end-fc+piece.stride-1)/piece.stride)
		} else if upcoming < len(m.chap) {
			end = min(end, cp+(m.chap[upcoming].start-fc+piece.stride-1)/piece.stride)
		}
		format = m.character(run.sprms)
		for ; cp < end; cp++ {
			ch := m.text[cp]
			switch ch {
			case 0x13:
				*fields = append(*fields, false)
				hidden++
			case 0x14:
				if n := len(*fields); n != 0 && !(*fields)[n-1] {
					(*fields)[n-1] = true
					hidden--
				}
			case 0x15:
				if n := len(*fields); n != 0 {
					if !(*fields)[n-1] {
						hidden--
					}
					*fields = (*fields)[:n-1]
				}
			default:
				if hidden != 0 {
					continue
				}
				switch ch {
				case 1:
					if !format.binary && format.picture >= 0 {
						flush()
						if pic := m.picture(format.picture); pic != nil && body {
							paragraph.Inlines = append(paragraph.Inlines, pic)
						} else {
							m.partial = true
						}
					}
				case 2:
					if note, ok := m.notes[cp]; ok && body {
						flush()
						paragraph.Inlines = append(paragraph.Inlines, &note)
					}
				case 8:
					m.partial = true
				case '\t':
					visible = append(visible, '\t')
				case '\v':
					visible = append(visible, '\n')
				case '\f':
					flush()
					paragraph.Inlines = append(paragraph.Inlines, &docx.Run{Text: "\n", BreakTypes: map[int]string{0: "page"}})
				case 0x1e:
					visible = append(visible, 0x2011)
				case 0x1f:
					visible = append(visible, 0x00ad)
				default:
					if ch >= 32 {
						visible = append(visible, ch)
					}
				}
			}
		}
		flush()
	}
	return paragraph
}

func (m *importer) picture(offset int) *docx.Image {
	header := span(m.data, uint64(offset), 68)
	if header == nil || u16(header[4:]) != 68 {
		return nil
	}
	raw := span(m.data, uint64(offset), uint64(u32(header)))
	if len(raw) < 68 {
		return nil
	}
	start := 68
	if u16(header[6:]) == 0x66 && start < len(raw) {
		start += 1 + int(raw[start])
	}
	if start >= len(raw) {
		return nil
	}
	picture := officeart.EmbeddedPicture(raw[start:])
	if picture.Data == nil {
		return nil
	}
	w := max(1, int64(i16(header[28:]))*int64(u16(header[32:]))*635/1000)
	h := max(1, int64(i16(header[30:]))*int64(u16(header[34:]))*635/1000)
	id := m.doc.AddImage(picture.Data, picture.Ext)
	if id == "" {
		return nil
	}
	return &docx.Image{RelID: id, WidthEMU: w, HeightEMU: h}
}
