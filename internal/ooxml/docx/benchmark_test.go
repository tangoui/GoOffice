package docx

import (
	"context"
	"path/filepath"
	"testing"
)

func BenchmarkOpenBigDocx(b *testing.B) {
	ctx := context.Background()
	source := filepath.Join("..", "testdata", "big.docx")
	b.ReportAllocs()
	for b.Loop() {
		d, err := Open(ctx, source)
		if err != nil {
			b.Fatal(err)
		}
		if len(d.Body) != 10_000 {
			b.Fatalf("paragraphs = %d", len(d.Body))
		}
	}
}

func BenchmarkSaveBigDocxOneEdit(b *testing.B) {
	d := openFixture(b, "big.docx")
	d.Body[5000].(*Paragraph).SetText("A revised paragraph")
	ctx := context.Background()
	target := filepath.Join(b.TempDir(), "saved.docx")
	b.ReportAllocs()
	for b.Loop() {
		if err := d.Save(ctx, target); err != nil {
			b.Fatal(err)
		}
	}
}
