package batch

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	convert "onepage-office/internal/core/convert/pdf"
	"onepage-office/internal/core/pdf/engine"
)

func TestBatchConvertReportsFailures(t *testing.T) {
	eng, err := engine.New(engine.Options{Interpreter: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	inputs := []string{
		filepath.Join("..", "pdf", "testdata", "simple.pdf"),
		filepath.Join("..", "pdf", "testdata", "corrupt.pdf"),
		filepath.Join("..", "pdf", "testdata", "cjk.pdf"),
	}
	var progress []int
	r, err := Run(t.Context(), eng, Request{
		Inputs: inputs, OutputDir: t.TempDir(), Operation: Convert, Format: convert.Text,
	}, func(p Progress) { progress = append(progress, p.Done) })
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Outputs) != 2 || len(r.Failures) != 1 || r.Failures[0].Path != inputs[1] || r.Failures[0].Err == nil {
		t.Fatalf("result = %+v", r)
	}
	for _, path := range r.Outputs {
		if data, err := os.ReadFile(path); err != nil || len(data) == 0 {
			t.Fatalf("unusable result %s: %v", path, err)
		}
	}
	if !slices.Equal(progress, []int{1, 2, 3}) {
		t.Fatalf("progress = %v", progress)
	}
}

func TestBatchCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	destination := t.TempDir()
	source := filepath.Join("..", "pdf", "testdata", "simple.pdf")
	r, err := Run(ctx, nil, Request{Inputs: []string{source, source}, OutputDir: destination, Operation: Compress}, func(p Progress) {
		cancel()
	})
	if err != nil || !r.Canceled || len(r.Outputs) != 1 || len(r.Failures) != 0 {
		t.Fatalf("result = %+v, %v", r, err)
	}
	files, err := os.ReadDir(r.OutputDir)
	if err != nil || len(files) != 1 {
		t.Fatalf("output directory = %v, %v", files, err)
	}
}
