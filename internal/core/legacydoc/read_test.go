package legacydoc

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/legacycrypto"
	"onepage-office/internal/core/ooxml/docx"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func readFixture(t *testing.T, name, password string) *docx.Document {
	t.Helper()
	data := fixture(t, name)
	got, err := Read(context.Background(), bytes.NewReader(data), int64(len(data)), Options{Password: password})
	if err != nil {
		t.Fatal(err)
	}
	return got.Document
}

func bodyText(body []docx.Block) string {
	var result strings.Builder
	for _, b := range body {
		if p, ok := b.(*docx.Paragraph); ok {
			for _, inline := range p.Inlines {
				if r, ok := inline.(*docx.Run); ok {
					result.WriteString(r.Text)
				}
			}
			result.WriteByte('\n')
		}
	}
	return result.String()
}

func TestDocBasicText(t *testing.T) {
	doc := readFixture(t, "simple.doc", "")
	if !strings.Contains(bodyText(doc.Body), "This is a simple file") {
		t.Fatalf("body = %q", bodyText(doc.Body))
	}
	if len(doc.Styles.ByID) == 0 {
		t.Fatal("missing imported styles")
	}
	doc = readFixture(t, "footnote.doc", "")
	if len(doc.Footnotes) == 0 {
		t.Fatal("missing footnotes")
	}
}

func TestDocTablesAndImages(t *testing.T) {
	withTable := readFixture(t, "simple-table.doc", "")
	tables := 0
	for _, b := range withTable.Body {
		if table, ok := b.(*docx.Table); ok && len(table.Rows) > 0 && len(table.Rows[0].Cells) > 1 {
			tables++
		}
	}
	if tables == 0 {
		t.Fatal("no multi-cell table in the imported document")
	}
	images := 0
	withImages := readFixture(t, "two_images.doc", "")
	for _, b := range withImages.Body {
		if p, ok := b.(*docx.Paragraph); ok {
			for _, item := range p.Inlines {
				if im, ok := item.(*docx.Image); ok && im.RelID != "" && im.WidthEMU > 0 && im.HeightEMU > 0 {
					images++
				}
			}
		}
	}
	if images != 2 {
		t.Fatalf("imported %d pictures, want 2", images)
	}
	name := filepath.Join(t.TempDir(), "images.docx")
	if err := withImages.Save(context.Background(), name); err != nil {
		t.Fatal(err)
	}
}

func TestDocEncryptedRC4(t *testing.T) {
	for _, test := range []struct{ name, password string }{
		{"password_tika_binaryrc4.doc", "tika"},
		{"password_password_cryptoapi.doc", "password"},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := fixture(t, test.name)
			for _, password := range []string{"", "incorrect"} {
				_, err := Read(context.Background(), bytes.NewReader(data), int64(len(data)), Options{Password: password})
				want := legacycrypto.ErrWrongPassword
				if password == "" {
					want = legacycrypto.ErrPasswordRequired
				}
				if !errors.Is(err, want) {
					t.Fatalf("got %v, want %v", err, want)
				}
			}
			doc := readFixture(t, test.name, test.password)
			if strings.TrimSpace(bodyText(doc.Body)) == "" {
				t.Fatal("missing decrypted text")
			}
		})
	}
}

func FuzzDocRead(f *testing.F) {
	f.Add([]byte{})
	f.Add(fixture(f, "simple.doc"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Read(context.Background(), bytes.NewReader(data), int64(len(data)), Options{})
	})
}
