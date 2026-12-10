package ofd

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"image/png"
	"io"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/font/gofont/goregular"
	"onepage-office/internal/core/formatio"
	"onepage-office/internal/core/pdf/engine"
)

func number(n float64) string { return strconv.FormatFloat(n, 'f', 4, 64) }

func writeXMLText(w io.Writer, s string) { _ = xml.EscapeText(w, []byte(s)) }

func xmlRoot(name string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><ofd:` + name + ` xmlns:ofd="` + Namespace + `">`
}

// FromPDF writes displayed pages and a searchable text layer to an OFD package.
func FromPDF(ctx context.Context, filename string, doc engine.Doc) error {
	count := doc.PageCount()
	if count == 0 || count > 10_000 {
		return fmt.Errorf("PDF 页数超出 OFD 转换范围")
	}
	return formatio.Write(ctx, filename, func(w io.Writer) error {
		z := zip.NewWriter(w)
		total := int64(0)
		put := func(location string, data []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			total += int64(len(data))
			if len(data) > formatio.MaxPart || total > 240<<20 {
				return fmt.Errorf("转换后的 OFD 超过归档大小限制")
			}
			out, err := z.Create(location)
			if err != nil {
				return err
			}
			_, err = out.Write(data)
			return err
		}
		if err := put("OFD.xml", []byte(ofdIndex(doc.Metadata()))); err != nil {
			return err
		}
		if err := put("Doc_0/Res/GoRegular.ttf", goregular.TTF); err != nil {
			return err
		}
		var pages, media strings.Builder
		maxID := count + 1
		for page := range count {
			w, h := doc.PageSize(page)
			if w <= 0 || h <= 0 || math.IsNaN(w+h) || w/pointsPerMM > 3000 || h/pointsPerMM > 3000 {
				return fmt.Errorf("PDF 第 %d 页的尺寸超出 OFD 转换范围", page+1)
			}
			im, err := doc.Render(ctx, page, 2.5, engine.RenderOpt{Annotations: true, MaxPixels: 12_000_000})
			if err != nil {
				return err
			}
			var picture bytes.Buffer
			encoder := png.Encoder{CompressionLevel: png.BestSpeed}
			if err := encoder.Encode(&picture, im); err != nil {
				return err
			}
			maxID++
			resource := maxID
			imageName := fmt.Sprintf("page_%d.png", page+1)
			if err := put("Doc_0/Res/"+imageName, picture.Bytes()); err != nil {
				return err
			}
			fmt.Fprintf(&media, `<ofd:MultiMedia ID="%d" Type="Image" Format="PNG"><ofd:MediaFile>%s</ofd:MediaFile></ofd:MultiMedia>`, resource, imageName)
			text, err := doc.Text(ctx, page)
			if err != nil {
				return err
			}
			xml := ofdConvertedPage(w/pointsPerMM, h/pointsPerMM, resource, &maxID, text)
			name := fmt.Sprintf("Pages/Page_%d/Content.xml", page+1)
			if err := put("Doc_0/"+name, []byte(xml)); err != nil {
				return err
			}
			fmt.Fprintf(&pages, `<ofd:Page ID="%d" BaseLoc="%s"/>`, page+2, name)
		}
		ra := strings.Replace(xmlRoot("Res"), "<ofd:Res ", "<ofd:Res BaseLoc=\"Res\" ", 1) +
			`<ofd:Fonts><ofd:Font ID="1" FontName="Go Regular" FamilyName="Go"><ofd:FontFile>GoRegular.ttf</ofd:FontFile></ofd:Font></ofd:Fonts><ofd:MultiMedias>` + media.String() +
			"</ofd:MultiMedias></ofd:Res>"
		if err := put("Doc_0/DocumentRes.xml", []byte(ra)); err != nil {
			return err
		}
		docXML := xmlRoot("Document") + fmt.Sprintf("<ofd:CommonData><ofd:MaxUnitID>%d</ofd:MaxUnitID>", maxID) +
			`<ofd:PageArea><ofd:PhysicalBox>0 0 210 297</ofd:PhysicalBox></ofd:PageArea><ofd:DocumentRes>DocumentRes.xml</ofd:DocumentRes></ofd:CommonData>` +
			"<ofd:Pages>" + pages.String() + "</ofd:Pages></ofd:Document>"
		if err := put("Doc_0/Document.xml", []byte(docXML)); err != nil {
			return err
		}
		return z.Close()
	})
}

func ofdIndex(metadata engine.Metadata) string {
	var out strings.Builder
	out.WriteString(strings.Replace(xmlRoot("OFD"), "<ofd:OFD ", "<ofd:OFD Version=\"1.0\" DocType=\"OFD\" ", 1))
	out.WriteString("<ofd:DocBody><ofd:DocInfo><ofd:DocID>")
	// A document identifier need only be unique for the resulting package.
	writeXMLText(&out, newDocID())
	out.WriteString("</ofd:DocID>")
	for _, v := range []struct{ name, value string }{{"Title", metadata.Title}, {"Author", metadata.Author}, {"Subject", metadata.Subject}, {"Creator", "OnePage Office"}} {
		if v.value == "" {
			continue
		}
		out.WriteString("<ofd:" + v.name + ">")
		writeXMLText(&out, v.value)
		out.WriteString("</ofd:" + v.name + ">")
	}
	out.WriteString("</ofd:DocInfo><ofd:DocRoot>Doc_0/Document.xml</ofd:DocRoot></ofd:DocBody></ofd:OFD>")
	return out.String()
}

func ofdConvertedPage(w, h float64, resource int, maxID *int, text engine.PageText) string {
	var out strings.Builder
	out.WriteString(xmlRoot("Page"))
	bounds := "0 0 " + number(w) + " " + number(h)
	fmt.Fprintf(&out, `<ofd:Area><ofd:PhysicalBox>%s</ofd:PhysicalBox></ofd:Area><ofd:Content><ofd:Layer ID="%d">`, bounds, *maxID+1)
	fmt.Fprintf(&out, `<ofd:ImageObject ID="%d" Boundary="%s" ResourceID="%d" CTM="%s 0 0 %s 0 0"/>`, *maxID+2, bounds, resource, number(w), number(h))
	*maxID += 2
	for _, line := range textLines(text) {
		first := line.boxes[0]
		last := line.boxes[len(line.boxes)-1]
		size := max(1, first.Max.Y-first.Min.Y)
		x, y := first.Min.X, first.Min.Y
		*maxID++
		fmt.Fprintf(&out, `<ofd:TextObject ID="%d" Font="1" Size="%s" Alpha="0" Boundary="%s %s %s %s"><ofd:TextCode X="0" Y="%s"`,
			*maxID, number(size/pointsPerMM), number(x/pointsPerMM), number(y/pointsPerMM),
			number(max(size, last.Max.X-x)/pointsPerMM), number(size/pointsPerMM), number(size*.8/pointsPerMM))
		if len(line.boxes) > 1 {
			out.WriteString(` DeltaX="`)
			for j := 1; j < len(line.boxes); j++ {
				if j > 1 {
					out.WriteByte(' ')
				}
				next, prev := line.boxes[j], line.boxes[j-1]
				out.WriteString(number((next.Min.X - prev.Min.X) / pointsPerMM))
			}
			out.WriteByte('"')
		}
		out.WriteByte('>')
		writeXMLText(&out, string(line.runes))
		out.WriteString("</ofd:TextCode></ofd:TextObject>")
	}
	out.WriteString("</ofd:Layer></ofd:Content></ofd:Page>")
	return out.String()
}

type textLine struct {
	runes []rune
	boxes []engine.Rect
}

func textLines(text engine.PageText) []textLine {
	var lines []textLine
	current := textLine{}
	flush := func() {
		if len(current.runes) > 0 {
			lines = append(lines, current)
			current = textLine{}
		}
	}
	for i, r := range text.Runes[:min(len(text.Runes), len(text.Boxes))] {
		if r == '\r' {
			continue
		}
		if r == '\n' {
			flush()
			continue
		}
		b := text.Boxes[i]
		if b.Max.Y <= b.Min.Y && len(current.boxes) > 0 {
			b = current.boxes[len(current.boxes)-1]
			width := (b.Max.Y - b.Min.Y) / 4
			b.Min.X, b.Max.X = b.Max.X, b.Max.X+width
		}
		if b.Max.Y <= b.Min.Y {
			continue
		}
		current.runes = append(current.runes, r)
		current.boxes = append(current.boxes, b)
	}
	flush()
	return lines
}
