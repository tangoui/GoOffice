package docx

import (
	"path/filepath"
	"testing"
)

func TestPageBackgroundAndBorderRoundTrip(t *testing.T) {
	doc := New()
	doc.SetPageBackground("FFF7ED")
	sections := doc.Sections
	sections[0].PageBorder = Border{Style: "single", Color: "2B6CF0", SizeEighthPt: 12, SpacePt: 20}
	doc.SetSections(sections)
	path := filepath.Join(t.TempDir(), "appearance.docx")
	if err := doc.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.PageBackground != "FFF7ED" || reopened.Sections[0].PageBorder != sections[0].PageBorder {
		t.Fatalf("background %q, border %+v", reopened.PageBackground, reopened.Sections[0].PageBorder)
	}
}
