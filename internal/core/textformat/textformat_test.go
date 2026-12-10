package textformat

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"onepage-office/internal/core/ooxml/docx"
)

func TestSniffMislabeledDoc(t *testing.T) {
	for _, item := range []struct {
		sample string
		want   Format
	}{
		{`{\rtf1\ansi Hello}`, RTF},
		{"\xef\xbb\xbf \n<HTmL><body><p>网页</p></body></HTmL>", HTML},
		{"Plain text in a DOC file", TXT},
		{"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1word", Unknown},
	} {
		if got := Sniff("mislabeled.doc", []byte(item.sample)); got != item.want {
			t.Errorf("sniff %q = %v, want %v", item.sample, got, item.want)
		}
	}
}

func TestTxtEncodingDetect(t *testing.T) {
	for _, item := range []struct {
		want  Encoding
		text  string
		codec encoding.Encoding
	}{
		{UTF8, "GoOffice 穿过北京。", nil},
		{UTF16LE, "GoOffice 穿过北京。", nil},
		{UTF16BE, "GoOffice 穿过北京。", nil},
		{GB18030, "中华人民共和国今天的天气很好，𠀀。", simplifiedchinese.GB18030},
		{Big5, "繁體中文：臺灣辦公室文件與電子發票。", traditionalchinese.Big5},
		{ShiftJIS, "日本語の文章です。東京へ行きます。", japanese.ShiftJIS},
	} {
		t.Run(string(item.want), func(t *testing.T) {
			var data []byte
			var err error
			if item.codec != nil {
				data, err = item.codec.NewEncoder().Bytes([]byte(item.text))
			} else {
				data, err = EncodeText(docWithText(item.text), item.want)
			}
			if err != nil {
				t.Fatal(err)
			}
			doc, got, err := ReadText(data)
			if err != nil || doc == nil {
				t.Fatal(err)
			}
			value := doc.Body[0].(*docx.Paragraph).Text()
			if got != item.want || value != item.text {
				t.Fatalf("decoded %s %q, want %s %q", got, value, item.want, item.text)
			}
		})
	}
}

func TestHtmlImportBasic(t *testing.T) {
	data := fixtureImage(t)
	html := `<!doctype html><html><body><script>ignore()</script><h2 style="text-align:center">你好</h2>
	<p>Hello <strong style="color:#123456">World</strong><br>line<img src="data:image/png;base64,` +
		base64.StdEncoding.EncodeToString(data) + `"></p><table><tr><td>42</td><td><em>项目</em></td></tr></table></body></html>`
	doc, err := ReadHTML([]byte(html), "")
	if err != nil {
		t.Fatal(err)
	}
	if heading := doc.Body[0].(*docx.Paragraph); heading.Text() != "你好" || !heading.Props.OutlineSet || heading.Props.Align != "center" {
		t.Fatalf("heading = %q, %+v", heading.Text(), heading.Props)
	}
	p := doc.Body[1].(*docx.Paragraph)
	if p.Text() != "Hello World\nline" || !p.Inlines[1].(*docx.Run).Props.Bold || p.Inlines[1].(*docx.Run).Props.Color != "123456" {
		t.Fatalf("paragraph = %q, %+v", p.Text(), p.Inlines)
	}
	if got := doc.ImageData(p.Inlines[len(p.Inlines)-1].(*docx.Image)); !bytes.Equal(got, data) {
		t.Fatal("embedded PNG changed")
	}
	if got := doc.Body[2].(*docx.Table).Rows[0].Cells[1].Blocks[0].(*docx.Paragraph).Text(); got != "项目" {
		t.Fatalf("table cell = %q", got)
	}
	out := EncodeHTML(doc)
	if !bytes.Contains(out, []byte("data:image/png;base64,")) || bytes.Contains(out, []byte("ignore()")) {
		t.Fatalf("HTML did not contain only inline document assets: %s", out)
	}
}

func TestRtfRoundTrip(t *testing.T) {
	input := `{\rtf1\ansi\ansicpg1252\uc1{\fonttbl{\f0 Arial;}{\f1 Cambria;}}{\colortbl;\red18\green52\blue86;}
	\pard\qc\f1\fs28\b\cf1 Caf\'e9 \u20013?\b0\par
	\trowd\cellx2000\cellx4000\intbl one\cell \intbl two\cell\row}`
	doc, err := ReadRTF([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	data := fixtureImage(t)
	id := doc.AddImage(data, "png")
	doc.ReplaceBlocks(len(doc.Body), len(doc.Body), []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{&docx.Image{RelID: id, WidthEMU: 360000, HeightEMU: 360000}}}})
	first := doc.Body[0].(*docx.Paragraph)
	if first.Text() != "Café 中" || first.Props.Align != "center" {
		t.Fatalf("paragraph = %q, %+v", first.Text(), first.Props)
	}
	props := first.Inlines[0].(*docx.Run).Props
	if props.FontASCII != "Cambria" || props.Color != "123456" || !props.Bold || props.SizeHalfPt != 28 {
		t.Fatalf("style = %+v", props)
	}
	out := EncodeRTF(doc)
	reopened, err := ReadRTF(out)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Body[0].(*docx.Paragraph).Text() != "Café 中" {
		t.Fatalf("wrong RTF text: %s", out)
	}
	if got := reopened.Body[1].(*docx.Table).Rows[0].Cells[1].Blocks[0].(*docx.Paragraph).Text(); strings.TrimSpace(got) != "two" {
		t.Fatalf("table cell = %q", got)
	}
	last := reopened.Body[2].(*docx.Paragraph)
	if got := reopened.ImageData(last.Inlines[0].(*docx.Image)); !bytes.Equal(got, data) {
		t.Fatal("RTF image changed")
	}
}

func TestReadTextFormatOnlyUsesLocalImages(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fixture.png"), fixtureImage(t), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := ReadHTML([]byte(`<p><img src="fixture.png"><img src="https://example.invalid/img.png"></p>`), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(doc.Body[0].(*docx.Paragraph).Inlines); got != 1 {
		t.Fatalf("inline count = %d", got)
	}
}

func fixtureImage(t *testing.T) []byte {
	t.Helper()
	p := image.NewRGBA(image.Rect(0, 0, 1, 1))
	p.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var out bytes.Buffer
	if err := png.Encode(&out, p); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func docWithText(text string) *docx.Document {
	doc := docx.New()
	doc.ReplaceBlocks(0, len(doc.Body), []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: text}}}})
	return doc
}

func FuzzRtfRead(f *testing.F) {
	f.Add([]byte(`{\rtf1\ansi Hello\par \u20013?}`))
	f.Add([]byte(`{\rtf1{\pict\pngblip 123}`))
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = ReadRTF(data) })
}

func FuzzHTMLRead(f *testing.F) {
	f.Add([]byte("<p>Hello<img src='data:image/png;base64,aGVsbG8='>"))
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = ReadHTML(data, "") })
}

func FuzzTextRead(f *testing.F) {
	f.Add([]byte("GoOffice"))
	f.Add([]byte{0xff, 0xfe, 0x41, 0x00})
	f.Fuzz(func(t *testing.T, data []byte) { _, _, _ = ReadText(data) })
}
