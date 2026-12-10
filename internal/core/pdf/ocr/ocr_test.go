package ocr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

type recognitionFunc func(context.Context, image.Image, string) ([]engine.TextOverlay, error)

func (f recognitionFunc) Recognize(ctx context.Context, im image.Image, language string) ([]engine.TextOverlay, error) {
	return f(ctx, im, language)
}

func TestOCRTextLayerSearchable(t *testing.T) {
	ctx := t.Context()
	eng, err := engine.New(engine.Options{Interpreter: true, Instances: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	doc, err := eng.Open(ctx, "../testdata/simple.pdf", "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	word := "SEARCHABLE"
	rec := recognitionFunc(func(ctx context.Context, im image.Image, language string) ([]engine.TextOverlay, error) {
		if language != "eng" || im.Bounds().Dx() < 100 {
			t.Fatalf("unexpected OCR parameters: %v %q", im.Bounds(), language)
		}
		return []engine.TextOverlay{{Text: word, Bounds: engine.Rect{Min: engine.Point{X: 40, Y: 40}, Max: engine.Point{X: 270, Y: 57}}}}, nil
	})
	out, err := RecognizePDF(ctx, doc, rec, Options{Language: "eng", Pages: []int{0}})
	if err != nil {
		t.Fatal(err)
	}
	copy, err := eng.OpenBytes(ctx, out, "")
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	value, err := copy.Text(ctx, 0)
	if err != nil || !strings.Contains(string(value.Runes), word) {
		t.Fatalf("OCR layer text %q, %v", value.Runes, err)
	}
	before, err := doc.Render(ctx, 0, .4, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	after, err := copy.Render(ctx, 0, .4, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	if string(before.Pix) != string(after.Pix) {
		t.Fatal("OCR changed the appearance")
	}
}

func TestOCRCancelAndMissingLang(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "ocr")
	models := NewModels(path)
	if err := models.Check(ctx, "eng"); !errors.Is(err, ErrMissingModel) {
		t.Fatalf("missing model = %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := models.Fetch(cancelled, "eng", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("download after cancellation = %v", err)
	}
}

func TestRecognizeRegionCropsDisplayedPage(t *testing.T) {
	eng, err := engine.New(engine.Options{Interpreter: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	doc, err := eng.Open(t.Context(), "../testdata/rotated.pdf", "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	area := engine.Rect{Min: engine.Point{X: 80, Y: 120}, Max: engine.Point{X: 260, Y: 170}}
	rec := recognitionFunc(func(_ context.Context, im image.Image, lang string) ([]engine.TextOverlay, error) {
		b := im.Bounds()
		if lang != "eng" || b.Min != (image.Point{}) || b.Dx() < 450 || b.Dx() > 550 || b.Dy() < 120 || b.Dy() > 160 {
			t.Fatalf("cropped raster = %v, language = %q", b, lang)
		}
		return []engine.TextOverlay{{Text: "Region text"}}, nil
	})
	got, err := RecognizeRegion(t.Context(), doc, 1, area, rec, "eng")
	if err != nil || got != "Region text" {
		t.Fatalf("region text = %q, %v", got, err)
	}
}

func TestOCRModelResumesAndValidates(t *testing.T) {
	const data = "stand-in language model for HTTP transfer"
	sum := sha256.Sum256([]byte(data))
	const lang = "test_model"
	modelChecksums[lang] = hex.EncodeToString(sum[:])
	t.Cleanup(func() { delete(modelChecksums, lang) })
	const prefix = 10
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Range"); got != "bytes=10-" {
			t.Errorf("Range = %s", got)
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", prefix, len(data)-1, len(data)))
		w.WriteHeader(http.StatusPartialContent)
		fmt.Fprint(w, data[prefix:])
	}))
	t.Cleanup(server.Close)
	dir := t.TempDir()
	models := NewModels(dir)
	models.BaseURL = server.URL
	if err := os.WriteFile(filepath.Join(dir, lang+".traineddata.part"), []byte(data[:prefix]), 0600); err != nil {
		t.Fatal(err)
	}
	if err := models.Fetch(t.Context(), lang, nil); err != nil {
		t.Fatal(err)
	}
	if err := models.Check(t.Context(), lang); err != nil {
		t.Fatal(err)
	}
}
