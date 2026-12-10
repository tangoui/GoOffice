package legacydoc

import (
	"fmt"
	"sort"
	"strings"

	"onepage-office/internal/core/ooxml/docx"
)

type formatRun struct {
	start, end int
	style      int
	sprms      []byte
}

func (m *importer) formatRuns(pair int, paragraph bool) []formatRun {
	_, entries, count := plc(m.tablePart(pair), 4)
	var out []formatRun
	for i := range count {
		fkp := span(m.main, uint64(u32(entries[i*4:])&0x3fffff)*512, 512)
		if fkp == nil {
			m.partial = true
			continue
		}
		n, stride := int(fkp[511]), 1
		if paragraph {
			stride = 13
		}
		offsets := 4 * (n + 1)
		if offsets+n*stride > 511 {
			m.partial = true
			continue
		}
		for j := range n {
			a, b := int(u32(fkp[4*j:])), int(u32(fkp[4*(j+1):]))
			if b <= a {
				continue
			}
			entry := formatRun{start: a, end: b}
			at := int(fkp[offsets+j*stride]) * 2
			if at >= offsets+n*stride && at < 511 {
				size := int(fkp[at])
				at++
				if paragraph {
					if size != 0 {
						size = size*2 - 1
					} else if at < 511 {
						size = int(fkp[at]) * 2
						at++
					}
				}
				if at+size <= 511 {
					entry.sprms = fkp[at : at+size]
					if paragraph && size >= 2 {
						entry.style = int(u16(entry.sprms))
						entry.sprms = entry.sprms[2:]
					}
				}
			}
			out = append(out, entry)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}

func formatAt(runs []formatRun, fc int) (formatRun, int) {
	n := sort.Search(len(runs), func(i int) bool { return runs[i].start > fc })
	if n > 0 && fc < runs[n-1].end {
		return runs[n-1], n
	}
	return formatRun{}, n
}

func sprms(b []byte, apply func(uint16, []byte)) {
	for len(b) >= 2 {
		op := u16(b)
		b = b[2:]
		n := [...]int{1, 1, 2, 4, 2, 2, -1, 3}[op>>13]
		if n == -1 {
			if len(b) == 0 {
				return
			}
			switch {
			case op == 0xd608 || op == 0xd606:
				if len(b) < 2 || u16(b) == 0 {
					return
				}
				n, b = int(u16(b))-1, b[2:]
			case op == 0xc615 && b[0] == 255:
				if len(b) < 2 || len(b) < 3+4*int(b[1]) {
					return
				}
				at := 2 + 4*int(b[1])
				n = at + 1 + 3*int(b[at])
			default:
				n, b = int(b[0]), b[1:]
			}
		}
		if len(b) < n {
			return
		}
		apply(op, b[:n])
		b = b[n:]
	}
}

func readFonts(data []byte) []string {
	if len(data) < 4 {
		return nil
	}
	count := int(u16(data))
	data = data[4:]
	if count == 0xffff && len(data) >= 2 {
		count = int(u16(data))
		data = data[2:]
	}
	fonts := make([]string, 0, min(count, len(data)/40))
	for i := 0; i < count && len(data) >= 40; i++ {
		size := int(data[0]) + 1
		if size < 40 || size > len(data) {
			break
		}
		fonts = append(fonts, wide(trimWideNUL(data[40:size])))
		data = data[size:]
	}
	return fonts
}

func styleID(index int) string { return fmt.Sprintf("Legacy%d", index) }

func (m *importer) readStyles() {
	raw := m.tablePart(1)
	if len(raw) < 6 {
		return
	}
	header := int(u16(raw))
	if header < 4 || header+2 > len(raw) {
		m.partial = true
		return
	}
	count, base := int(u16(raw[2:])), int(u16(raw[4:]))
	raw = raw[2+header:]
	if base < 10 {
		return
	}
	styles := make(map[int]docx.Style)
	for i := 0; i < count && len(raw) >= 2; i++ {
		n := int(u16(raw))
		raw = raw[2:]
		if n > len(raw) {
			m.partial = true
			break
		}
		b := raw[:n]
		raw = raw[n:]
		if n < base+4 {
			continue
		}
		nameLen := int(u16(b[base:])) * 2
		if nameLen+base+4 > n {
			continue
		}
		style := docx.Style{ID: styleID(i), Name: strings.SplitN(wide(b[base+2:base+2+nameLen]), ",", 2)[0]}
		kind, parent, next := u16(b[2:])&15, int(u16(b[2:])>>4), int(u16(b[4:])>>4)
		if parent != 0xfff && parent != i {
			style.BasedOn = styleID(parent)
		}
		if next != 0xfff {
			style.Next = styleID(next)
		}
		upx := b[base+4+nameLen:]
		switch kind {
		case 1:
			style.Kind = "paragraph"
			paragraph, rest := nextUPX(upx)
			if len(paragraph) >= 2 {
				style.Paragraph = m.paragraph(0xfff, paragraph[2:]).props
			}
			character, _ := nextUPX(rest)
			style.Run = m.character(character).props
		case 2:
			style.Kind = "character"
			character, _ := nextUPX(upx)
			style.Run = m.character(character).props
		default:
			continue
		}
		styles[i] = style
	}
	for _, style := range styles {
		m.doc.EnsureStyle(style)
	}
	if _, ok := styles[0]; ok {
		m.doc.Styles.DefaultParagraph = styleID(0)
	}
}

func nextUPX(data []byte) ([]byte, []byte) {
	if len(data) < 2 {
		return nil, nil
	}
	n := int(u16(data))
	padded := n + n%2 + 2
	if padded > len(data) {
		return nil, nil
	}
	return data[2 : n+2], data[padded:]
}

type characterFormat struct {
	props   docx.RunProps
	picture int
	binary  bool
}

func (m *importer) character(raw []byte) characterFormat {
	f := characterFormat{picture: -1}
	p := &f.props
	toggle := func(v byte, on, off *bool) {
		switch v {
		case 0:
			*on, *off = false, true
		case 1:
			*on, *off = true, false
		}
	}
	sprms(raw, func(op uint16, b []byte) {
		switch op {
		case 0x6a03:
			f.picture = int(u32(b))
		case 0x0806:
			f.binary = b[0] != 0
		case 0x4a30:
			p.StyleID = styleID(int(u16(b)))
		case 0x0835:
			toggle(b[0], &p.Bold, &p.BoldOff)
		case 0x0836:
			toggle(b[0], &p.Italic, &p.ItalicOff)
		case 0x0837:
			toggle(b[0], &p.Strike, &p.StrikeOff)
		case 0x083a:
			toggle(b[0], &p.SmallCaps, &p.SmallCapsOff)
		case 0x083c:
			toggle(b[0], &p.Hidden, &p.HiddenOff)
		case 0x8840:
			p.SpacingTwips = i16(b)
		case 0x2a0c:
			if int(b[0]) < len(wordHighlights) {
				p.Highlight = wordHighlights[b[0]]
			}
		case 0x2a3e:
			styles := [...]string{"none", "single", "words", "double", "dotted"}
			if int(b[0]) < len(styles) {
				p.Underline = styles[b[0]]
			}
		case 0x2a42:
			const colors = "auto 000000 0000FF 00FFFF 00FF00 FF00FF FF0000 FFFF00 FFFFFF 000080 008080 008000 800080 800000 808000 808080 C0C0C0"
			palette := strings.Fields(colors)
			if int(b[0]) < len(palette) {
				p.Color = palette[b[0]]
			}
		case 0x6870:
			if b[3] == 0 {
				p.Color = fmt.Sprintf("%02X%02X%02X", b[0], b[1], b[2])
			}
		case 0x4a43:
			p.SizeHalfPt = int(u16(b))
		case 0x2a48:
			if b[0] == 1 {
				p.VertAlign = "superscript"
			} else if b[0] == 2 {
				p.VertAlign = "subscript"
			}
		case 0x4a4f, 0x4a50:
			f := int(u16(b))
			if f < len(m.fonts) {
				if op == 0x4a4f {
					p.FontASCII = m.fonts[f]
				} else {
					p.FontEastAsia = m.fonts[f]
				}
			}
		}
	})
	return f
}

type paragraphFormat struct {
	props                    docx.ParaProps
	table, row, cell, header bool
	depth                    int
	grid                     []int
}

func (m *importer) paragraph(style int, raw []byte) paragraphFormat {
	f := paragraphFormat{}
	if style != 0xfff {
		f.props.StyleID = styleID(style)
	}
	m.applyParagraph(&f, raw, 0)
	return f
}

func (m *importer) applyParagraph(f *paragraphFormat, raw []byte, depth int) {
	p := &f.props
	sprms(raw, func(op uint16, b []byte) {
		switch op {
		case 0x4600:
			p.StyleID = styleID(int(u16(b)))
		case 0x2403, 0x2461:
			if b[0] < 5 {
				p.Align = [...]docx.Align{"left", "center", "right", "both", "distribute"}[b[0]]
			}
		case 0x2406:
			p.KeepNext = b[0] != 0
		case 0x2407:
			p.PageBreakBefore = b[0] != 0
		case 0x2640:
			p.OutlineLevel, p.OutlineSet = int(b[0]), b[0] < 9
		case 0x2431:
			value := b[0] != 0
			p.WidowControl = &value
		case 0xc60d:
			if len(b) >= 2 {
				add := 1 + int(b[0])*2
				if add < len(b) {
					count := int(b[add])
					if add+1+count*3 <= len(b) {
						for i := range count {
							p.TabStopsTwips = append(p.TabStopsTwips, i16(b[add+1+i*2:]))
						}
					}
				}
			}
		case 0x840e, 0x845d:
			p.IndentRightTwips = i16(b)
		case 0x840f, 0x845e:
			p.IndentLeftTwips = i16(b)
		case 0x8411, 0x8460:
			p.IndentFirstTwips = i16(b)
		case 0x6412:
			p.Line = max(0, i16(b))
			p.LineRule = "auto"
			if u16(b[2:]) == 0 {
				p.LineRule, p.Line = "atLeast", i16(b)
				if p.Line < 0 {
					p.LineRule, p.Line = "exact", -p.Line
				}
			}
		case 0xa413:
			p.SpacingBeforeTwips = int(u16(b))
		case 0xa414:
			p.SpacingAfterTwips = int(u16(b))
		case 0x2416:
			f.table = b[0] != 0
		case 0x2417, 0x244c:
			f.row = b[0] != 0
		case 0x244b:
			f.cell = b[0] != 0
		case 0x6649:
			f.depth = int(u32(b))
		case 0x3404:
			f.header = b[0] != 0
		case 0xd608:
			if len(b) != 0 && int(b[0])*2+3 <= len(b) {
				for i := 0; i < int(b[0]); i++ {
					f.grid = append(f.grid, max(1, i16(b[3+i*2:])-i16(b[1+i*2:])))
				}
			}
		case 0x6646, 0x646b:
			at := uint64(u32(b))
			if count := span(m.data, at, 2); count != nil && depth < 2 {
				m.applyParagraph(f, span(m.data, at+2, uint64(u16(count))), depth+1)
			}
		}
	})
}
