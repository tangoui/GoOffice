package docx

import (
	"path/filepath"
	"testing"
)

func TestLineNumberOptionsRoundTrip(t *testing.T) {
	d := New()
	p := &Paragraph{Props: ParaProps{SuppressLineNumbers: true}, Inlines: []Inline{&Run{Text: "Example"}}}
	d.InsertParagraph(0, p)
	numbering := LineNumbering{CountBy: 5, Start: 3, DistanceTwips: 180, Restart: "newSection"}
	sections := d.Sections
	sections[0].LineNumbering = numbering
	d.SetSections(sections)
	name := filepath.Join(t.TempDir(), "lines.docx")
	if err := d.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	d, err := Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Sections[0].LineNumbering; got != numbering {
		t.Fatalf("reloaded options = %+v", got)
	}
	if !d.Body[0].(*Paragraph).Props.SuppressLineNumbers {
		t.Fatal("paragraph exclusion was lost")
	}
	sections = d.Sections
	sections[0].LineNumbering = LineNumbering{}
	d.SetSections(sections)
	if err := d.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	d, err = Open(t.Context(), name)
	if err != nil || d.Sections[0].LineNumbering != (LineNumbering{}) {
		t.Fatalf("disabled line numbering did not round trip, error = %v", err)
	}
}
