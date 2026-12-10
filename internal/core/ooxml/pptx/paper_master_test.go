package pptx

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
)

func TestPaperMastersRoundTrip(t *testing.T) {
	deck := New()
	deck.Slides[0].Notes = "speaker text"
	deck.Slides[0].Touch()
	bg := dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "srgbClr", Value: "F8EFC2"}}
	for _, kind := range []PaperMasterKind{HandoutMaster, NotesMaster} {
		err := deck.EditPaperMaster(kind, bg, map[string]string{"hdr": string(kind), "ftr": "Quarterly report"})
		if err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(t.TempDir(), "masters.pptx")
	if err := deck.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	got, err := Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []PaperMasterKind{HandoutMaster, NotesMaster} {
		master := got.PaperMaster(kind)
		if master == nil || master.Text("hdr") != string(kind) || master.Text("ftr") != "Quarterly report" || master.Background != bg {
			t.Fatalf("%s after round trip = %+v", kind, master)
		}
		root, err := got.readPart(t.Context(), master.PartName)
		if err != nil {
			t.Fatal(err)
		}
		if root.Child(got.p, "clrMap") == nil || got.related(master.PartName, "theme", "") == "" {
			t.Fatalf("%s color map=%v, theme=%q, relationships=%+v", kind, root.Child(got.p, "clrMap") != nil,
				got.related(master.PartName, "theme", ""), got.pkg.Rels(master.PartName))
		}
	}
	slide := got.Slides[0]
	if slide.Notes != "speaker text" || got.related(slide.notesPart, "notesMaster", "") != got.PaperMaster(NotesMaster).PartName {
		t.Fatalf("notes lost their relation to the notes master")
	}
}
