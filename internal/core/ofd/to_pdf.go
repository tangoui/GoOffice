package ofd

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"

	"golang.org/x/image/font/gofont/goregular"
	"onepage-office/internal/core/formatio"
	"onepage-office/internal/core/pdf/engine"
)

func newDocID() string {
	var id [16]byte
	_, _ = rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func (d *Document) Save(ctx context.Context, filename string) error {
	return formatio.Write(ctx, filename, func(w io.Writer) error { return d.WritePDF(ctx, w) })
}

// WritePDF preserves page dimensions and appearance, and includes selectable
// Unicode text on top of the rendered pages.
func (d *Document) WritePDF(ctx context.Context, w io.Writer) error {
	p := pdfWriter{out: w, offsets: []int64{0, 0, 0}}
	p.write("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	p.object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	fontFile := p.stream(goregular.TTF, fmt.Sprintf("/Length1 %d", len(goregular.TTF)))
	descriptor := p.add(fmt.Sprintf("<< /Type /FontDescriptor /FontName /GoRegular /Flags 32 /FontBBox [-600 -400 1500 1200] /Ascent 950 /Descent -250 /CapHeight 720 /ItalicAngle 0 /StemV 80 /FontFile2 %d 0 R >>", fontFile))
	cid := p.add(fmt.Sprintf("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /GoRegular /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /CIDToGIDMap /Identity /FontDescriptor %d 0 R /DW 1000 >>", descriptor))
	var kids strings.Builder
	for i := 0; i < d.PageCount(); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if p.err != nil {
			return p.err
		}
		w, h := d.PageSize(i)
		image, err := d.Render(ctx, i, 2.5, engine.RenderOpt{Annotations: true, MaxPixels: 12_000_000})
		if err != nil {
			return err
		}
		var compressed bytes.Buffer
		z, err := zlib.NewWriterLevel(&compressed, zlib.BestSpeed)
		if err != nil {
			return err
		}
		size := image.Bounds().Size()
		line := make([]byte, size.X*3)
		for y := range size.Y {
			if err := ctx.Err(); err != nil {
				z.Close()
				return err
			}
			for x := range size.X {
				pixel := image.RGBAAt(x, y)
				line[x*3], line[x*3+1], line[x*3+2] = pixel.R, pixel.G, pixel.B
			}
			if _, err := z.Write(line); err != nil {
				_ = z.Close()
				return err
			}
		}
		if err := z.Close(); err != nil {
			return err
		}
		imageRef := p.stream(compressed.Bytes(), fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode", size.X, size.Y))
		pageText, err := d.Text(ctx, i)
		if err != nil {
			return err
		}
		var content strings.Builder
		fmt.Fprintf(&content, "q %s 0 0 %s 0 0 cm /Im0 Do Q\n", number(w), number(h))
		chars := map[rune]int{}
		var ordered []rune
		for _, line := range textLines(pageText) {
			first := line.boxes[0]
			height := max(1, first.Max.Y-first.Min.Y)
			right := line.boxes[len(line.boxes)-1].Max.X
			stretch := 100 * max(height*.1, right-first.Min.X) / (height * float64(len(line.runes)))
			fmt.Fprintf(&content, "BT /F0 %s Tf 3 Tr %s Tz 1 0 0 1 %s %s Tm <", number(height), number(stretch), number(first.Min.X), number(h-first.Max.Y+height*.2))
			for _, r := range line.runes {
				code := chars[r]
				if code == 0 {
					if len(ordered) >= 65534 {
						return fmt.Errorf("OFD 页面字符类别超过 PDF 转换限制")
					}
					ordered = append(ordered, r)
					code = len(ordered)
					chars[r] = code
				}
				fmt.Fprintf(&content, "%04X", code)
			}
			content.WriteString("> Tj ET\n")
		}
		var font string
		if len(ordered) > 0 {
			unicode := p.stream(toUnicode(ordered), "")
			id := p.add(fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /GoRegular /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>", cid, unicode))
			font = fmt.Sprintf("/Font << /F0 %d 0 R >>", id)
		}
		stream := p.stream([]byte(content.String()), "")
		page := p.add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources << %s /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>",
			number(w), number(h), font, imageRef, stream))
		fmt.Fprintf(&kids, "%d 0 R ", page)
	}
	p.object(2, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", d.PageCount(), kids.String()))
	p.finish()
	return p.err
}

func toUnicode(characters []rune) []byte {
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n/CMapName /OnePageUnicode def\n/CMapType 2 def\n1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	for offset := 0; offset < len(characters); offset += 100 {
		count := min(100, len(characters)-offset)
		fmt.Fprintf(&b, "%d beginbfchar\n", count)
		for i, r := range characters[offset : offset+count] {
			fmt.Fprintf(&b, "<%04X> <", offset+i+1)
			for _, v := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&b, "%04X", v)
			}
			b.WriteString(">\n")
		}
		b.WriteString("endbfchar\n")
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend")
	return []byte(b.String())
}

type pdfWriter struct {
	out      io.Writer
	offsets  []int64
	position int64
	err      error
}

func (p *pdfWriter) write(s string) {
	if p.err == nil {
		n, err := io.WriteString(p.out, s)
		p.position += int64(n)
		p.err = err
	}
}

func (p *pdfWriter) object(id int, data string) {
	p.offsets[id] = p.position
	p.write(fmt.Sprintf("%d 0 obj\n%s\nendobj\n", id, data))
}

func (p *pdfWriter) add(data string) int {
	id := len(p.offsets)
	p.offsets = append(p.offsets, 0)
	p.object(id, data)
	return id
}

func (p *pdfWriter) stream(data []byte, dict string) int {
	id := len(p.offsets)
	p.offsets = append(p.offsets, p.position)
	p.write(fmt.Sprintf("%d 0 obj\n<< /Length %d %s >>\nstream\n", id, len(data), dict))
	if p.err == nil {
		n, err := p.out.Write(data)
		p.position += int64(n)
		p.err = err
	}
	p.write("\nendstream\nendobj\n")
	return id
}

func (p *pdfWriter) finish() {
	xref := p.position
	p.write(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(p.offsets)))
	for _, offset := range p.offsets[1:] {
		p.write(fmt.Sprintf("%010d 00000 n \n", offset))
	}
	p.write(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(p.offsets), xref))
}
