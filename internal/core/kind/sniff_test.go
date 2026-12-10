package kind

import (
	"archive/zip"
	"bytes"
	"testing"
	"unicode/utf16"

	"onepage-office/internal/core/cfb"
)

func TestSniffMislabeledDoc(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want Format
	}{
		{[]byte("{\\rtf1\\ansi Hello}"), FormatRTF},
		{[]byte("\xef\xbb\xbf \n <!DOCTYPE html><html>"), FormatHTML},
		{[]byte("<!-- generated -->\n<table><tr><td>中文</td></tr></table>"), FormatHTML},
		{[]byte("正文好读"), FormatText},
		{[]byte("%PDF-1.7\n"), FormatPDF},
		{[]byte{1, 0, 3, 5}, FormatUnknown},
	} {
		got, err := Sniff(bytes.NewReader(tt.data), int64(len(tt.data)), "download.doc")
		if err != nil || got != tt.want {
			t.Errorf("Sniff(%q) = %v, %v, want %v", tt.data, got, err, tt.want)
		}
	}
	var wide bytes.Buffer
	wide.Write([]byte{0xff, 0xfe})
	for _, ch := range utf16.Encode([]rune("<html>中文</html>")) {
		wide.WriteByte(byte(ch))
		wide.WriteByte(byte(ch >> 8))
	}
	if got, err := Sniff(bytes.NewReader(wide.Bytes()), int64(wide.Len()), "wide.doc"); err != nil || got != FormatHTML {
		t.Fatalf("UTF-16 HTML = %v, %v", got, err)
	}
}

func TestSniffOfficeContainers(t *testing.T) {
	for _, tt := range []struct {
		stream string
		part   string
		mime   string
		want   Format
		path   string
	}{
		{stream: "WordDocument", want: FormatDOC, path: "wrong.et"},
		{stream: "Workbook", want: FormatXLS},
		{stream: "PowerPoint Document", want: FormatPPT},
		{stream: "Private", want: FormatCFB, path: "sample.wps"},
		{part: "word/document.xml", want: FormatDOCX, path: "sample.wps"},
		{part: "xl/workbook.xml", want: FormatXLSX},
		{part: "ppt/presentation.xml", want: FormatPPTX},
		{part: "OFD.xml", want: FormatOFD},
		{mime: "application/vnd.oasis.opendocument.text", want: FormatODT},
		{mime: "application/vnd.oasis.opendocument.spreadsheet", want: FormatODS},
		{mime: "application/vnd.oasis.opendocument.presentation", want: FormatODP},
		{part: "unrelated.txt", want: FormatZIP},
	} {
		var out bytes.Buffer
		if tt.stream != "" {
			if err := cfb.Write(&out, 512, map[string][]byte{tt.stream: {1}}); err != nil {
				t.Fatal(err)
			}
		} else {
			z := zip.NewWriter(&out)
			if tt.part != "" {
				if _, err := z.Create(tt.part); err != nil {
					t.Fatal(err)
				}
			}
			if tt.mime != "" {
				w, err := z.Create("mimetype")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write([]byte(tt.mime)); err != nil {
					t.Fatal(err)
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
		}
		got, err := Sniff(bytes.NewReader(out.Bytes()), int64(out.Len()), tt.path)
		if err != nil || got != tt.want {
			t.Errorf("Sniff(%q, %q, %q) = %v, %v, want %v", tt.stream, tt.part, tt.mime, got, err, tt.want)
		}
	}
}
