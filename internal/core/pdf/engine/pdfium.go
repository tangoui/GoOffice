package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"onepage-office/internal/core/pdf/cache"
	"onepage-office/internal/core/pdf/perftrace"

	pdfium "github.com/klippa-app/go-pdfium"
	pdfiumerr "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

type pdfEngine struct {
	pool    pdfium.Pool
	images  *cache.Cache
	workers []worker
	next    atomic.Uint64
	mu      sync.RWMutex // Guards pool lifetime.
}

type worker struct {
	pdfium.Pdfium
	busy chan struct{}
}

type pdfDoc struct {
	engine   *pdfEngine
	worker   *worker
	ref      references.FPDF_DOCUMENT
	source   []byte
	password string
	count    int
	pages    map[int]pageGeometry
	closed   bool
	revision int
}

type pageGeometry struct {
	width, height            float64
	rotation                 int
	left, bottom, right, top float64
}

func New(opts Options) (Engine, error) {
	n := opts.Instances
	if n < 0 {
		return nil, errors.New("pdf: instance count must be nonnegative")
	}
	if n == 0 {
		n = 2
	}
	pool, err := initPDFium(webassembly.Config{MaxTotal: n, MaxIdle: n, RuntimeConfig: runtimeConfig(opts)})
	if err != nil {
		return nil, err
	}
	e := &pdfEngine{pool: pool, images: cache.New(renderCacheBytes), workers: make([]worker, n)}
	for i := range e.workers {
		instance, err := pool.GetInstanceWithContext(context.Background())
		if err != nil {
			return nil, errors.Join(err, pool.Close())
		}
		e.workers[i] = worker{Pdfium: instance, busy: make(chan struct{}, 1)}
	}
	return e, nil
}

func runtimeConfig(opts Options) wazero.RuntimeConfig {
	config := wazero.NewRuntimeConfig()
	if opts.Interpreter {
		config = wazero.NewRuntimeConfigInterpreter()
	}
	config = config.WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if opts.CompilationCache != nil {
		config = config.WithCompilationCache(opts.CompilationCache)
	}
	return config
}

// WarmCompilationCache compiles the module without instantiating a PDF worker.
func WarmCompilationCache(dir string) error {
	ctx := context.Background()
	cache, err := wazero.NewCompilationCacheWithDir(dir)
	if err != nil {
		return err
	}
	defer cache.Close(ctx)
	pool, err := initPDFium(webassembly.Config{
		MaxTotal: 1, MaxIdle: 1,
		RuntimeConfig: runtimeConfig(Options{CompilationCache: cache}),
	})
	if err != nil {
		return err
	}
	return pool.Close()
}

func (e *pdfEngine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pool == nil {
		return nil
	}
	err := e.pool.Close()
	e.pool = nil
	e.images = nil
	return err
}

func (e *pdfEngine) Open(ctx context.Context, path, password string) (Doc, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := e.OpenBytes(ctx, data, password)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return doc, nil
}

func (e *pdfEngine) OpenBytes(ctx context.Context, data []byte, password string) (Doc, error) {
	defer perftrace.Start(ctx, "pdfium.decode")()
	d := &pdfDoc{
		engine: e,
		worker: &e.workers[(e.next.Add(1)-1)%uint64(len(e.workers))],
		pages:  make(map[int]pageGeometry),
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	if eof := bytes.LastIndex(data, []byte("%%EOF")); eof < 0 ||
		!bytes.Contains(data[:eof], []byte("startxref")) {
		return nil, ErrCorrupt
	}
	result, err := d.worker.OpenDocument(&requests.OpenDocument{File: &data, Password: &password})
	if err != nil {
		if errors.Is(err, pdfiumerr.ErrPassword) {
			return nil, ErrPassword
		}
		return nil, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	d.ref = result.Document
	count, err := d.worker.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.ref})
	if err == nil && count.PageCount > 0 && ctx.Err() == nil {
		d.count = count.PageCount
		d.source, d.password = bytes.Clone(data), password
		return d, nil
	}
	d.worker.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.ref})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, errors.Join(ErrCorrupt, err)
}

func (d *pdfDoc) acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d.engine.mu.RLock()
	if d.closed || d.engine.pool == nil {
		d.engine.mu.RUnlock()
		return nil, ErrClosed
	}
	select {
	case d.worker.busy <- struct{}{}:
		release := func() {
			<-d.worker.busy
			d.engine.mu.RUnlock()
		}
		if err := ctx.Err(); err != nil {
			release()
			return nil, err
		}
		return release, nil
	case <-ctx.Done():
		d.engine.mu.RUnlock()
		return nil, ctx.Err()
	}
}

func (d *pdfDoc) page(i int) requests.Page {
	return requests.Page{ByIndex: &requests.PageByIndex{Document: d.ref, Index: i}}
}

func (d *pdfDoc) validatePage(i int) error {
	if i < 0 || i >= d.count {
		return fmt.Errorf("%w: %d", ErrPage, i)
	}
	return nil
}

func (d *pdfDoc) PageCount() int { return d.count }

func (d *pdfDoc) Close() error {
	release, err := d.acquire(context.Background())
	if errors.Is(err, ErrClosed) {
		return nil
	}
	if err != nil {
		return err
	}
	defer release()
	d.closed = true
	d.source, d.password = nil, ""
	d.engine.images.Purge(string(d.ref))
	_, err = d.worker.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.ref})
	return err
}

func (d *pdfDoc) geometry(i int) (pageGeometry, error) {
	if err := d.validatePage(i); err != nil {
		return pageGeometry{}, err
	}
	if g, ok := d.pages[i]; ok {
		return g, nil
	}
	page := d.page(i)
	size, err := d.worker.GetPageSize(&requests.GetPageSize{Page: page})
	if err != nil {
		return pageGeometry{}, err
	}
	rotation, err := d.worker.FPDFPage_GetRotation(&requests.FPDFPage_GetRotation{Page: page})
	if err != nil {
		return pageGeometry{}, err
	}
	bounds, err := d.worker.FPDF_GetPageBoundingBox(&requests.FPDF_GetPageBoundingBox{Page: page})
	if err != nil {
		return pageGeometry{}, err
	}
	r := bounds.Rect
	g := pageGeometry{size.Width, size.Height, int(rotation.PageRotation) * 90,
		float64(r.Left), float64(r.Bottom), float64(r.Right), float64(r.Top)}
	d.pages[i] = g
	return g, nil
}

func (g pageGeometry) fromPDF(x, y float64) Point {
	switch g.rotation {
	case 90:
		return Point{y - g.bottom, x - g.left}
	case 180:
		return Point{g.right - x, y - g.bottom}
	case 270:
		return Point{g.top - y, g.right - x}
	default:
		return Point{x - g.left, g.top - y}
	}
}

func (d *pdfDoc) PageSize(i int) (float64, float64) {
	release, err := d.acquire(context.Background())
	if err != nil {
		return 0, 0
	}
	defer release()
	g, _ := d.geometry(i)
	return g.width, g.height
}

func (d *pdfDoc) PageRotation(i int) int {
	release, err := d.acquire(context.Background())
	if err != nil {
		return 0
	}
	defer release()
	g, _ := d.geometry(i)
	return g.rotation
}

func (d *pdfDoc) Metadata() Metadata {
	release, err := d.acquire(context.Background())
	if err != nil {
		return Metadata{}
	}
	defer release()
	result, err := d.worker.GetMetaData(&requests.GetMetaData{Document: d.ref})
	if err != nil {
		return Metadata{}
	}
	var m Metadata
	for _, tag := range result.Tags {
		switch tag.Tag {
		case "Title":
			m.Title = tag.Value
		case "Author":
			m.Author = tag.Value
		case "Subject":
			m.Subject = tag.Value
		case "Producer":
			m.Producer = tag.Value
		case "CreationDate":
			m.Created = parsePDFDate(tag.Value)
		case "ModDate":
			m.Modified = parsePDFDate(tag.Value)
		}
	}
	return m
}

func parsePDFDate(s string) time.Time {
	s = strings.ReplaceAll(strings.TrimPrefix(s, "D:"), "'", "")
	for _, layout := range []string{"20060102150405Z0700", "20060102150405", "200601021504", "2006010215", "20060102", "200601", "2006"} {
		if tm, err := time.Parse(layout, s); err == nil {
			return tm
		}
	}
	return time.Time{}
}

func (d *pdfDoc) Outline() []OutlineItem {
	release, err := d.acquire(context.Background())
	if err != nil {
		return nil
	}
	defer release()
	remaining := 10000
	return d.outlineChildren(nil, 0, &remaining)
}

func (d *pdfDoc) outlineChildren(parent *references.FPDF_BOOKMARK, depth int, remaining *int) []OutlineItem {
	if depth >= 64 || *remaining <= 0 {
		return nil
	}
	res, err := d.worker.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{Document: d.ref, Bookmark: parent})
	if err != nil {
		return nil
	}
	var out []OutlineItem
	for ref := res.Bookmark; ref != nil && *remaining > 0; {
		*remaining--
		title, err := d.worker.FPDFBookmark_GetTitle(&requests.FPDFBookmark_GetTitle{Bookmark: *ref})
		if err != nil {
			break
		}
		item := OutlineItem{Title: title.Title, Page: -1}
		dest, err := d.worker.FPDFBookmark_GetDest(&requests.FPDFBookmark_GetDest{Document: d.ref, Bookmark: *ref})
		if err == nil && dest.Dest != nil {
			d.outlineDestination(&item, *dest.Dest)
		}
		item.Children = d.outlineChildren(ref, depth+1, remaining)
		out = append(out, item)
		next, err := d.worker.FPDFBookmark_GetNextSibling(&requests.FPDFBookmark_GetNextSibling{Document: d.ref, Bookmark: *ref})
		if err != nil {
			break
		}
		ref = next.Bookmark
	}
	return out
}

func (d *pdfDoc) outlineDestination(item *OutlineItem, dest references.FPDF_DEST) {
	page, err := d.worker.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{Document: d.ref, Dest: dest})
	if err != nil || d.validatePage(page.Index) != nil {
		return
	}
	item.Page = page.Index
	pos, err := d.worker.FPDFDest_GetLocationInPage(&requests.FPDFDest_GetLocationInPage{Dest: dest})
	if err != nil {
		return
	}
	g, err := d.geometry(item.Page)
	if err != nil {
		return
	}
	x, y := g.left, g.top
	if pos.X != nil {
		x = float64(*pos.X)
	}
	if pos.Y != nil {
		y = float64(*pos.Y)
	}
	point := g.fromPDF(x, y)
	item.X, item.Y = point.X, point.Y
}
