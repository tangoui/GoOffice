package shell

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
)

func TestPDFConversionDialog(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "转换")
	click(t, d, a11y.RoleButton, "转 Word")
	if _, ok := d.A11yFind(a11y.RoleDialog, "PDF 转 Word"); !ok {
		t.Fatal("conversion ribbon did not open the Word dialog")
	}
}

func TestOfficeToPdfRoundTrip(t *testing.T) {
	for _, tc := range []struct{ name, file, text string }{
		{"docx", "../../core/ooxml/testdata/basic.docx", "Heading"},
		{"xlsx", "../../core/sheet/testdata/basic.xlsx", "007"},
		{"pptx", "../../core/ooxml/testdata/basic.pptx", "Quarterly update"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestShell(t, kind.Home)
			s.OpenPaths([]string{tc.file})
			out := filepath.Join(t.TempDir(), tc.name+".pdf")
			wantPages, err := s.writeOfficePDF(t.Context(), out)
			if err != nil {
				t.Fatal(err)
			}
			e, err := sharedPDFEngine()
			if err != nil {
				t.Fatal(err)
			}
			doc, err := e.Open(t.Context(), out, "")
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			if got := doc.PageCount(); got != wantPages || got < 1 {
				t.Fatalf("page count = %d, want %d", got, wantPages)
			}
			var contents strings.Builder
			for i := range doc.PageCount() {
				p, err := doc.Text(t.Context(), i)
				if err != nil {
					t.Fatal(err)
				}
				contents.WriteString(string(p.Runes))
			}
			if !strings.Contains(strings.ReplaceAll(contents.String(), "\u00a0", " "), tc.text) {
				t.Fatalf("PDF text = %q, want to find %q", contents.String(), tc.text)
			}
		})
	}
}
