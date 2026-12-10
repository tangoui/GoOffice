package layout

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
)

func TestTightWrapUsesPersistedContour(t *testing.T) {
	d := docx.New()
	const size = 100 * 12700
	im := &docx.Image{RelID: d.AddImage([]byte("fixture"), "png"), WidthEMU: size, HeightEMU: size,
		Floating: true, Wrap: "tight", Contour: []docx.ImagePoint{{X: 10800}, {X: 21600, Y: 21600}, {Y: 21600}}}
	d.ReplaceBlocks(0, len(d.Body), []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{im}}})
	path := filepath.Join(t.TempDir(), "tight.docx")
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.Body[0].(*docx.Paragraph).Inlines[0].(*docx.Image)
	box := imageBox(got, nil, 300)
	left, _, _ := floatingArea(300, []ImageBox{box})(5, 10)
	if left < 58 || left > 65 {
		t.Fatalf("first line wraps at %.1f, want about 63.5", left)
	}
}
