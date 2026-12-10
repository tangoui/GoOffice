package legacydoc

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"onepage-office/internal/core/ooxml/docx"
)

func prop8(out []byte, id uint16, value byte) []byte {
	return append(order.AppendUint16(out, id), value)
}

func prop16(out []byte, id uint16, value int) []byte {
	return order.AppendUint16(order.AppendUint16(out, id), uint16(value))
}

func prop32(out []byte, id uint16, value uint32) []byte {
	return order.AppendUint32(order.AppendUint16(out, id), value)
}

func paragraphProperties(p docx.ParaProps) []byte {
	var out []byte
	aligns := []docx.Align{"left", "center", "right", "both", "distribute"}
	if i := slices.Index(aligns, p.Align); i >= 0 {
		out = prop8(out, 0x2403, byte(i))
	}
	if p.KeepNext {
		out = prop8(out, 0x2406, 1)
	}
	if p.PageBreakBefore {
		out = prop8(out, 0x2407, 1)
	}
	for _, property := range []struct {
		id    uint16
		value int
	}{
		{0x840e, p.IndentRightTwips}, {0x840f, p.IndentLeftTwips}, {0x8411, p.IndentFirstTwips},
		{0xa413, p.SpacingBeforeTwips}, {0xa414, p.SpacingAfterTwips},
	} {
		if property.value != 0 {
			out = prop16(out, property.id, clampSigned(property.value))
		}
	}
	if p.Line > 0 {
		line, mode := clampSigned(p.Line), uint16(0)
		switch p.LineRule {
		case "exact":
			line = -line
		case "", "auto":
			mode = 1
		}
		out = prop32(out, 0x6412, uint32(uint16(line))|uint32(mode)<<16)
	}
	if p.OutlineSet {
		out = prop8(out, 0x2640, byte(max(0, min(9, p.OutlineLevel))))
	}
	if p.WidowControl != nil {
		out = prop8(out, 0x2431, wordBool(*p.WidowControl))
	}
	if len(p.TabStopsTwips) > 0 {
		stops := min(64, len(p.TabStopsTwips))
		out = order.AppendUint16(out, 0xc60d)
		out = append(out, byte(2+3*stops), 0, byte(stops))
		for _, n := range p.TabStopsTwips[:stops] {
			out = order.AppendUint16(out, uint16(clampSigned(n)))
		}
		out = append(out, make([]byte, stops)...)
	}
	return out
}

func (w *wordExport) characterProperties(p docx.RunProps) []byte {
	var out []byte
	if id := w.style[p.StyleID]; id != 0 {
		out = prop16(out, 0x4a30, int(id))
	}
	for _, flag := range []struct {
		id      uint16
		on, off bool
	}{
		{0x0835, p.Bold, p.BoldOff}, {0x0836, p.Italic, p.ItalicOff}, {0x0837, p.Strike, p.StrikeOff},
		{0x083a, p.SmallCaps, p.SmallCapsOff}, {0x083c, p.Hidden, p.HiddenOff},
	} {
		if flag.on || flag.off {
			out = prop8(out, flag.id, wordBool(flag.on && !flag.off))
		}
	}
	if p.SizeHalfPt > 0 {
		out = prop16(out, 0x4a43, max(2, min(3276, p.SizeHalfPt)))
	}
	if p.FontASCII != "" {
		id := w.font(p.FontASCII)
		out = prop16(out, 0x4a4f, id)
		out = prop16(out, 0x4a51, id)
	}
	if p.FontEastAsia != "" {
		out = prop16(out, 0x4a50, w.font(p.FontEastAsia))
	}
	if p.SpacingTwips != 0 {
		out = prop16(out, 0x8840, clampSigned(p.SpacingTwips))
	}
	if p.Underline != "" {
		i := slices.Index([]string{"none", "single", "words", "double", "dotted"}, p.Underline)
		out = prop8(out, 0x2a3e, byte(max(0, i)))
	}
	if p.VertAlign != "" {
		i := slices.Index([]string{"baseline", "superscript", "subscript"}, p.VertAlign)
		out = prop8(out, 0x2a48, byte(max(0, i)))
	}
	if n, err := strconv.ParseUint(strings.TrimPrefix(p.Color, "#"), 16, 24); err == nil {
		rgb := uint32(n)
		out = prop32(out, 0x6870, (rgb>>16)|rgb&0xff00|(rgb&0xff)<<16)
	}
	if i := slices.Index(wordHighlights, p.Highlight); i > 0 {
		out = prop8(out, 0x2a0c, byte(i))
	}
	return out
}

var wordHighlights = []string{"none", "black", "blue", "cyan", "green", "magenta", "red", "yellow", "white",
	"darkBlue", "darkCyan", "darkGreen", "darkMagenta", "darkRed", "darkYellow", "darkGray", "lightGray"}

func (w *wordExport) font(name string) int {
	if i := slices.Index(w.fonts, name); i >= 0 {
		return i
	}
	w.fonts = append(w.fonts, name)
	return len(w.fonts) - 1
}

func (w *wordExport) fontTable() []byte {
	out := prop16(nil, uint16(len(w.fonts)), 0)
	for _, name := range w.fonts {
		chars := utf16.Encode([]rune(name))
		chars = chars[:min(len(chars), 100)]
		record := make([]byte, 40)
		record[1] = 0x06
		order.PutUint16(record[2:], 400)
		for _, ch := range chars {
			record = order.AppendUint16(record, ch)
		}
		record = order.AppendUint16(record, 0)
		record[0] = byte(len(record) - 1)
		out = append(out, record...)
	}
	return out
}

func (w *wordExport) styleSheet() ([]byte, error) {
	styles := w.doc.Styles
	normal := docx.Style{Name: "Normal", Kind: "paragraph"}
	var ids []string
	if styles != nil {
		normal.Paragraph, normal.Run = styles.Paragraph, styles.Run
		for _, id := range slices.Sorted(maps.Keys(styles.ByID)) {
			if kind := styles.ByID[id].Kind; kind == "paragraph" || kind == "character" {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) >= 0x0ffe-15 {
		return nil, fmt.Errorf("文档样式数量超过 .doc 容量")
	}
	for i, id := range ids {
		w.style[id] = uint16(i + 15)
	}
	if styles != nil && styles.DefaultParagraph != "" {
		// The document's default style supplies implicit paragraph formatting.
		if def, ok := styles.ByID[styles.DefaultParagraph]; ok {
			w.style[""] = w.style[styles.DefaultParagraph]
			if normal.Run.FontASCII == "" {
				normal.Run.FontASCII = def.Run.FontASCII
			}
		}
	}
	out := make([]byte, 20)
	order.PutUint16(out, 18)
	order.PutUint16(out[2:], uint16(len(ids)+15))
	order.PutUint16(out[4:], 10)
	order.PutUint16(out[6:], 1)
	order.PutUint16(out[8:], 0x005b)
	order.PutUint16(out[10:], 15)
	if normal.Run.FontASCII != "" {
		order.PutUint16(out[14:], uint16(w.font(normal.Run.FontASCII)))
	}
	out = append(out, w.styleDefinition(normal, 0, 0, 0xfff, 0)...)
	out = append(out, make([]byte, 28)...)
	for _, id := range ids {
		style := styles.ByID[id]
		parent := uint16(0)
		if parentID, ok := w.style[style.BasedOn]; style.BasedOn != "" && ok && parentID != w.style[id] {
			parent = parentID
		} else if style.Kind == "character" {
			parent = 0xfff
		}
		out = append(out, w.styleDefinition(style, w.style[id], 0x0ffe, parent, w.style[style.Next])...)
	}
	return out, nil
}

func (w *wordExport) styleDefinition(style docx.Style, index, builtin, parent, next uint16) []byte {
	kind, fields := uint16(1), uint16(2)
	if style.Kind == "character" {
		kind, fields = 2, 1
	}
	body := make([]byte, 10)
	order.PutUint16(body, builtin)
	order.PutUint16(body[2:], parent<<4|kind)
	order.PutUint16(body[4:], next<<4|fields)
	name := style.Name
	if name == "" {
		name = style.ID
	}
	units := utf16.Encode([]rune(name))
	units = units[:min(len(units), 63)]
	body = order.AppendUint16(body, uint16(len(units)))
	for _, ch := range units {
		body = order.AppendUint16(body, ch)
	}
	body = order.AppendUint16(body, 0)
	add := func(data []byte) {
		body = order.AppendUint16(body, uint16(len(data)))
		body = append(body, data...)
		if len(body)%2 != 0 {
			body = append(body, 0)
		}
	}
	if kind == 1 {
		add(append(order.AppendUint16(nil, index), paragraphProperties(style.Paragraph)...))
	}
	add(w.characterProperties(style.Run))
	return append(order.AppendUint16(nil, uint16(len(body))), body...)
}

func clampSigned(n int) int { return max(-32768, min(32767, n)) }

func wordBool(v bool) byte {
	if v {
		return 1
	}
	return 0
}
