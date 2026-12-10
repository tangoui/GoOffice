// Command gen creates the PDF engine fixtures. Run it from the repository root:
//
//	go run ./internal/pdf/testdata/gen
package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"golang.org/x/image/font/sfnt"
)

// Noto Sans SC Regular, subset to the runes in cjk.pdf using FontTools.
// Source: https://github.com/google/fonts/tree/main/ofl/notosanssc
//
//go:embed NotoSansSC-subset.ttf
var cjkFont []byte

type document struct {
	objects []string
}

func (d *document) add(s string) int {
	d.objects = append(d.objects, s)
	return len(d.objects)
}

func stream(data, extra string) string {
	return fmt.Sprintf("<< /Length %d %s >>\nstream\n%s\nendstream", len(data), extra, data)
}

func (d *document) bytes() []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, len(d.objects))
	for i, o := range d.objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R /Info 3 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return b.Bytes()
}

func makePDF(count, width, height int, variant string) ([]byte, error) {
	d := &document{}
	d.add("")
	d.add("")
	d.add("<< /Title (OnePage Office PDF fixture) /Author (OnePage Office) /Subject (PDF engine) /Producer (Fixture generator) /CreationDate (D:20261208120000Z) /ModDate (D:20261208120000Z) >>")
	font := 0
	var cjkText string
	if variant == "cjk" {
		var err error
		font, cjkText, err = addCJK(d)
		if err != nil {
			return nil, err
		}
	} else {
		font = d.add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	}

	var pageRefs []int
	var kids strings.Builder
	for i := 1; i <= count; i++ {
		text := fmt.Sprintf("(This is page %d of the OnePage Office PDF fixture.)", i)
		if cjkText != "" {
			text = "<" + cjkText + ">"
		}
		body := d.add(stream(fmt.Sprintf("BT /F1 16 Tf 72 %d Td %s Tj ET", height-84, text), ""))
		var extras string
		if variant == "rotated" && i == 2 {
			extras = "/Rotate 90"
		}
		if variant == "annots" && i == 1 {
			highlight := d.add("<< /Type /Annot /Subtype /Highlight /Rect [71 752 181 774] /QuadPoints [72 771 180 771 72 755 180 755] /C [1 1 0] /Contents (Existing highlight) /T (Fixture) /NM (fixture-highlight) >>")
			note := d.add("<< /Type /Annot /Subtype /Text /Rect [240 752 264 776] /C [1 0 0] /Contents (Existing note) /T (Fixture) /NM (fixture-note) >>")
			extras = fmt.Sprintf("/Annots [%d 0 R %d 0 R]", highlight, note)
		}
		page := d.add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R %s >>", width, height, font, body, extras))
		pageRefs = append(pageRefs, page)
		fmt.Fprintf(&kids, "%d 0 R ", page)
	}
	d.objects[1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", count, kids.String())
	d.objects[0] = "<< /Type /Catalog /Pages 2 0 R >>"
	if variant == "outline" {
		root := d.add("")
		entry := d.add("")
		child := d.add(fmt.Sprintf("<< /Title (Section 1.1) /Parent %d 0 R /Dest [%d 0 R /XYZ 72 735 null] >>", entry, pageRefs[1]))
		d.objects[root-1] = fmt.Sprintf("<< /Type /Outlines /First %d 0 R /Last %d 0 R /Count 2 >>", entry, entry)
		d.objects[entry-1] = fmt.Sprintf("<< /Title (Chapter 1) /Parent %d 0 R /First %d 0 R /Last %d 0 R /Count 1 /Dest [%d 0 R /XYZ 72 760 null] >>", root, child, child, pageRefs[0])
		d.objects[0] = fmt.Sprintf("<< /Type /Catalog /Pages 2 0 R /Outlines %d 0 R >>", root)
	}
	return d.bytes(), nil
}

func addCJK(d *document) (int, string, error) {
	const subsetName = "ATZKCS+NotoSansSC-Regular"
	const sentence = "你好世界，中文测试"
	font, err := sfnt.Parse(cjkFont)
	if err != nil {
		return 0, "", err
	}
	var codes, mappings strings.Builder
	for _, r := range sentence {
		gid, err := font.GlyphIndex(nil, r)
		if err != nil || gid == 0 {
			return 0, "", fmt.Errorf("missing fixture glyph %q", r)
		}
		fmt.Fprintf(&codes, "%04X", gid)
		fmt.Fprintf(&mappings, "<%04X> <%04X>\n", gid, r)
	}
	file := d.add(stream(string(cjkFont), fmt.Sprintf("/Length1 %d", len(cjkFont))))
	descriptor := d.add(fmt.Sprintf("<< /Type /FontDescriptor /FontName /%s /Flags 4 /FontBBox [-1000 -1050 3000 2000] /ItalicAngle 0 /Ascent 1160 /Descent -288 /CapHeight 733 /StemV 80 /FontFile2 %d 0 R >>", subsetName, file))
	cidFont := d.add(fmt.Sprintf("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /DW 1000 /CIDToGIDMap /Identity /FontDescriptor %d 0 R >>", subsetName, descriptor))
	cmap := fmt.Sprintf("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CMapName /FixtureUnicode def\n/CMapType 2 def\n1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n%d beginbfchar\n%sendbfchar\nendcmap\nCMapName currentdict /CMap defineresource pop\nend end", len([]rune(sentence)), mappings.String())
	unicodeRef := d.add(stream(cmap, ""))
	ref := d.add(fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>", subsetName, cidFont, unicodeRef))
	return ref, codes.String(), nil
}

func generate(dir string) error {
	api.DisableConfigDir()
	var simple []byte
	for _, spec := range []struct {
		name                 string
		pages, width, height int
	}{
		{"simple", 3, 595, 842},
		{"cjk", 1, 595, 842},
		{"outline", 2, 595, 842},
		{"annots", 1, 595, 842},
		{"rotated", 3, 595, 842},
		{"big", 1, 2384, 3370},
	} {
		data, err := makePDF(spec.pages, spec.width, spec.height, spec.name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, spec.name+".pdf"), data, 0644); err != nil {
			return err
		}
		if spec.name == "simple" {
			simple = data
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "corrupt.pdf"), simple[:len(simple)/2], 0644); err != nil {
		return err
	}
	var encrypted bytes.Buffer
	conf := model.NewAESConfiguration("1234", "fixture-owner", 128)
	if err := api.Encrypt(context.Background(), bytes.NewReader(simple), &encrypted, conf); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "encrypted.pdf"), encrypted.Bytes(), 0644)
}

func main() {
	if err := generate("internal/core/pdf/testdata"); err != nil {
		log.Fatal(err)
	}
}
