package engine_test

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func redactFixture(t *testing.T) engine.Doc {
	t.Helper()
	return newRedactFixture(t, "80 0 0 40 30 60")
}

func newRedactFixture(t *testing.T, imageMatrix string, extra ...string) engine.Doc {
	t.Helper()
	content := "BT /F1 14 Tf 30 170 Td (PUBLIC) Tj ET BT /F1 14 Tf 30 135 Td (CONFIDENTIAL) Tj ET\n" +
		"q " + imageMatrix + " cm /I1 Do Q\n" +
		"1 0 0 rg 32 105 21 10 re f\n" + strings.Join(extra, "\n")
	var pixels bytes.Buffer
	compressor := zlib.NewWriter(&pixels)
	compressor.Write(bytes.Repeat([]byte{0, 192, 255}, 32))
	if err := compressor.Close(); err != nil {
		t.Fatal(err)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 /Resources << /Font << /F1 4 0 R >> /XObject << /I1 6 0 R >> >> >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content),
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 8 /Height 4 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", pixels.Len(), pixels.Bytes()),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	offsets := []int{0}
	for i, value := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, value)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	doc, err := testEngine.OpenBytes(t.Context(), b.Bytes(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { doc.Close() })
	return doc
}

func region(x0, y0, x1, y1 float64) engine.Rect {
	return engine.Rect{Min: engine.Point{X: x0, Y: y0}, Max: engine.Point{X: x1, Y: y1}}
}

func applyRedact(t *testing.T, doc engine.Doc, regions ...engine.Rect) engine.Doc {
	t.Helper()
	data, err := engine.ApplyRedactions(t.Context(), doc, map[int][]engine.Rect{0: regions})
	if err != nil {
		t.Fatal(err)
	}
	out, err := testEngine.OpenBytes(t.Context(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { out.Close() })
	return out
}

func TestRedactRemovesContent(t *testing.T) {
	doc := redactFixture(t)
	for _, a := range []engine.Annot{
		{Type: "note", Contents: "private comment", Rect: region(55, 54, 70, 68)},
		{Type: "note", Contents: "public comment", Rect: region(141, 54, 160, 68)},
	} {
		if _, err := doc.AddAnnot(t.Context(), 0, a); err != nil {
			t.Fatal(err)
		}
	}
	out := applyRedact(t, doc, region(29, 50, 137, 100))
	text, err := out.Text(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(text.Runes)); got != "PUBLIC" {
		t.Fatalf("extractable text = %q", got)
	}
	annotations, err := out.Annotations(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(annotations) != 1 || annotations[0].Contents != "public comment" {
		t.Fatalf("remaining annotations = %+v", annotations)
	}
}

func TestRedactImagePixels(t *testing.T) {
	out := applyRedact(t, redactFixture(t), region(30, 100, 70, 140))
	path := filepath.Join(t.TempDir(), "redacted.pdf")
	if err := out.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	conf := model.NewStatelessConfiguration()
	ctx, err := api.ReadContext(t.Context(), bytes.NewReader(data), conf)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.EnsurePageCount(); err != nil {
		t.Fatal(err)
	}
	_, _, attrs, err := ctx.PageDict(t.Context(), 1, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range ctx.Table {
		sd, ok := entry.Object.(types.StreamDict)
		if !ok || sd.Subtype() == nil || *sd.Subtype() != "Image" {
			continue
		}
		if err := sd.Decode(); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(sd.Content, bytes.Repeat([]byte{0, 192, 255}, 8)) {
			t.Fatal("a full row of original pixels is still recoverable")
		}
	}
	xobjects, err := ctx.DereferenceDict(attrs.Resources["XObject"])
	if err != nil {
		t.Fatal(err)
	}
	if len(xobjects) != 1 {
		t.Fatalf("resources still contain an obsolete image: %v", xobjects)
	}
	for _, obj := range xobjects {
		sd, _, err := ctx.DereferenceStreamDict(obj)
		if err != nil {
			t.Fatal(err)
		}
		if len(sd.FilterPipeline) > 0 && sd.FilterPipeline[0].Name == "DCTDecode" {
			t.Fatal("replacement image lost original pixel precision")
		}
		if err := sd.Decode(); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(sd.Content, bytes.Repeat([]byte{0, 192, 255}, 8)) {
			t.Fatal("unredacted row is still present in the Image XObject")
		}
	}
	img, err := out.Render(t.Context(), 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(50, 115); got != (color.RGBA{A: 255}) {
		t.Errorf("covered pixel = %v", got)
	}
	if got := img.At(90, 115); got != (color.RGBA{G: 192, B: 255, A: 255}) {
		t.Errorf("visible pixel = %v", got)
	}
}

func TestRedactNoIncrementalHistory(t *testing.T) {
	doc := redactFixture(t)
	if _, err := doc.AddAnnot(t.Context(), 0, engine.Annot{Type: "note", Rect: region(50, 52, 66, 70), Contents: "REVISIONSECRET"}); err != nil {
		t.Fatal(err)
	}
	data, err := engine.ApplyRedactions(t.Context(), doc, map[int][]engine.Rect{0: {region(29, 48, 137, 100)}})
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(data, []byte("startxref")); n != 1 {
		t.Errorf("cross-reference histories = %d", n)
	}
	if bytes.Contains(data, []byte("CONFIDENTIAL")) || bytes.Contains(data, []byte("/Prev")) {
		t.Fatal("previous content or trailer was copied")
	}
	conf := model.NewStatelessConfiguration()
	ctx, err := api.ReadContext(t.Context(), bytes.NewReader(data), conf)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range ctx.Table {
		d, ok := entry.Object.(types.Dict)
		if !ok {
			continue
		}
		if got := d["Contents"]; got == types.HexLiteral(types.EncodeUTF16String("REVISIONSECRET")) {
			t.Fatal("deleted annotation is still a recoverable object")
		}
	}
}

func TestRedactClipsFilledPath(t *testing.T) {
	out := applyRedact(t, redactFixture(t), region(38, 85, 48, 95))
	img, err := out.Render(t.Context(), 0, 2, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{
		{34, 90, color.RGBA{R: 255, A: 255}},
		{42, 90, color.RGBA{A: 255}},
		{51, 90, color.RGBA{R: 255, A: 255}},
	} {
		if got := img.At(2*c.x, 2*c.y); got != c.want {
			t.Errorf("pixel at (%d, %d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

func TestRedactSkewedImage(t *testing.T) {
	doc := newRedactFixture(t, "80 20 -12 40 42 60")
	original, err := doc.Render(t.Context(), 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	out := applyRedact(t, doc, region(48, 88, 68, 138))
	img, err := out.Render(t.Context(), 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(58, 110); got != (color.RGBA{A: 255}) {
		t.Errorf("covered pixel = %v", got)
	}
	if got, want := img.At(87, 105), original.At(87, 105); got != want {
		t.Errorf("visible pixel = %v, want %v", got, want)
	}
}
