package sheet

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

type biffFormats struct {
	fonts   []*excelize.Font
	numbers map[uint16]string
	palette []string
	xfs     [][]byte
	ids     []int
}

func (f *biffFormats) initialize() {
	f.numbers = make(map[uint16]string)
	f.palette = strings.Fields(
		"000000 FFFFFF FF0000 00FF00 0000FF FFFF00 FF00FF 00FFFF " +
			"000000 FFFFFF FF0000 00FF00 0000FF FFFF00 FF00FF 00FFFF " +
			"800000 008000 000080 808000 800080 008080 C0C0C0 808080 " +
			"9999FF 993366 FFFFCC CCFFFF 660066 FF8080 0066CC CCCCFF " +
			"000080 FF00FF FFFF00 00FFFF 800080 800000 008080 0000FF " +
			"00CCFF CCFFFF CCFFCC FFFF99 99CCFF FF99CC CC99FF FFCC99 " +
			"3366FF 33CCCC 99CC00 FFCC00 FF9900 FF6600 666699 969696 " +
			"003366 339966 003300 333300 993300 993366 333399 333333")
}

func (f *biffFormats) color(index uint16) string {
	if int(index) < len(f.palette) {
		return f.palette[index]
	}
	return ""
}

func (f *biffFormats) record(record biffRecord) {
	b := record.data
	switch record.id {
	case 0x31:
		if len(b) < 16 || len(f.fonts) >= 1024 {
			return
		}
		name, ok := biffShortString(b[14:])
		if !ok {
			return
		}
		flags := bu16(b[2:])
		p := &excelize.Font{Family: name, Size: float64(bu16(b)) / 20, Bold: bu16(b[6:]) >= 700,
			Italic: flags&2 != 0, Strike: flags&8 != 0, ColorIndexed: int(bu16(b[4:]))}
		if b[10] == 1 || b[10] == 0x21 {
			p.Underline = "single"
		} else if b[10] == 2 || b[10] == 0x22 {
			p.Underline = "double"
		}
		if len(f.fonts) == 4 {
			f.fonts = append(f.fonts, nil)
		}
		f.fonts = append(f.fonts, p)
	case 0xe0:
		if len(b) >= 20 && len(f.xfs) < 4096 {
			f.xfs = append(f.xfs, b)
		}
	case 0x41e:
		if len(b) >= 5 {
			s := biffSegments{chunks: [][]byte{b}, pos: 2}
			if format, ok := s.richString(); ok {
				f.numbers[bu16(b)] = format
			}
		}
	case 0x92:
		if len(b) >= 2 {
			for i := 0; i < min(int(bu16(b)), len(f.palette)-8, (len(b)-2)/4); i++ {
				at := 2 + i*4
				f.palette[8+i] = fmt.Sprintf("%02X%02X%02X", b[at], b[at+1], b[at+2])
			}
		}
	}
}

func (f *biffFormats) register(book *Workbook) error {
	f.ids = make([]int, len(f.xfs))
	for i, b := range f.xfs {
		attrs, num := bu16(b[4:]), bu16(b[2:])
		style := &excelize.Style{NumFmt: int(num), Protection: &excelize.Protection{Locked: attrs&1 != 0, Hidden: attrs&2 != 0}}
		if number, ok := f.numbers[num]; ok {
			style.NumFmt, style.CustomNumFmt = 0, &number
		}
		if index := int(bu16(b)); index < len(f.fonts) && f.fonts[index] != nil {
			font := *f.fonts[index]
			font.Color = f.color(uint16(font.ColorIndexed))
			font.ColorIndexed = 0
			style.Font = &font
		}
		horizontal := [...]string{"general", "left", "center", "right", "fill", "justify", "centerContinuous", "distributed"}
		vertical := [...]string{"top", "center", "bottom", "justify", "distributed", "bottom", "bottom", "bottom"}
		style.Alignment = &excelize.Alignment{Horizontal: horizontal[b[6]&7], Vertical: vertical[(b[6]>>4)&7],
			WrapText: b[6]&8 != 0, Indent: int(b[8] & 15), ShrinkToFit: b[8]&16 != 0}
		switch {
		case b[7] <= 90:
			style.Alignment.TextRotation = int(b[7])
		case b[7] <= 180:
			style.Alignment.TextRotation = 90 - int(b[7])
		}
		line, area := bu32(b[10:]), bu32(b[14:])
		borderColors := [...]uint16{uint16(line>>16) & 0x7f, uint16(line>>23) & 0x7f, uint16(area) & 0x7f, uint16(area>>7) & 0x7f}
		for j, name := range borderNames {
			value := int(line>>(4*j)) & 15
			if value > 0 && value <= 13 {
				color := f.color(borderColors[j])
				if color == "" {
					color = "000000"
				}
				style.Border = append(style.Border, excelize.Border{Type: name, Style: value, Color: color})
			}
		}
		if pattern := int(area >> 26); pattern >= 1 && pattern <= 18 {
			if color := f.color(bu16(b[18:]) & 0x7f); color != "" {
				style.Fill = excelize.Fill{Type: "pattern", Pattern: pattern, Color: []string{color}}
			}
		}
		id, err := book.file.NewStyle(style)
		if err != nil {
			continue
		}
		f.ids[i] = id
	}
	return nil
}

func (f *biffFormats) id(raw uint16) int {
	if int(raw) < len(f.ids) {
		return f.ids[raw]
	}
	return 0
}
