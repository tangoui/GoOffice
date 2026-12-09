package docx

import (
	"path/filepath"
	"testing"
)

func TestFontEffectsRoundTrip(t *testing.T) {
	d := New()
	props := RunProps{SmallCaps: true, Hidden: true, Emphasis: "dot"}
	p := &Paragraph{Inlines: []Inline{&Run{Text: "Aa 混排", Props: props}}}
	d.ReplaceBlocks(0, len(d.Body), []Block{p})
	path := filepath.Join(t.TempDir(), "effects.docx")
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	got, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	run := got.Body[0].(*Paragraph).Inlines[0].(*Run)
	if run.Props != props || run.Text != "Aa 混排" {
		t.Fatalf("run round trip = %q %+v", run.Text, run.Props)
	}
}
