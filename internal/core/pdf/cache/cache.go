// Package cache provides a byte-bounded LRU cache for PDF page images.
package cache

import (
	"container/list"
	"image"
	"image/color"
	"sync"
)

type Key struct {
	DocID             string
	Page, ScaleQ, Rev int
	Annotations       bool
	Background        color.NRGBA
	Width, Height     int
	Clip              image.Rectangle
}

type entry struct {
	key Key
	img *image.RGBA
}

// Cache is safe for concurrent use. Images are shared and must be treated as immutable.
type Cache struct {
	mu             sync.Mutex
	maxBytes, used int64
	order          list.List
	entries        map[Key]*list.Element
}

func New(maxBytes int64) *Cache {
	return &Cache{maxBytes: maxBytes, entries: make(map[Key]*list.Element)}
}

func (c *Cache) Bytes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.used
}

// Resize changes the byte limit and evicts least recently used images first.
func (c *Cache) Resize(maxBytes int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.maxBytes = max(0, maxBytes)
	for c.used > c.maxBytes {
		c.remove(c.order.Back())
	}
}

func (c *Cache) Get(key Key) (*image.RGBA, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(el)
	return el.Value.(entry).img, true
}

func (c *Cache) Put(key Key, img *image.RGBA) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.entries[key]; old != nil {
		c.remove(old)
	}
	if img == nil || int64(len(img.Pix)) > c.maxBytes || c.maxBytes <= 0 {
		return
	}
	n := int64(len(img.Pix))
	for c.used > c.maxBytes-n {
		c.remove(c.order.Back())
	}
	c.entries[key] = c.order.PushFront(entry{key, img})
	c.used += n
}

func (c *Cache) Purge(docID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, el := range c.entries {
		if key.DocID == docID {
			c.remove(el)
		}
	}
}

func (c *Cache) remove(el *list.Element) {
	e := el.Value.(entry)
	delete(c.entries, e.key)
	c.used -= int64(len(e.img.Pix))
	c.order.Remove(el)
}
