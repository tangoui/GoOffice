package ofd

import (
	"archive/zip"
	"bytes"
	"context"
	"image/color"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
	"onepage-office/internal/core/pdf/engine"
)

const ofdRoot = `<ofd:OFD xmlns:ofd="http://www.ofdspec.org/2016" Version="1.0" DocType="OFD"><ofd:DocBody><ofd:DocInfo><ofd:Title>版式测试</ofd:Title></ofd:DocInfo><ofd:DocRoot>Doc_0/Document.xml</ofd:DocRoot></ofd:DocBody></ofd:OFD>`
const ofdDocument = `<ofd:Document xmlns:ofd="http://www.ofdspec.org/2016"><ofd:CommonData><ofd:MaxUnitID>9</ofd:MaxUnitID><ofd:PageArea><ofd:PhysicalBox>0 0 100 80</ofd:PhysicalBox></ofd:PageArea><ofd:PublicRes>PublicRes.xml</ofd:PublicRes></ofd:CommonData><ofd:Pages><ofd:Page ID="1" BaseLoc="Pages/Page_0/Content.xml"/></ofd:Pages></ofd:Document>`
const ofdRes = `<ofd:Res xmlns:ofd="http://www.ofdspec.org/2016" BaseLoc="Res"><ofd:Fonts><ofd:Font ID="4" FontName="Go Regular"><ofd:FontFile>go.ttf</ofd:FontFile></ofd:Font></ofd:Fonts></ofd:Res>`
const ofdPage = `<ofd:Page xmlns:ofd="http://www.ofdspec.org/2016"><ofd:Content><ofd:Layer ID="2">
<ofd:PathObject ID="3" Boundary="10 10 20 10" Fill="true" Stroke="false"><ofd:FillColor Value="255 0 0"/><ofd:AbbreviatedData>M 0 0 L 20 0 L 20 10 L 0 10 C</ofd:AbbreviatedData></ofd:PathObject>
<ofd:TextObject ID="5" Boundary="10 28 80 12" Font="4" Size="5"><ofd:FillColor Value="0 0 0"/><ofd:TextCode X="0" Y="6">GoOffice 2026</ofd:TextCode></ofd:TextObject>
</ofd:Layer></ofd:Content></ofd:Page>`

func testOfd(t testing.TB) []byte {
	t.Helper()
	b := new(bytes.Buffer)
	z := zip.NewWriter(b)
	for _, part := range []struct{ name, content string }{
		{"OFD.xml", ofdRoot}, {"Doc_0/Document.xml", ofdDocument}, {"Doc_0/PublicRes.xml", ofdRes},
		{"Doc_0/Pages/Page_0/Content.xml", ofdPage}, {"Doc_0/Res/go.ttf", string(goregular.TTF)},
	} {
		w, err := z.Create(part.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(part.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestOfdRenderPages(t *testing.T) {
	doc, err := Read(testOfd(t))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	img, err := doc.Render(context.Background(), 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	if doc.PageCount() != 1 || img.Bounds().Dx() != 284 || img.Bounds().Dy() != 227 {
		t.Fatalf("page count %d, rendered size %v", doc.PageCount(), img.Bounds())
	}
	if got := img.RGBAAt(43, 43); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("path pixel = %v", got)
	}
	var dark int
	for y := 78; y < 101; y++ {
		for x := 28; x < 145; x++ {
			if c := img.RGBAAt(x, y); c.R < 100 && c.G < 100 && c.B < 100 {
				dark++
			}
		}
	}
	if dark < 30 {
		t.Fatalf("embedded font rendered only %d dark pixels", dark)
	}
}

func TestOfdTextSearch(t *testing.T) {
	doc, err := Read(testOfd(t))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	ctx := context.Background()
	hits, err := doc.Search(ctx, "office", engine.SearchOpt{})
	if err != nil || len(hits) != 1 || hits[0].Start != 2 || hits[0].End != 8 || len(hits[0].Rects) != 1 {
		t.Fatalf("search hits = %v, %v", hits, err)
	}
	page, err := doc.Text(ctx, 0)
	if err != nil || string(page.Runes) != "GoOffice 2026" || page.Boxes[1].Min.X <= page.Boxes[0].Min.X {
		t.Fatalf("page text = %s, %v", string(page.Runes), err)
	}
}

func TestOfdToPdf(t *testing.T) {
	doc, err := Read(testOfd(t))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "converted.pdf")
	if err := doc.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	pdf := openPDF(t, path)
	w, h := pdf.PageSize(0)
	if pdf.PageCount() != 1 || w < 283 || w > 284 || h < 226 || h > 227 {
		t.Fatalf("PDF page dimensions = %g x %g, pages = %d", w, h, pdf.PageCount())
	}
	page, err := pdf.Text(ctx, 0)
	if err != nil || !strings.Contains(string(page.Runes), "GoOffice 2026") {
		t.Fatalf("PDF text = %q, %v", string(page.Runes), err)
	}
}

func TestPdfToOfd(t *testing.T) {
	ctx := context.Background()
	pdf := openPDF(t, filepath.Join("..", "pdf", "testdata", "simple.pdf"))
	path := filepath.Join(t.TempDir(), "converted.ofd")
	if err := FromPDF(ctx, path, pdf); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if doc.PageCount() != pdf.PageCount() {
		t.Fatalf("page count = %d, want %d", doc.PageCount(), pdf.PageCount())
	}
	page, err := pdf.Text(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Text(ctx, 0)
	if err != nil || string(got.Runes) != string(page.Runes) {
		t.Fatalf("OFD text = %q, want %q, %v", string(got.Runes), string(page.Runes), err)
	}
}

func openPDF(t *testing.T, path string) engine.Doc {
	t.Helper()
	ctx := context.Background()
	eng, err := engine.New(engine.Options{Interpreter: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { eng.Close() })
	doc, err := eng.Open(ctx, path, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { doc.Close() })
	return doc
}

func FuzzOfdRead(f *testing.F) {
	f.Add(testOfd(f))
	f.Add([]byte("PK"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if doc, err := Read(data); err == nil {
			defer doc.Close()
			_, _ = doc.Text(context.Background(), 0)
			_, _ = doc.Render(context.Background(), 0, 1, engine.RenderOpt{MaxPixels: 64_000})
		}
	})
}

func TestEmbeddedOfdSealAppearance(t *testing.T) {
	doc, err := Read(testOfd(t))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	doc.pages[0].seals = []object{{
		imageData: testOfd(t), transform: translation(55, 10), bounds: box{w: 40, h: 32}, alpha: 255,
	}}
	raster, err := doc.Render(t.Context(), 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	if got := raster.RGBAAt(176, 44); got.R != 255 || got.G > 32 || got.B > 32 {
		t.Fatalf("rendered embedded seal pixel = %v", got)
	}
}
