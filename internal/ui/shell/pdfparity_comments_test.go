package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/pdf/engine"
)

func TestPDFParityImportInterchangeComments(t *testing.T) {
	const xfdf = `<xfdf xmlns="http://ns.adobe.com/xfdf/"><annots>
<text page="0" rect="100,450,125,475" name="parent" title="Author"><contents>Review note</contents></text>
<text page="0" rect="100,450,125,475" name="child" inreplyto="parent" title="Reader"><contents>Agreed</contents></text>
</annots></xfdf>`
	for _, format := range []string{".xfdf", ".fdf"} {
		t.Run(format, func(t *testing.T) {
			s := openPDFParityFixture(t)
			v := s.activePDF()
			file := filepath.Join(t.TempDir(), "comments"+format)
			data := []byte(xfdf)
			if format == ".fdf" {
				ctx := t.Context()
				copyDoc, err := engine.CopyDocument(ctx, v.Session.Doc())
				if err != nil {
					t.Fatal(err)
				}
				defer copyDoc.Close()
				bounds := engine.Rect{Min: engine.Point{X: 100, Y: 300}, Max: engine.Point{X: 125, Y: 325}}
				parent, err := copyDoc.AddAnnot(ctx, 0, engine.Annot{Type: "note", Rect: bounds, Contents: "Review note"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := copyDoc.AddAnnot(ctx, 0, engine.Annot{Type: "note", Rect: bounds, ReplyTo: parent, Contents: "Agreed"}); err != nil {
					t.Fatal(err)
				}
				data, err = engine.ExportFDF(ctx, copyDoc)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
			s.pdf.pickAnnotations = func() ([]string, error) { return []string{file}, nil }
			d := driverFor(s)
			click(t, d, a11y.RoleTab, "批注")
			click(t, d, a11y.RoleButton, "批注管理")
			click(t, d, a11y.RoleMenuItem, "导入批注")
			path := filepath.Join(t.TempDir(), "saved.pdf")
			if err := v.Session.WriteCopy(t.Context(), path); err != nil {
				t.Fatal(err)
			}
			eng, err := compiledPDFEngine()
			if err != nil {
				t.Fatal(err)
			}
			doc, err := eng.Open(t.Context(), path, "")
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			notes, err := doc.Annotations(t.Context(), 0)
			if err != nil || len(notes) != 1 || notes[0].Contents != "Review note" || len(notes[0].Replies) != 1 || notes[0].Replies[0].Text != "Agreed" {
				t.Fatalf("comments = %+v, %v", notes, err)
			}
		})
	}
}
