package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tetratelabs/wazero"
)

func TestPDFCacheWarmRequiresPublishedEntry(t *testing.T) {
	dir := t.TempDir()
	cache, err := wazero.NewCompilationCacheWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close(t.Context()) })
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("wazero cache directory: %v, %v", entries, err)
	}
	current := filepath.Join(dir, entries[0].Name())
	old := filepath.Join(dir, "wazero-old")
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("a", 64)
	write := func(dir, name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(old, key, "stale")
	write(current, key+".123.tmp", "partial")
	write(current, key, "")
	if pdfCacheWarm(dir) {
		t.Fatal("an old, partial, or empty entry marked the cache warm")
	}
	write(current, key, "published")
	if !pdfCacheWarm(dir) {
		t.Fatal("published cache entry was missed")
	}
}
