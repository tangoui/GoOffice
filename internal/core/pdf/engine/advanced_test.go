package engine_test

import (
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestHeaderFooterNumbers(t *testing.T) {
	doc := open(t, "simple")
	data, err := engine.WriteHeaderFooter(t.Context(), doc, engine.HeaderFooter{
		Header: "年度预算报告", Footer: "内部资料", Number: "第 {n} 页 共 {N} 页", Start: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := testEngine.OpenBytes(t.Context(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	for i, count := range []string{"第 3 页 共 5 页", "第 4 页 共 5 页", "第 5 页 共 5 页"} {
		p, err := out.Text(t.Context(), i)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"年度预算报告", "内部资料", count, "GoOffice"} {
			if !strings.Contains(strings.ReplaceAll(string(p.Runes), "\u00a0", " "), want) {
				t.Errorf("page %d text %q lacks %q", i+1, string(p.Runes), want)
			}
		}
	}
}

func TestEditTextReplacesRun(t *testing.T) {
	doc := redactFixture(t)
	page, err := doc.Text(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	span := page.Rects(0, len("PUBLIC"))[0]
	data, fallback, err := engine.EditOriginalText(t.Context(), doc, 0, span.Min, engine.TextEdit{
		Text: "EDITED", FontSize: 19, Color: [3]uint8{255, 0, 0},
	})
	if err != nil || fallback {
		t.Fatalf("edit fallback = %v, error = %v", fallback, err)
	}
	out, err := testEngine.OpenBytes(t.Context(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	p, err := out.Text(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(p.Runes)); got != "EDITED\nCONFIDENTIAL" {
		t.Fatalf("text = %q", got)
	}
}

func TestPrivacyClean(t *testing.T) {
	doc := open(t, "simple")
	if _, err := doc.AddAnnot(t.Context(), 0, engine.Annot{Type: "note", Contents: "a note", Rect: region(12, 12, 32, 32)}); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.AddAnnot(t.Context(), 0, engine.Annot{Type: "link", URI: "https://example.com", Rect: region(12, 48, 32, 56)}); err != nil {
		t.Fatal(err)
	}
	data, err := engine.CleanPrivacy(t.Context(), doc, engine.PrivacyOptions{Metadata: true, ExternalLinks: true})
	if err != nil {
		t.Fatal(err)
	}
	out, err := testEngine.OpenBytes(t.Context(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if m := out.Metadata(); m.Title != "" || m.Author != "" {
		t.Errorf("metadata after cleaning = %+v", m)
	}
	items, err := out.Annotations(t.Context(), 0)
	if err != nil || len(items) != 1 || items[0].Type != "note" {
		t.Fatalf("annotations = %+v, %v", items, err)
	}
}

func TestPDFCropAndBackground(t *testing.T) {
	doc := redactFixture(t)
	cropped, err := engine.CropPDFPages(t.Context(), doc, []int{0}, region(10, 10, 180, 180))
	if err != nil {
		t.Fatal(err)
	}
	copyDoc, err := testEngine.OpenBytes(t.Context(), cropped, "")
	if err != nil {
		t.Fatal(err)
	}
	defer copyDoc.Close()
	if w, h := copyDoc.PageSize(0); w != 170 || h != 170 {
		t.Errorf("cropped size = %v × %v", w, h)
	}
	colored, err := engine.SetPDFBackground(t.Context(), copyDoc, [3]uint8{234, 245, 252})
	if err != nil {
		t.Fatal(err)
	}
	out, err := testEngine.OpenBytes(t.Context(), colored, "")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	img, err := out.Render(t.Context(), 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(3, 3).RGBA()
	if got := [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}; got != [3]uint8{234, 245, 252} {
		t.Errorf("background = %v", got)
	}
}

func TestPDFWatermarkRemovable(t *testing.T) {
	doc := redactFixture(t)
	data, err := engine.SetPDFWatermark(t.Context(), doc, engine.Watermark{Text: "内部资料", Color: [3]uint8{229, 72, 77}, Diagonal: true})
	if err != nil {
		t.Fatal(err)
	}
	marked, err := testEngine.OpenBytes(t.Context(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	defer marked.Close()
	p, err := marked.Text(t.Context(), 0)
	if err != nil || !strings.Contains(string(p.Runes), "内部资料") {
		t.Fatalf("watermark text = %q, %v", p.Runes, err)
	}
	data, err = engine.SetPDFWatermark(t.Context(), marked, engine.Watermark{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := testEngine.OpenBytes(t.Context(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	p, err = out.Text(t.Context(), 0)
	if err != nil || strings.Contains(string(p.Runes), "内部资料") || !strings.Contains(string(p.Runes), "PUBLIC") {
		t.Fatalf("after removal text = %q, %v", p.Runes, err)
	}
}

func TestPrivacyCleanRemovesInvisibleText(t *testing.T) {
	doc := newRedactFixture(t, "80 0 0 40 30 60", "BT /F1 14 Tf 3 Tr 30 40 Td (HIDDEN TEXT) Tj ET\n")
	p, err := doc.Text(t.Context(), 0)
	if err != nil || !strings.Contains(string(p.Runes), "HIDDEN TEXT") {
		t.Fatalf("fixture text = %q, %v", p.Runes, err)
	}
	data, err := engine.CleanPrivacy(t.Context(), doc, engine.PrivacyOptions{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	out, err := testEngine.OpenBytes(t.Context(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	p, err = out.Text(t.Context(), 0)
	if err != nil || strings.Contains(string(p.Runes), "HIDDEN TEXT") || !strings.Contains(string(p.Runes), "PUBLIC") {
		t.Fatalf("clean text = %q, %v", p.Runes, err)
	}
}

func TestEditPDFPageNumbersPreservesHeaderAndFooter(t *testing.T) {
	ctx := t.Context()
	doc := open(t, "simple")
	data, err := engine.WriteHeaderFooter(ctx, doc, engine.HeaderFooter{
		Header: "HEADER TEST", Footer: "FOOTER TEST", Number: "OLD {n}", Start: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := engine.OpenDerived(ctx, doc, data)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	data, err = engine.WritePageNumbers(ctx, reopened, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := engine.OpenDerived(ctx, reopened, data)
	if err != nil {
		t.Fatal(err)
	}
	defer edited.Close()
	page, err := edited.Text(ctx, 0)
	text := strings.ReplaceAll(string(page.Runes), "\u00a0", " ")
	if err != nil || !strings.Contains(text, "HEADER TEST") || !strings.Contains(text, "FOOTER TEST") || strings.Contains(text, "OLD 1") {
		t.Fatalf("page after removing numbers = %q (%v)", text, err)
	}
}
