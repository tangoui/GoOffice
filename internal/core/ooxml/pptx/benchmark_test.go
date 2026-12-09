package pptx

import (
	"context"
	"path/filepath"
	"testing"
)

func BenchmarkOpenBasicPptx(b *testing.B) {
	ctx := context.Background()
	source := filepath.Join("..", "testdata", "basic.pptx")
	b.ReportAllocs()
	for b.Loop() {
		p, err := Open(ctx, source)
		if err != nil {
			b.Fatal(err)
		}
		if len(p.Slides) != 3 {
			b.Fatalf("slides = %d", len(p.Slides))
		}
	}
}
