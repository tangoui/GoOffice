package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPDFiumModuleCache(t *testing.T) {
	dir := t.TempDir()
	raw, err := loadPDFiumModule(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("cache files = %v, %v", entries, err)
	}
	path := filepath.Join(dir, entries[0].Name())
	cached, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(raw, cached) {
		t.Fatalf("cached module differs from bundled module: %v", err)
	}
	cached[len(cached)/2] ^= 1
	if err := os.WriteFile(path, cached, 0600); err != nil {
		t.Fatal(err)
	}
	for _, cacheDir := range []string{dir, filepath.Join(path, "unavailable"), ""} {
		got, err := loadPDFiumModule(cacheDir)
		if err != nil || !bytes.Equal(raw, got) {
			t.Fatalf("loading from %q differs from bundled module: %v", cacheDir, err)
		}
	}
}
