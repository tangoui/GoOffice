package docview

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func TestSpellingCorrectionSurvivesReopen(t *testing.T) {
	d := docx.New()
	e := New(d, fixedWidth{}, layout.Options{})
	e.Paste("This is mispelled.")
	issues := e.SpellingIssues()
	if len(issues) != 1 {
		t.Fatalf("spelling issues = %+v", issues)
	}
	e.ReplaceMatch(issues[0].Range, "misspelled")
	path := filepath.Join(t.TempDir(), "spell.docx")
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if text := reopened.Body[0].(*docx.Paragraph).Text(); text != "This is misspelled." {
		t.Fatalf("corrected text = %q", text)
	}
}
