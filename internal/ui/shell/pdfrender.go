package shell

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"image/color"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/cache"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/perftrace"
)

const pdfMaxPixels = 6_000_000

// pdfRenderQueue coalesces scroll and zoom updates before rendering. A new
// viewport cancels the previous batch, including between native render calls.
type pdfRenderQueue struct {
	cancel context.CancelFunc
	serial sync.Mutex
}

func (q *pdfRenderQueue) request(delay time.Duration, pages []int, render func(context.Context, int)) {
	q.requestWithPrefetch(delay, pages, len(pages), render)
}

// A superseded render can only yield between PDFium calls. Let the visible
// pages start first and hold off on speculative calls during an active zoom.
func (q *pdfRenderQueue) requestWithPrefetch(delay time.Duration, pages []int, visible int, render func(context.Context, int)) {
	q.stop()
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel
	go func() {
		run := func(batch []int) {
			q.serial.Lock()
			defer q.serial.Unlock()
			for _, page := range batch {
				if ctx.Err() != nil {
					return
				}
				render(ctx, page)
			}
		}
		if waitForPDFRender(ctx, delay) {
			run(pages[:visible])
		}
		if visible < len(pages) && waitForPDFRender(ctx, 200*time.Millisecond) {
			run(pages[visible:])
		}
	}()
}

func waitForPDFRender(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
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
	bitmaps  map[int]pdfPageBitmap
	zoom     int
}

func pdfImageDelay(previous, zoom int) time.Duration {
	if previous != zoom {
		return 12 * time.Millisecond
	}
	return 45 * time.Millisecond
}

func (s *Shell) requestPDFImages(d *pdfDocument, pages []int, pixelScale float32) {
	if s.pdf.post == nil {
		return
	}
	keys := make([]cache.Key, 0, len(pages))
	for _, page := range pages {
		p := d.Layout.Pages[page]
		scale := float64(p.W*pixelScale) / d.Sizes[page][0]
		keys = append(keys, cache.Key{DocID: d.id, Page: page, ScaleQ: max(1, int(math.Round(scale*1000))), Rev: d.Revision, Annotations: !d.HideAnnots, Width: pdfPixel(p.W, pixelScale), Height: pdfPixel(p.H, pixelScale)})
	}
	if slices.Equal(keys, d.renderer.lastKeys) {
		return
	}
	delay := pdfImageDelay(d.renderer.zoom, d.Zoom)
	if len(d.renderer.lastKeys) == 0 {
		delay = 0
	}
	d.renderer.lastKeys = keys
	d.renderer.zoom = d.Zoom
	for page := range d.renderer.bitmaps {
		if !slices.Contains(pages, page) {
			delete(d.renderer.bitmaps, page)
		}
	}
	visible := d.Layout.Visible(d.ScrollY, d.ViewportH, 0)
	var missing, prefetch []int
	for i, key := range keys {
		if _, ok := s.pdf.images.Get(key); ok {
			d.renderer.previous[key.Page] = key
		} else {
			if key.Page == d.Current {
				missing = append([]int{i}, missing...)
			} else if slices.Contains(visible, key.Page) {
				missing = append(missing, i)
			} else {
				prefetch = append(prefetch, i)
			}
		}
	}
	n := len(missing)
	missing = append(missing, prefetch...)
	if len(missing) == 0 {
		d.renderer.queue.stop()
		return
	}
	post, images, observe := s.pdf.post, s.pdf.images, s.pdf.observe
	dequeued := sync.OnceFunc(perftrace.Start(perftrace.WithObserver(context.Background(), observe), "pdf.queue_wait"))
	d.renderer.queue.requestWithPrefetch(delay, missing, n, func(ctx context.Context, i int) {
		key := keys[i]
		ctx = perftrace.WithObserver(ctx, observe)
		dequeued()
		var img *image.RGBA
		render := perftrace.Start(ctx, "pdf.render_with_session")
		err := d.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			img, err = doc.Render(ctx, key.Page, float64(key.ScaleQ)/1000, engine.RenderOpt{Annotations: key.Annotations, MaxPixels: pdfMaxPixels, PixelSize: image.Pt(key.Width, key.Height), SkipCache: true})
			return err
		})
		render()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			post(func() { d.renderError = fmt.Sprintf(i18n.T("pdf.render.couldnTLoadPage"), key.Page+1, err) })
			return
		}
		posted := perftrace.Start(ctx, "pdf.post_wait")
		post(func() {
			posted()
			if d.closed || !slices.Contains(d.renderer.lastKeys, key) {
				return
			}
			images.Put(key, img)
			d.renderer.previous[key.Page] = key
			d.renderError = ""
			s.readPDFGeometry(d)
			s.warmPDFCache()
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

func pdfPixel(v, scale float32) int {
	return int(math.Round(float64(v * scale)))
}

// Rasterize at the device dimensions on the render worker. Pixel-aligned
// placement keeps scrolling on Tango's one-texel sampling path.
func drawPDFBitmap(l *paint.List, img *image.RGBA, r geom.Rect, scale float32) {
	if img.Bounds().Dx() == pdfPixel(r.W, scale) && img.Bounds().Dy() == pdfPixel(r.H, scale) {
		r = geom.R(float32(pdfPixel(r.X, scale))/scale, float32(pdfPixel(r.Y, scale))/scale,
			float32(img.Bounds().Dx())/scale, float32(img.Bounds().Dy())/scale)
	}
	l.DrawImage(img, r, geom.Rad(0))
}

// A paper edge only casts a narrow shadow outside the opaque page. Painting
// the strips avoids compositing a page-sized blur underneath that page.
func paintPDFPaperEdge(l *paint.List, r geom.Rect) {
	for i, alpha := range []uint8{21, 13, 7, 4, 2} {
		d := float32(i)
		ink := color.NRGBA{A: alpha}
		l.Fill(geom.R(r.X-d-1, r.Y, 1, r.H), geom.Rad(0), ink)
		l.Fill(geom.R(r.Right()+d, r.Y, 1, r.H), geom.Rad(0), ink)
		l.Fill(geom.R(r.X-d-1, r.Bottom()+d, r.W+2*d+2, 1), geom.Rad(0), ink)
	}
}
