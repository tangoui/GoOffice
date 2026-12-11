package cache

import (
	"image"
	"testing"
)

func TestCacheLRU(t *testing.T) {
	c := New(32)
	a := Key{DocID: "one", Page: 0}
	b := Key{DocID: "two", Page: 1}
	z := Key{DocID: "one", Page: 2}
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	c.Put(a, img)
	c.Put(b, img)
	if _, ok := c.Get(a); !ok {
		t.Fatal("cache miss")
	}
	c.Put(z, img)
	if _, ok := c.Get(b); ok {
		t.Error("least recently used entry was retained")
	}
	if _, ok := c.Get(a); !ok {
		t.Error("recently used entry was evicted")
	}
	c.Purge("one")
	if _, ok := c.Get(z); ok {
		t.Error("entry retained after purge")
	}
}

func TestCacheRevInvalidates(t *testing.T) {
	c := New(16)
	key := Key{DocID: "doc", Page: 1, ScaleQ: 100, Rev: 1}
	c.Put(key, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	key.Rev++
	if _, ok := c.Get(key); ok {
		t.Error("different revision matched")
	}
}

func TestCacheResizePreservesRecentBitmap(t *testing.T) {
	cache := New(32)
	first, second := Key{Page: 1}, Key{Page: 2}
	bitmap := image.NewRGBA(image.Rect(0, 0, 2, 2))
	cache.Put(first, bitmap)
	cache.Put(second, bitmap)
	cache.Resize(16)
	if cache.Bytes() != 16 {
		t.Fatalf("cache retains %d bytes, want 16", cache.Bytes())
	}
	if img, ok := cache.Get(second); !ok || img != bitmap {
		t.Fatal("recent bitmap was evicted")
	}
}
