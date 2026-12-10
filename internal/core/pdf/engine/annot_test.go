package engine_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"onepage-office/internal/core/pdf/engine"
)

func TestReadExistingAnnots(t *testing.T) {
	ann, err := open(t, "annots").Annotations(t.Context(), 0)
	if err != nil || len(ann) != 2 {
		t.Fatalf("Annotations = %+v, %v", ann, err)
	}
	if ann[0].Type != "highlight" || ann[0].Color != (color.NRGBA{255, 255, 0, 255}) || ann[0].Contents != "Existing highlight" || len(ann[0].QuadRects) != 1 {
		t.Errorf("highlight: %+v", ann[0])
	}
	if ann[1].Type != "note" || ann[1].Color != (color.NRGBA{255, 0, 0, 255}) || ann[1].Contents != "Existing note" {
		t.Errorf("note: %+v", ann[1])
	}
}

func TestAnnotRoundTrip(t *testing.T) {
	doc := open(t, "rotated")
	rect := engine.Rect{Min: engine.Point{X: 60, Y: 150}, Max: engine.Point{X: 130, Y: 175}}
	ink := [][]engine.Point{{rect.Min, rect.Max}}
	var stamp bytes.Buffer
	im := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	im.SetNRGBA(0, 0, color.NRGBA{R: 200, A: 255})
	if err := png.Encode(&stamp, im); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(fixture("rotated"))
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{"highlight", "underline", "strike", "note", "ink", "rect", "ellipse", "line", "arrow", "text", "link", "image"}
	var sent []engine.Annot
	for _, kind := range kinds {
		a := engine.Annot{Type: kind, Author: "编辑者", Contents: "批注 detail", Color: color.NRGBA{93, 31, 200, 200},
			Rect: rect, Width: 2.5, Opacity: 0.7, Modified: time.Date(2026, 12, 8, 13, 5, 6, 0, time.UTC)}
		switch kind {
		case "ink":
			a.Ink = ink
		case "highlight", "underline", "strike":
			a.QuadRects = []engine.Rect{rect}
		case "link":
			a.URI = "https://example.com/"
		case "image":
			a.Image = stamp.Bytes()
		}
		id, err := doc.AddAnnot(t.Context(), 1, a)
		if err != nil || id == "" {
			t.Fatalf("add %s: %q, %v", kind, id, err)
		}
		a.ID = id
		sent = append(sent, a)
	}
	path := filepath.Join(t.TempDir(), "roundtrip.pdf")
	if err := doc.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(saved, original) {
		t.Fatal("save did not retain original bytes", err)
	}
	reopened, err := testEngine.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Annotations(t.Context(), 1)
	if err != nil || len(got) != len(sent) {
		t.Fatalf("read %d annotations, %v", len(got), err)
	}
	for i, expected := range sent {
		a := got[i]
		if a.ID != expected.ID || a.Type != expected.Type || a.Author != expected.Author ||
			a.Contents != expected.Contents || a.Rect != rect || a.Color != expected.Color ||
			math.Abs(a.Opacity-expected.Opacity) > 0.01 || a.Width != expected.Width ||
			!a.Modified.Equal(expected.Modified) || a.URI != expected.URI || !bytes.Equal(a.Image, expected.Image) {
			t.Errorf("%s: got %+v", expected.Type, a)
		}
		if a.Type == "ink" && (len(a.Ink) != 1 || len(a.Ink[0]) != 2 || a.Ink[0][1] != rect.Max) {
			t.Errorf("ink: %+v", a.Ink)
		}
		if len(expected.QuadRects) != 0 && (len(a.QuadRects) != 1 || a.QuadRects[0] != rect) {
			t.Errorf("%s quad points: %+v", a.Type, a.QuadRects)
		}
	}
}

func TestUpdateDeleteAnnot(t *testing.T) {
	doc := open(t, "annots")
	anns, err := doc.Annotations(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	a := anns[0]
	a.Color = color.NRGBA{R: 25, G: 110, B: 231, A: 255}
	if err := doc.UpdateAnnot(t.Context(), 0, a); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "updated.pdf")
	if err := doc.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := testEngine.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	anns, err = reopened.Annotations(t.Context(), 0)
	if err != nil || len(anns) != 2 || anns[0].Color != a.Color {
		t.Fatalf("updated annotation = %+v, %v", anns, err)
	}
	if err := reopened.DeleteAnnot(t.Context(), 0, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	last, err := testEngine.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer last.Close()
	anns, err = last.Annotations(t.Context(), 0)
	if err != nil || len(anns) != 1 || anns[0].Type != "note" {
		t.Fatalf("after delete = %+v, %v", anns, err)
	}
}

func TestRenderWithAnnots(t *testing.T) {
	doc := open(t, "simple")
	render := func(annotations bool) []byte {
		t.Helper()
		img, err := doc.Render(t.Context(), 0, 1, engine.RenderOpt{Annotations: annotations})
		if err != nil {
			t.Fatal(err)
		}
		return img.Pix
	}
	before := render(true)
	_, err := doc.AddAnnot(t.Context(), 0, engine.Annot{
		Type: "arrow", Color: color.NRGBA{R: 255, A: 255}, Opacity: 1, Width: 3,
		Rect: engine.Rect{Min: engine.Point{X: 60, Y: 150}, Max: engine.Point{X: 140, Y: 180}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before, render(true)) || !bytes.Equal(before, render(false)) {
		t.Fatal("cached or disabled annotations were rendered incorrectly")
	}
}

func TestEncryptedAnnotSave(t *testing.T) {
	ctx := t.Context()
	doc, err := testEngine.Open(ctx, fixture("encrypted"), "1234")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	id, err := doc.AddAnnot(ctx, 0, engine.Annot{Type: "note", Contents: "private", Color: color.NRGBA{R: 255, A: 255},
		Opacity: 1, Rect: engine.Rect{Min: engine.Point{X: 10, Y: 10}, Max: engine.Point{X: 40, Y: 40}}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "encrypted.pdf")
	if err := doc.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	if _, err := testEngine.Open(ctx, path, ""); !errors.Is(err, engine.ErrPassword) {
		t.Fatalf("open without password = %v", err)
	}
	reopened, err := testEngine.Open(ctx, path, "1234")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	ann, err := reopened.Annotations(ctx, 0)
	if err != nil || len(ann) != 1 || ann[0].ID != id || ann[0].Contents != "private" {
		t.Fatalf("annotations = %+v, %v", ann, err)
	}
}

func TestCJKFreeTextAppearance(t *testing.T) {
	ctx := t.Context()
	doc := open(t, "simple")
	bounds := engine.Rect{Min: engine.Point{X: 80, Y: 150}, Max: engine.Point{X: 180, Y: 180}}
	ann := engine.Annot{Type: "text", Rect: bounds, Contents: "预算报告", Opacity: 1, Color: color.NRGBA{A: 255}}
	if _, err := doc.AddAnnot(ctx, 0, ann); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "中文.pdf")
	if err := doc.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	reopened, err := testEngine.Open(ctx, path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	img, err := reopened.Render(ctx, 0, 2, engine.RenderOpt{Annotations: true})
	if err != nil {
		t.Fatal(err)
	}
	// Four CJK characters should each occupy a full em. The old Helvetica
	// appearance substitutes narrow question marks and leaves the last cell blank.
	for _, x := range []int{166, 186, 206, 226} {
		ink := 0
		for y := 302; y < 340; y++ {
			for px := x; px < x+16; px++ {
				if img.RGBAAt(px, y).R < 150 {
					ink++
				}
			}
		}
		if ink < 25 {
			t.Errorf("Chinese glyph cell at x=%d has only %d dark pixels", x, ink)
		}
	}
}

func TestSavedPDFValidates(t *testing.T) {
	t.Run("classic PDF 1.4", func(t *testing.T) { testSavedPDFValidates(t, []byte(simpleStrictPDF)) })
	t.Run("budget fixture", func(t *testing.T) {
		source, err := os.ReadFile(fixture("2026 年度预算报告"))
		if err != nil {
			t.Fatal(err)
		}
		testSavedPDFValidates(t, source)
	})
}

func testSavedPDFValidates(t *testing.T, source []byte) {
	t.Helper()
	ctx := t.Context()
	doc, err := testEngine.OpenBytes(ctx, source, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	a := engine.Annot{Type: "text", Contents: "预算报告", Color: color.NRGBA{A: 255}, Opacity: 1,
		Rect: engine.Rect{Min: engine.Point{X: 80, Y: 150}, Max: engine.Point{X: 180, Y: 185}}}
	id, err := doc.AddAnnot(ctx, 0, a)
	if err != nil {
		t.Fatal(err)
	}
	a.ID, a.Contents = id, "年度预算"
	if err := doc.UpdateAnnot(ctx, 0, a); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "saved.pdf")
	if err := doc.Save(ctx, out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationStrict
	if err := api.Validate(ctx, bytes.NewReader(data), conf, nil); err != nil {
		t.Fatalf("strict pdfcpu validation: %v", err)
	}
	if bin, err := exec.LookPath("qpdf"); err == nil {
		if output, err := exec.CommandContext(ctx, bin, "--check", out).CombinedOutput(); err != nil {
			t.Fatalf("qpdf: %v\n%s", err, output)
		}
	}
	tail := data[bytes.LastIndex(data, []byte("startxref"))+len("startxref"):]
	offset, err := strconv.Atoi(strings.Fields(string(tail))[0])
	if err != nil || offset < 0 || offset >= len(data) || !bytes.HasPrefix(data[offset:], []byte("xref")) {
		t.Fatalf("classic xref file should retain a classic xref revision at offset %d", offset)
	}
}

const simpleStrictPDF = "%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 1 /Kids [3 0 R] >>\nendobj\n3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << >> >>\nendobj\nxref\n0 4\n0000000000 65535 f \n0000000009 00000 n \n0000000058 00000 n \n0000000115 00000 n \ntrailer\n<< /Size 4 /Root 1 0 R >>\nstartxref\n203\n%%EOF\n"

func TestAnnotationRepliesCountTowardParent(t *testing.T) {
	doc := open(t, "simple")
	ctx := t.Context()
	rect := engine.Rect{Min: engine.Point{X: 11, Y: 12}, Max: engine.Point{X: 41, Y: 42}}
	a := engine.Annot{Type: "note", Color: color.NRGBA{R: 255, A: 255}, Opacity: 1, Rect: rect}
	id, err := doc.AddAnnot(ctx, 0, a)
	if err != nil {
		t.Fatal(err)
	}
	a.ReplyTo, a.Contents = id, "收到"
	if _, err := doc.AddAnnot(ctx, 0, a); err != nil {
		t.Fatal(err)
	}
	items, err := doc.Annotations(ctx, 0)
	if err != nil || len(items) != 1 || items[0].ReplyCount != 1 {
		t.Fatalf("threaded annotations: %+v, %v", items, err)
	}
}

func TestBudgetFixtureMatchesPrototype(t *testing.T) {
	doc := open(t, "2026 年度预算报告")
	if doc.PageCount() != 3 || doc.Metadata().Title != "2026 年度预算报告" {
		t.Fatalf("budget fixture has %d pages and title %q", doc.PageCount(), doc.Metadata().Title)
	}
	type annotation struct {
		kind, author string
		replies      int
	}
	want := [][]annotation{
		{{"highlight", "张明远", 1}, {"underline", "李婷", 0}},
		{{"note", "张明远", 0}, {"highlight", "李婷", 0}},
		nil,
	}
	for page, list := range want {
		items, err := doc.Annotations(t.Context(), page)
		if err != nil || len(items) != len(list) {
			t.Fatalf("page %d annotations: %+v, %v", page+1, items, err)
		}
		for i, a := range items {
			if (annotation{a.Type, a.Author, a.ReplyCount}) != list[i] {
				t.Fatalf("page %d annotation %d = %+v", page+1, i, a)
			}
		}
	}
	page, err := doc.Text(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	body := string(page.Runes)
	for _, snippet := range []string{"2026 年度预算报告", "分季度收入", "四季度"} {
		if !strings.Contains(body, snippet) {
			t.Fatalf("budget text missing %q", snippet)
		}
	}
}

func TestAnnotRepliesRoundTrip(t *testing.T) {
	doc := redactFixture(t)
	ctx := t.Context()
	parent := engine.Annot{Type: "note", Author: "甲", Contents: "原批注", Rect: region(20, 70, 40, 90)}
	id, err := doc.AddAnnot(ctx, 0, parent)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	if _, err := doc.AddAnnot(ctx, 0, engine.Annot{
		Type: "note", Author: "乙", Contents: "收到", Rect: parent.Rect, ReplyTo: id, Modified: at,
	}); err != nil {
		t.Fatal(err)
	}
	parent.ID, parent.Resolved = id, true
	if err := doc.UpdateAnnot(ctx, 0, parent); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "replies.pdf")
	if err := doc.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	reopened, err := testEngine.Open(ctx, path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	marks, err := reopened.Annotations(ctx, 0)
	if err != nil || len(marks) != 1 {
		t.Fatalf("annotations = %+v, %v", marks, err)
	}
	a := marks[0]
	if !a.Resolved || a.ReplyCount != 1 || len(a.Replies) != 1 ||
		a.Replies[0].Author != "乙" || a.Replies[0].Text != "收到" || !a.Replies[0].Modified.Equal(at) {
		t.Fatalf("saved discussion = %+v", a)
	}
}
