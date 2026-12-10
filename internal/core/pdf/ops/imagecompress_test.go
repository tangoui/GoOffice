package ops_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/pdf/ops"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func TestCompressImageProfiles(t *testing.T) {
	ctx := t.Context()
	im := image.NewRGBA(image.Rect(0, 2200, 2200, 2600))
	for y := 2200; y < 2600; y++ {
		for x := 0; x < 2200; x++ {
			im.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x ^ y), A: 255})
		}
	}
	var pngData, pdf bytes.Buffer
	if err := png.Encode(&pngData, im); err != nil {
		t.Fatal(err)
	}
	conf := model.NewStatelessConfiguration()
	if err := api.ImportImages(ctx, nil, &pdf, []io.Reader{&pngData}, pdfcpu.DefaultImportConfig(), conf); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "original.pdf")
	if err := os.WriteFile(in, pdf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for profile, want := range []int{1800, 1200, 600} {
		out := filepath.Join(dir, "compressed.pdf")
		if _, _, err := ops.CompressImages(ctx, in, out, ops.CompressionProfile(profile)); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(out)
		if err != nil {
			t.Fatal(err)
		}
		m, err := api.ReadContext(ctx, f, conf)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		got := 0
		for _, item := range m.Table {
			if sd, ok := item.Object.(types.StreamDict); ok && sd.Subtype() != nil && *sd.Subtype() == "Image" {
				if w := sd.IntEntry("Width"); w != nil {
					got = max(got, *w)
				}
			}
		}
		if got != want {
			t.Errorf("profile %d: image width = %d, want %d", profile, got, want)
		}
	}
}
