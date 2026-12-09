package main

import (
	"path/filepath"
	"testing"
)

func TestPDFComparisonWithCompilationCache(t *testing.T) {
	path := filepath.Join("..", "..", "internal", "core", "pdf", "testdata", "simple.pdf")
	cache := t.TempDir()
	for range 2 {
		rec := inspect(path, path, cache)
		if rec.Status != "ok" || rec.Pages != 3 || rec.ReferencePages == nil ||
			*rec.ReferencePages != 3 || len(rec.Similarity) != 3 || rec.Similarity[0] != 1 || rec.Similarity[1] != 1 || rec.Similarity[2] != 1 || rec.Text == "" {
			t.Fatalf("unexpected PDF comparison: %+v", rec)
		}
	}
}
