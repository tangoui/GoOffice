package textformat

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"image"
	"strconv"
	"strings"
	"unicode/utf16"

	"onepage-office/internal/core/ooxml/docx"
)

type rtfWriter struct {
	body                  strings.Builder
	fonts, colors         map[string]int
	fontOrder, colorOrder []string
}

func EncodeRTF(doc *docx.Document) []byte {
	w := rtfWriter{fonts: map[string]int{"Arial": 0}, colors: map[string]int{}, fontOrder: []string{"Arial"}}
	w.blocks(doc, doc.Body, false)
	var out strings.Builder
	out.WriteString(`{\rtf1\ansi\ansicpg1252\deff0\uc1`)
	out.WriteString(`{\fonttbl`)
	for i, name := range w.fontOrder {
		fmt.Fprintf(&out, `{\f%d\fnil `, i)
		writeRTFText(&out, strings.ReplaceAll(name, ";", " "))
		out.WriteString(";}")
	}
	out.WriteString(`}{\colortbl;`)
	for _, color := range w.colorOrder {
		v, _ := strconv.ParseUint(color, 16, 24)
		fmt.Fprintf(&out, `\red%d\green%d\blue%d;`, v>>16, (v>>8)&255, v&255)
	}
	out.WriteString("}\n")
	out.WriteString(w.body.String())
	out.WriteString("}\n")
	return []byte(out.String())
}

func (w *rtfWriter) blocks(doc *docx.Document, blocks []docx.Block, table bool) {
	for _, block := range blocks {
		switch b := block.(type) {
		case *docx.Paragraph:
			w.body.WriteString(`\pard`)
			if table {
				w.body.WriteString(`\intbl`)
			}
			w.paragraph(doc, b)
			w.body.WriteString("\\par\n")
		case *docx.Table:
			for _, row := range b.Rows {
				w.body.WriteString(`\trowd`)
				stop, col := 0, 0
				for _, cell := range row.Cells {
					for range max(1, cell.GridSpan) {
						width := 1440
						if col < len(b.Grid) && b.Grid[col] > 0 {
							width = b.Grid[col]
						}
						col++
						stop += width
					}
					fmt.Fprintf(&w.body, `\cellx%d`, stop)
				}
				for _, cell := range row.Cells {
					w.body.WriteString(`\intbl`)
					w.blocks(doc, cell.Blocks, true)
					w.body.WriteString(`\cell`)
				}
				w.body.WriteString("\\row\n")
			}
		case *docx.SDT:
			w.blocks(doc, b.Blocks, table)
		}
	}
}

func (w *rtfWriter) paragraph(doc *docx.Document, p *docx.Paragraph) {
	align := map[docx.Align]string{"left": "ql", "center": "qc", "right": "qr", "both": "qj"}[p.Props.Align]
	if align != "" {
		w.body.WriteString("\\" + align)
	}
	for _, a := range []struct {
		key   string
		value int
	}{
		{"li", p.Props.IndentLeftTwips}, {"ri", p.Props.IndentRightTwips}, {"fi", p.Props.IndentFirstTwips},
		{"sb", p.Props.SpacingBeforeTwips}, {"sa", p.Props.SpacingAfterTwips},
	} {
		if a.value != 0 {
			fmt.Fprintf(&w.body, "\\%s%d", a.key, a.value)
		}
	}
	if p.Props.PageBreakBefore {
		w.body.WriteString(`\pagebb`)
	}
	w.body.WriteByte(' ')
	w.inlines(doc, p.Inlines)
}

func (w *rtfWriter) inlines(doc *docx.Document, items []docx.Inline) {
	for _, item := range items {
		switch v := item.(type) {
		case *docx.Run:
			w.body.WriteString(`{\plain`)
			p := v.Props
			if p.FontASCII != "" {
				id, exists := w.fonts[p.FontASCII]
				if !exists {
					id = len(w.fontOrder)
					w.fonts[p.FontASCII] = id
					w.fontOrder = append(w.fontOrder, p.FontASCII)
				}
				fmt.Fprintf(&w.body, `\f%d`, id)
			}
			if p.SizeHalfPt > 0 {
				fmt.Fprintf(&w.body, `\fs%d`, p.SizeHalfPt)
			}
			if p.Bold {
				w.body.WriteString(`\b`)
			}
			if p.Italic {
				w.body.WriteString(`\i`)
			}
			if p.Strike {
				w.body.WriteString(`\strike`)
			}
			if p.Underline != "" && p.Underline != "none" {
				w.body.WriteString(`\ul`)
			}
			if p.VertAlign == "superscript" {
				w.body.WriteString(`\super`)
			} else if p.VertAlign == "subscript" {
				w.body.WriteString(`\sub`)
			}
			if color := w.colorID(p.Color); color != 0 {
				fmt.Fprintf(&w.body, `\cf%d`, color)
			}
			if color := w.colorID(p.Highlight); color != 0 {
				fmt.Fprintf(&w.body, `\highlight%d`, color)
			}
			w.body.WriteByte(' ')
			writeRTFText(&w.body, v.VisibleText())
			w.body.WriteByte('}')
		case *docx.Image:
			w.image(doc, v)
		case *docx.Hyperlink:
			w.inlines(doc, v.Inlines)
		case *docx.Ins:
			w.inlines(doc, v.Inlines)
		case *docx.Field:
			w.inlines(doc, v.Inlines)
		}
	}
}

func (w *rtfWriter) colorID(color string) int {
	color = strings.ToUpper(strings.TrimPrefix(color, "#"))
	if _, err := strconv.ParseUint(color, 16, 24); err != nil || len(color) != 6 {
		return 0
	}
	if id := w.colors[color]; id != 0 {
		return id
	}
	w.colorOrder = append(w.colorOrder, color)
	id := len(w.colorOrder)
	w.colors[color] = id
	return id
}

func (w *rtfWriter) image(doc *docx.Document, img *docx.Image) {
	data := doc.ImageData(img)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") {
		return
	}
	fmt.Fprintf(&w.body, `{\pict\%sblip\picw%d\pich%d\picwgoal%d\pichgoal%d `, format,
		cfg.Width, cfg.Height, max(1, img.WidthEMU/635), max(1, img.HeightEMU/635))
	_, _ = hex.NewEncoder(&w.body).Write(data)
	w.body.WriteByte('}')
}

func writeRTFText(out *strings.Builder, text string) {
	for _, r := range text {
		switch {
		case r == '\\' || r == '{' || r == '}':
			out.WriteByte('\\')
			out.WriteRune(r)
		case r == '\n':
			out.WriteString(`\line `)
		case r == '\t':
			out.WriteString(`\tab `)
		case r >= 32 && r <= 126:
			out.WriteRune(r)
		case r > 0xffff:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(out, `\u%d?\u%d?`, int16(hi), int16(lo))
		case r != '\r':
			fmt.Fprintf(out, `\u%d?`, int16(r))
		}
	}
}
