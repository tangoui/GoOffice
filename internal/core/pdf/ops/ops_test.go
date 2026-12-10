package ops_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
)

func fixture(name string) string {
	return filepath.Join("..", "testdata", name+".pdf")
}

func checkDoc(t *testing.T, path string, count int, check func(engine.Doc)) {
	t.Helper()
	e, err := engine.New(engine.Options{Instances: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	doc, err := e.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if n := doc.PageCount(); n != count {
		t.Fatalf("page count = %d, want %d", n, count)
	}
	if check != nil {
		check(doc)
	}
}

func TestMerge(t *testing.T) {
	out := filepath.Join(t.TempDir(), "merge.pdf")
	if err := ops.Merge(t.Context(), out, fixture("simple"), fixture("rotated")); err != nil {
		t.Fatal(err)
	}
	checkDoc(t, out, 6, nil)
}

func TestSplit(t *testing.T) {
	dir := t.TempDir()
	paths, err := ops.Split(t.Context(), fixture("simple"), dir, [][2]int{{1, 1}, {2, 3}})
	if err != nil || len(paths) != 2 {
		t.Fatalf("split: %v, %v", paths, err)
	}
	checkDoc(t, paths[0], 1, nil)
	checkDoc(t, paths[1], 2, nil)
}

func TestRotateDeleteExtract(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	for _, tc := range []struct {
		name  string
		run   func(string) error
		count int
		check func(engine.Doc)
	}{
		{"rotate", func(out string) error { return ops.Rotate(ctx, fixture("simple"), out, []int{2}, 90) }, 3, func(doc engine.Doc) {
			if got := doc.PageRotation(1); got != 90 {
				t.Errorf("rotation = %d", got)
			}
		}},
		{"delete", func(out string) error { return ops.Delete(ctx, fixture("simple"), out, []int{2}) }, 2, nil},
		{"extract", func(out string) error { return ops.Extract(ctx, fixture("simple"), out, []int{3}) }, 1, func(doc engine.Doc) {
			checkText(t, doc, "page 3")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".pdf")
			if err := tc.run(out); err != nil {
				t.Fatal(err)
			}
			checkDoc(t, out, tc.count, tc.check)
		})
	}
}

func checkText(t *testing.T, doc engine.Doc, want string) {
	t.Helper()
	p, err := doc.Text(t.Context(), 0)
	if err != nil || !strings.Contains(string(p.Runes), want) {
		t.Fatalf("text = %q, %v, want %q", string(p.Runes), err, want)
	}
}

func TestReorder(t *testing.T) {
	out := filepath.Join(t.TempDir(), "reorder.pdf")
	if err := ops.Reorder(t.Context(), fixture("simple"), out, []int{3, 1, 2}); err != nil {
		t.Fatal(err)
	}
	checkDoc(t, out, 3, func(doc engine.Doc) { checkText(t, doc, "page 3") })
}

func TestInsertBlank(t *testing.T) {
	path := filepath.Join(t.TempDir(), "insert.pdf")
	if err := ops.InsertBlank(t.Context(), fixture("simple"), path, 0, 390, 430); err != nil {
		t.Fatal(err)
	}
	checkDoc(t, path, 4, func(doc engine.Doc) {
		w, h := doc.PageSize(0)
		p, err := doc.Text(t.Context(), 0)
		if w != 390 || h != 430 || err != nil || len(p.Runes) != 0 {
			t.Errorf("inserted page: %v × %v, text %q, %v", w, h, string(p.Runes), err)
		}
	})
}

func TestCompress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compress.pdf")
	before, after, err := ops.Compress(t.Context(), fixture("simple"), path)
	if err != nil || after > before || after <= 0 {
		t.Fatalf("compress: %d -> %d, %v", before, after, err)
	}
	checkDoc(t, path, 3, nil)
}

func TestSaveFailureKeepsOriginal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "original.pdf")
	before, err := os.ReadFile(fixture("simple"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, before, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0755)
	if f, err := os.CreateTemp(dir, "probe"); err == nil {
		f.Close()
		os.Remove(f.Name())
		t.Skip("test user can write to mode 0555 directories")
	}
	if err := ops.Rotate(t.Context(), path, path, []int{1}, 90); err == nil {
		t.Error("succeeded in a read-only directory")
	}
	e, err := engine.New(engine.Options{Instances: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	doc, err := e.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if err := doc.Save(t.Context(), path); err == nil {
		t.Error("Save succeeded in a read-only directory")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("original file changed", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("directory entries after failure = %v, %v", entries, err)
	}
}

func TestCanceledOperation(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := ops.Merge(ctx, filepath.Join(dir, "merge.pdf"), fixture("simple")); !errors.Is(err, context.Canceled) {
		t.Errorf("merge = %v, want context.Canceled", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("directory entries after cancel = %v, %v", entries, err)
	}
}

func TestReorderPreservesOutline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outline-reordered.pdf")
	if err := ops.Reorder(t.Context(), fixture("outline"), path, []int{2, 1}); err != nil {
		t.Fatal(err)
	}
	checkDoc(t, path, 2, func(doc engine.Doc) {
		outline := doc.Outline()
		if doc.Metadata().Title != "GoOffice PDF fixture" ||
			len(outline) != 1 || outline[0].Page != 1 ||
			len(outline[0].Children) != 1 || outline[0].Children[0].Page != 0 {
			t.Errorf("metadata = %+v, outline = %+v", doc.Metadata(), outline)
		}
	})
}

func TestRotateInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rotate.pdf")
	data, err := os.ReadFile(fixture("simple"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := ops.Rotate(t.Context(), path, path, []int{1}, 90); err != nil {
		t.Fatal(err)
	}
	checkDoc(t, path, 3, func(doc engine.Doc) {
		if doc.PageRotation(0) != 90 {
			t.Error("in-place rotate did not publish the new PDF")
		}
	})
}
