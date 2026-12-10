package ops

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPlanPDFRenameOverlappingNames(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files []string
	}{
		{"chain", []string{"original.pdf", "batch-01.pdf"}},
		{"swap", []string{"batch-02.pdf", "batch-01.pdf"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := []string{filepath.Join(dir, tc.files[0]), filepath.Join(dir, tc.files[1])}
			writePDFRenameFixture(t, files[0], "first")
			writePDFRenameFixture(t, files[1], "second")

			plan, err := PlanPDFRename(files, "batch")
			if err != nil {
				t.Fatal(err)
			}
			if plan[0].Source != files[0] || plan[1].Source != files[1] {
				t.Fatalf("preview order changed: %+v", plan)
			}
			if err := RenamePDFs(t.Context(), plan); err != nil {
				t.Fatal(err)
			}
			checkPDFRenameFixture(t, filepath.Join(dir, "batch-01.pdf"), "first")
			checkPDFRenameFixture(t, filepath.Join(dir, "batch-02.pdf"), "second")
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
				t.Fatalf("files after rename = %v, %v", entries, err)
			}
		})
	}
}

func TestRenamePDFsFallsBackWhenLinkFails(t *testing.T) {
	dir := t.TempDir()
	from := filepath.Join(dir, "source.pdf")
	to := filepath.Join(dir, "batch-01.pdf")
	writePDFRenameFixture(t, from, "original")
	plan := []RenamePDF{{Source: from, Target: to}}
	linkCalls := 0
	link := func(_, _ string) error {
		linkCalls++
		return errors.ErrUnsupported
	}
	writePDFRenameFixture(t, to, "existing")
	if err := renamePDFs(t.Context(), plan, link); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing target should block fallback: %v", err)
	}
	checkPDFRenameFixture(t, from, "original")
	checkPDFRenameFixture(t, to, "existing")
	if err := os.Remove(to); err != nil {
		t.Fatal(err)
	}

	if err := renamePDFs(t.Context(), plan, link); err != nil {
		t.Fatal(err)
	}
	if linkCalls != 2 {
		t.Fatalf("hard link attempted %d times", linkCalls)
	}
	checkPDFRenameFixture(t, to, "original")
	if _, err := os.Lstat(from); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still exists: %v", err)
	}
}

func writePDFRenameFixture(t *testing.T, path, value string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}

func checkPDFRenameFixture(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%s contains %q, want %q: %v", path, data, want, err)
	}
}
