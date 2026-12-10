package pptx

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
)

func TestRibbonDeckTextEdits(t *testing.T) {
	p := New()
	runs := []dml.Run{{Text: "Hello ", Font: "Arial", Bold: true}, {Text: "world 软件", Font: "Arial", Italic: true}}
	p.Slides[0].AddShape(&Group{Shapes: []Shape{&SpShape{Text: &dml.TextBody{Paras: []dml.Para{{Runs: runs}}}}}})
	if n := p.ReplaceSlideText("lo world", "lo team"); n != 1 {
		t.Fatalf("replaced %d occurrences", n)
	}
	if n := p.SetSlideFonts("Noto Sans"); n == 0 {
		t.Fatal("font change did not touch any slides")
	}
	if n, err := p.ConvertSlideChinese("s2t"); err != nil || n != 1 {
		t.Fatalf("converted %d runs: %v", n, err)
	}
	name := filepath.Join(t.TempDir(), "text.pptx")
	if err := p.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	shapes := opened.Slides[0].Shapes
	group := shapes[len(shapes)-1].(*Group)
	body := group.Shapes[0].(*SpShape).Text
	got := body.Paras[0].Runs
	if body.PlainText() != "Hello team 軟件" || len(got) != 2 || !got[0].Bold || !got[1].Italic ||
		got[0].Font != "Noto Sans" || got[1].EastAsiaFont != "Noto Sans" {
		t.Fatalf("reopened %q, runs %+v", body.PlainText(), got)
	}
}
