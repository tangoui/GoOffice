package shell

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"sync"
	"time"

	"gooffice/internal/pdf/cache"
	"gooffice/internal/pdf/engine"
)

const pdfMaxPixels = 6_000_000

// pdfRenderQueue coalesces scroll and zoom updates before rendering. A new
// viewport cancels the previous batch, including between native render calls.
type pdfRenderQueue struct {
	cancel context.CancelFunc
	serial sync.Mutex
}

func (q *pdfRenderQueue) request(delay time.Duration, pages []int, render func(context.Context, int)) {
	q.stop()
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel
	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		q.serial.Lock()
		defer q.serial.Unlock()
		for _, page := range pages {
			if ctx.Err() != nil {
				break
			}
			render(ctx, page)
		}
	}()
}

func (q *pdfRenderQueue) stop() {
	if q.cancel != nil {
		q.cancel()
		q.cancel = nil
	}
}

type pdfRenderer struct {
	queue    pdfRenderQueue
	lastKeys []cache.Key
	previous map[int]cache.Key
}

func (s *Shell) requestPDFImages(d *pdfDocument, pages []int, pixelScale float32) {
	if s.pdf.post == nil {
		return
	}
	keys := make([]cache.Key, 0, len(pages))
	for _, page := range pages {
		p := d.Layout.Pages[page]
		scale := float64(p.W*pixelScale) / d.Sizes[page][0]
		keys = append(keys, cache.Key{DocID: d.id, Page: page, ScaleQ: max(1, int(math.Round(scale*1000))), Rev: d.Revision, Annotations: !d.HideAnnots})
	}
	if slices.Equal(keys, d.renderer.lastKeys) {
		return
	}
	first := len(d.renderer.lastKeys) == 0
	d.renderer.lastKeys = keys
	var missing []int
	for i, key := range keys {
		if _, ok := s.pdf.images.Get(key); ok {
			d.renderer.previous[key.Page] = key
		} else {
			missing = append(missing, i)
		}
	}
	delay := 45 * time.Millisecond
	if first {
		delay = 0
	}
	post, images := s.pdf.post, s.pdf.images
	d.renderer.queue.request(delay, missing, func(ctx context.Context, i int) {
		key := keys[i]
		var img *image.RGBA
		err := d.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			img, err = doc.Render(ctx, key.Page, float64(key.ScaleQ)/1000, engine.RenderOpt{Annotations: key.Annotations, MaxPixels: pdfMaxPixels})
			return err
		})
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			post(func() { d.renderError = fmt.Sprintf("页面 %d 加载失败：%v", key.Page+1, err) })
			return
		}
		post(func() {
			if d.closed || !slices.Contains(d.renderer.lastKeys, key) {
				return
			}
			images.Put(key, img)
			d.renderer.previous[key.Page] = key
			d.renderError = ""
			s.readPDFGeometry(d)
		})
	})
}

func (s *Shell) pdfImage(d *pdfDocument, page int) *image.RGBA {
	key, ok := d.renderer.previous[page]
	if !ok || key.Annotations != !d.HideAnnots {
		return nil
	}
	img, _ := s.pdf.images.Get(key)
	return img
}

func (s *Shell) readPDFGeometry(d *pdfDocument) {
	if !d.geometryPending || s.pdf.post == nil {
		return
	}
	d.geometryPending = false
	ctx, cancel := context.WithCancel(context.Background())
	d.geometryCancel = cancel
	count, post := len(d.Sizes), s.pdf.post
	go func() {
		for start := 1; start < count; start += 12 {
			if ctx.Err() != nil {
				return
			}
			end := min(start+12, count)
			sizes := make([][2]float64, end-start)
			rotations := make([]int, end-start)
			err := d.Session.WithDoc(func(doc engine.Doc) error {
				for i := start; i < end; i++ {
					if err := ctx.Err(); err != nil {
						return err
					}
					sizes[i-start][0], sizes[i-start][1] = doc.PageSize(i)
					rotations[i-start] = doc.PageRotation(i)
				}
				return nil
			})
			if err != nil {
				return
			}
			post(func() {
				if d.closed || ctx.Err() != nil {
					return
				}
				if !slices.Equal(d.Sizes[start:end], sizes) || !slices.Equal(d.Rotations[start:end], rotations) {
					copy(d.Sizes[start:end], sizes)
					copy(d.Rotations[start:end], rotations)
					d.Zoom = 0
				}
			})
		}
	}()
}
