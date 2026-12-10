package engine_test

import (
	"image/color"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
)

func BenchmarkOpen(b *testing.B) {
	ctx := b.Context()
	path := fixture("simple")
	b.ReportAllocs()
	for b.Loop() {
		doc, err := testEngine.Open(ctx, path, "")
		if err != nil {
			b.Fatal(err)
		}
		if err := doc.Close(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRenderPage1x(b *testing.B) { benchmarkRender(b, 1) }
func BenchmarkRenderPage2x(b *testing.B) { benchmarkRender(b, 2) }

func benchmarkRender(b *testing.B, scale float64) {
	for _, name := range []string{"CacheMiss", "CacheHit"} {
		b.Run(name, func(b *testing.B) {
			doc := open(b, "simple")
			ctx := b.Context()
			if name == "CacheHit" {
				if _, err := doc.Render(ctx, 0, scale, engine.RenderOpt{}); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			var frames uint32
			for b.Loop() {
				opt := engine.RenderOpt{}
				if name == "CacheMiss" {
					opt.Background = color.NRGBA{R: uint8(frames), G: uint8(frames >> 8), B: uint8(frames >> 16), A: 255}
					frames++
				}
				if _, err := doc.Render(ctx, 0, scale, opt); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkTextPage(b *testing.B) {
	doc := open(b, "simple")
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := doc.Text(ctx, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch100Pages(b *testing.B) {
	ctx := b.Context()
	out := filepath.Join(b.TempDir(), "hundred.pdf")
	sources := make([]string, 0, 34)
	for range 33 {
		sources = append(sources, fixture("simple"))
	}
	sources = append(sources, fixture("cjk"))
	if err := ops.Merge(ctx, out, sources...); err != nil {
		b.Fatal(err)
	}
	doc, err := testEngine.Open(ctx, out, "")
	if err != nil {
		b.Fatal(err)
	}
	defer doc.Close()
	if n := doc.PageCount(); n != 100 {
		b.Fatalf("page count = %d", n)
	}
	b.ReportAllocs()
	for b.Loop() {
		hits, err := doc.Search(ctx, "page", engine.SearchOpt{WholeWord: true})
		if err != nil || len(hits) != 99 {
			b.Fatalf("search = %d hits, %v", len(hits), err)
		}
	}
}
