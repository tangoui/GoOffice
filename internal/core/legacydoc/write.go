package legacydoc

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"unicode/utf16"

	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/ooxml/docx"
)

const wordTextStart = 2048

// Save stages a Word 97 document in the destination directory and publishes
// the complete file atomically.
func Save(ctx context.Context, path string, doc *docx.Document) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".onepage-office-doc-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		if err := f.Chmod(info.Mode().Perm()); err != nil {
			return err
		}
	}
	if err := Write(ctx, f, doc); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

type wordExport struct {
	ctx         context.Context
	doc         *docx.Document
	chars       []uint16
	pap         []exportRun
	chp         []exportRun
	data        []byte
	fonts       []string
	style       map[string]uint16
	hasPictures bool
}

type exportRun struct {
	start, end int // byte offsets in WordDocument
	props      []byte
}

type exportSection struct {
	end      int // CP in the main story
	settings docx.Section
}

type exportWriter struct {
	context.Context
	io.Writer
}

func (w exportWriter) Write(b []byte) (int, error) {
	if err := w.Err(); err != nil {
		return 0, err
	}
	return w.Writer.Write(b)
}

// Write serializes the editable document model to an MS-DOC compound file.
func Write(ctx context.Context, out io.Writer, doc *docx.Document) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if doc == nil {
		return fmt.Errorf("无法保存空文档模型")
	}
	w := wordExport{ctx: ctx, doc: doc, fonts: []string{"Times New Roman"}, style: make(map[string]uint16)}
	styles, err := w.styleSheet()
	if err != nil {
		return err
	}
	sections, err := w.body()
	if err != nil {
		return err
	}
	bodyLength := len(w.chars)
	headers, err := w.headers(sections)
	if err != nil {
		return err
	}
	headerLength := len(w.chars) - bodyLength
	if headerLength != 0 {
		// Subdocument text is followed by one final paragraph mark.
		w.appendChars([]uint16{13}, nil)
		w.finishParagraph(w.chp[len(w.chp)-1].end-2, nil)
	}
	if len(w.chars) > (0x3fffffff-wordTextStart)/2 || len(w.data) > math.MaxInt32 {
		return fmt.Errorf("文档超过 .doc 格式容量")
	}

	main := make([]byte, wordTextStart, wordTextStart+len(w.chars)*2+1024)
	for _, unit := range w.chars {
		main = order.AppendUint16(main, unit)
	}
	textEnd := len(main)
	sectionPLC := w.sections(&main, sections)
	chp, err := w.fkps(&main, w.chp, false)
	if err != nil {
		return err
	}
	pap, err := w.fkps(&main, w.pap, true)
	if err != nil {
		return err
	}
	var table []byte
	const pairsStart = 154
	put := func(index int, data []byte) {
		if len(data) == 0 {
			return
		}
		at := main[pairsStart+8*index:]
		order.PutUint32(at, uint32(len(table)))
		order.PutUint32(at[4:], uint32(len(data)))
		table = append(table, data...)
	}
	put(1, styles)
	put(6, sectionPLC)
	put(11, headers)
	put(12, chp)
	put(13, pap)
	put(15, w.fontTable())
	put(31, wordDocumentProperties())
	put(33, wordPieceTable(len(w.chars)))

	order.PutUint16(main, 0xa5ec)
	order.PutUint16(main[2:], 0x00c1)
	order.PutUint16(main[6:], 0x0409)
	flags := uint16(0x1200)
	if w.hasPictures {
		flags |= 8
	}
	order.PutUint16(main[10:], flags)
	order.PutUint16(main[12:], 0x00bf)
	order.PutUint32(main[24:], wordTextStart)
	order.PutUint32(main[28:], uint32(textEnd))
	order.PutUint16(main[32:], 14)
	order.PutUint16(main[62:], 22)
	order.PutUint32(main[64:], uint32(len(main)))
	order.PutUint32(main[76:], uint32(bodyLength))
	order.PutUint32(main[84:], uint32(headerLength))
	order.PutUint16(main[152:], 93)
	streams := map[string][]byte{"WordDocument": main, "1Table": table}
	if len(w.data) > 0 {
		streams["Data"] = w.data
	}
	return cfb.Write(exportWriter{ctx, out}, 512, streams)
}

func (w *wordExport) body() ([]exportSection, error) {
	settings := w.doc.Sections
	if len(settings) == 0 {
		settings = docx.New().Sections
	}
	var out []exportSection
	first := 0
	for i, section := range settings {
		end := section.EndBlock
		if i == len(settings)-1 {
			end = len(w.doc.Body)
		}
		if end < first || end > len(w.doc.Body) || end == first && len(settings) > 1 {
			return nil, fmt.Errorf("无效的节范围")
		}
		for _, block := range w.doc.Body[first:end] {
			if err := w.block(block); err != nil {
				return nil, err
			}
		}
		if i+1 < len(settings) {
			// A section marker is a standalone paragraph when following a
			// table. A text paragraph can use it in place of its end mark.
			if _, paragraph := w.doc.Body[end-1].(*docx.Paragraph); paragraph {
				w.chars[len(w.chars)-1] = 12
			} else {
				start := w.fc()
				w.appendChars([]uint16{12}, nil)
				w.finishParagraph(start, nil)
			}
		} else if len(w.chars) == 0 || w.chars[len(w.chars)-1] != 13 {
			start := w.fc()
			w.appendChars([]uint16{13}, nil)
			w.finishParagraph(start, nil)
		}
		out = append(out, exportSection{len(w.chars), section})
		first = end
	}
	return out, nil
}

func (w *wordExport) block(block docx.Block) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	switch block := block.(type) {
	case *docx.Paragraph:
		return w.paragraph(block, 13, false)
	case *docx.Table:
		return w.table(block)
	case *docx.SDT:
		for _, child := range block.Blocks {
			if err := w.block(child); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("此文档包含无法保存为 .doc 的内容，请另存为 .docx")
	}
}

func (w *wordExport) paragraph(p *docx.Paragraph, mark uint16, inTable bool) error {
	start := w.fc()
	if p.Props.NumID != 0 || p.EndDeletion != nil {
		return fmt.Errorf("编号列表或段落修订请另存为 .docx")
	}
	if err := w.inlines(p.Inlines, 0); err != nil {
		return err
	}
	w.appendChars([]uint16{mark}, nil)
	format := order.AppendUint16(nil, w.style[p.Props.StyleID])
	format = append(format, paragraphProperties(p.Props)...)
	if inTable {
		format = prop8(format, 0x2416, 1)
		format = prop32(format, 0x6649, 1)
	}
	w.finishParagraph(start, format)
	return nil
}

func (w *wordExport) inlines(inlines []docx.Inline, depth int) error {
	if depth > 64 {
		return fmt.Errorf("文档内联内容嵌套过深")
	}
	for _, inline := range inlines {
		if err := w.ctx.Err(); err != nil {
			return err
		}
		switch inline := inline.(type) {
		case *docx.Run:
			var text []rune
			for i, r := range []rune(inline.Text) {
				switch r {
				case '\r':
					continue
				case '\n':
					r = 11
					if inline.BreakTypes[i] == "page" {
						r = 12
					}
				case '\t':
				default:
					if r < 32 {
						return fmt.Errorf("正文包含 .doc 格式保留的控制字符")
					}
				}
				text = append(text, r)
			}
			if inline.Tab {
				text = append(text, 9)
			}
			if inline.Break {
				text = append(text, 11)
			}
			w.appendChars(utf16.Encode(text), w.characterProperties(inline.Props))
		case *docx.Image:
			if err := w.image(inline); err != nil {
				return err
			}
		case *docx.Field:
			if inline.Kind == "simple" || inline.Kind == "sdt" {
				if err := w.inlines(inline.Inlines, depth+1); err != nil {
					return err
				}
			} else {
				return fmt.Errorf("复杂域请另存为 .docx")
			}
		default:
			return fmt.Errorf("此文档包含无法保存为 .doc 的内联内容，请另存为 .docx")
		}
	}
	return nil
}

func (w *wordExport) fc() int { return wordTextStart + 2*len(w.chars) }

func (w *wordExport) appendChars(chars []uint16, props []byte) {
	if len(chars) == 0 {
		return
	}
	start := w.fc()
	w.chars = append(w.chars, chars...)
	w.chp = append(w.chp, exportRun{start, w.fc(), props})
}

func (w *wordExport) finishParagraph(start int, props []byte) {
	if props == nil {
		props = []byte{0, 0}
	}
	w.pap = append(w.pap, exportRun{start, w.fc(), props})
}

func wordPieceTable(length int) []byte {
	result := []byte{2}
	result = order.AppendUint32(result, 16)
	result = order.AppendUint32(result, 0)
	result = order.AppendUint32(result, uint32(length))
	result = order.AppendUint16(result, 0)
	result = order.AppendUint32(result, wordTextStart)
	return order.AppendUint16(result, 0)
}

func wordDocumentProperties() []byte {
	b := make([]byte, 500)       // Dop97 includes the common DopBase.
	order.PutUint16(b[10:], 720) // Default tab stop in twips.
	return b
}
