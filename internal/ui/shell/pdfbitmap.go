package shell

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"runtime"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/pdf/cache"
)

type pdfBitmapStrip struct {
	offset image.Point
	image  *image.RGBA
}

// A sparse PDF raster can use solid fills for its white margins and sample
// only the rows with ink. Strip images share the original raster's pixels.
func newPDFBitmapStrips(img *image.RGBA) []pdfBitmapStrip {
	const maxStrips = 48
	bounds := img.Bounds()
	strips := make([]pdfBitmapStrip, 0, 8)
	var band image.Rectangle
	area := 0
	for y := bounds.Min.Y; y <= bounds.Max.Y; y++ {
		left, right := bounds.Max.X, bounds.Min.X
		if y < bounds.Max.Y {
			offset := img.PixOffset(bounds.Min.X, y)
			row := img.Pix[offset : offset+bounds.Dx()*4]
			for x := range bounds.Dx() {
				pixel := binary.LittleEndian.Uint32(row[x*4:])
				if pixel>>24 != 255 {
					return nil
				}
				if pixel != 0xffffffff {
					left, right = min(left, bounds.Min.X+x), bounds.Min.X+x+1
				}
			}
		}
		if left < right {
			band = band.Union(image.Rect(left, y, right, y+1))
			continue
		}
		if band.Empty() {
			continue
		}
		area += band.Dx() * band.Dy()
		if len(strips) == maxStrips || area*2 >= bounds.Dx()*bounds.Dy() {
			return nil
		}
		strip := img.SubImage(band).(*image.RGBA)
		strip.Rect = strip.Rect.Sub(band.Min)
		strips = append(strips, pdfBitmapStrip{offset: band.Min.Sub(bounds.Min), image: strip})
		band = image.Rectangle{}
	}
	return strips
}

func drawPDFBitmapStrips(l *paint.List, img *image.RGBA, strips []pdfBitmapStrip, r geom.Rect, scale float32) {
	if strips == nil || scale != 1 && scale != 2 {
		drawPDFBitmap(l, img, r, scale)
		return
	}
	if img.Rect.Dx() != pdfPixel(r.W, scale) || img.Rect.Dy() != pdfPixel(r.H, scale) {
		// The clipped transition regressed Ctrl+wheel P95 on Windows.
		if runtime.GOOS == "windows" {
			drawPDFBitmap(l, img, r, scale)
			return
		}
		drawScaledPDFBitmapStrips(l, img, strips, r, scale)
		return
	}
	r = geom.R(float32(pdfPixel(r.X, scale))/scale, float32(pdfPixel(r.Y, scale))/scale,
		float32(img.Rect.Dx())/scale, float32(img.Rect.Dy())/scale)
	l.Fill(r, geom.Rad(0), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	for _, strip := range strips {
		l.DrawImage(strip.image, geom.R(r.X+float32(strip.offset.X)/scale, r.Y+float32(strip.offset.Y)/scale,
			float32(strip.image.Rect.Dx())/scale, float32(strip.image.Rect.Dy())/scale), geom.Rad(0))
	}
}

func drawScaledPDFBitmapStrips(l *paint.List, img *image.RGBA, strips []pdfBitmapStrip, r geom.Rect, scale float32) {
	// Keep the full source and destination rectangles so each painted pixel
	// uses exactly the same filter taps as the original full image.
	x, y, w, h := r.X*scale, r.Y*scale, r.W*scale, r.H*scale
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	floor := func(v float32) int { return int(math.Floor(float64(v))) }
	ceil := func(v float32) int { return int(math.Ceil(float64(v))) }
	if w < 2 || h < 2 || width > 2*ceil(w) || height > 2*ceil(h) {
		l.DrawImage(img, r, geom.Rad(0))
		return
	}
	outer := image.Rect(floor(x), floor(y), ceil(x+w), ceil(y+h))
	inner := image.Rect(ceil(x), ceil(y), floor(x+w), floor(y+h))
	logical := func(b image.Rectangle) geom.Rect {
		return geom.R(float32(b.Min.X)/scale, float32(b.Min.Y)/scale, float32(b.Dx())/scale, float32(b.Dy())/scale)
	}
	drawClipped := func(b image.Rectangle) {
		if b.Empty() {
			return
		}
		l.Clip(logical(b), geom.Rad(0))
		l.DrawImage(img, r, geom.Rad(0))
		l.Pop()
	}
	// The fractional outer edges still use the original coverage and blend.
	drawClipped(image.Rect(outer.Min.X, outer.Min.Y, outer.Max.X, inner.Min.Y))
	drawClipped(image.Rect(outer.Min.X, inner.Max.Y, outer.Max.X, outer.Max.Y))
	drawClipped(image.Rect(outer.Min.X, inner.Min.Y, inner.Min.X, inner.Max.Y))
	drawClipped(image.Rect(inner.Max.X, inner.Min.Y, outer.Max.X, inner.Max.Y))
	l.Fill(logical(inner), geom.Rad(0), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	sx, sy := w/float32(width), h/float32(height)
	for _, strip := range strips {
		// Bicubic sampling reaches two source pixels outside the ink.
		drawClipped(image.Rect(
			floor(x+float32(strip.offset.X-2)*sx),
			floor(y+float32(strip.offset.Y-2)*sy),
			ceil(x+float32(strip.offset.X+strip.image.Rect.Dx()+2)*sx),
			ceil(y+float32(strip.offset.Y+strip.image.Rect.Dy()+2)*sy),
		).Intersect(inner))
	}
}

type pdfPageBitmap struct {
	source *image.RGBA
	strips []pdfBitmapStrip
}

func (r *pdfRenderer) rememberBitmap(page int, bitmap pdfPageBitmap) {
	if r.bitmaps == nil {
		r.bitmaps = make(map[int]pdfPageBitmap)
	}
	r.bitmaps[page] = bitmap
}

func (s *Shell) drawPDFPageBitmap(l *paint.List, view *pdfDocument, page int, img *image.RGBA, r geom.Rect, scale float32) {
	if !s.pptCPU || view.reader.night || scale != 1 && scale != 2 {
		drawPDFBitmap(l, view.reader.viewBitmap(img), r, scale)
		return
	}
	bitmap := view.renderer.bitmaps[page]
	if bitmap.source != img {
		bitmap = pdfPageBitmap{source: img, strips: newPDFBitmapStrips(img)}
		view.renderer.rememberBitmap(page, bitmap)
	}
	drawPDFBitmapStrips(l, img, bitmap.strips, r, scale)
}

func pdfRasterRect(r geom.Rect, key cache.Key, scale float32) geom.Rect {
	if key.Clip.Empty() {
		return r
	}
	if key.Width == pdfPixel(r.W, scale) && key.Height == pdfPixel(r.H, scale) {
		// Keep the same pixel origin the full-page bitmap would use.
		return geom.R(
			float32(pdfPixel(r.X, scale)+key.Clip.Min.X)/scale,
			float32(pdfPixel(r.Y, scale)+key.Clip.Min.Y)/scale,
			float32(key.Clip.Dx())/scale, float32(key.Clip.Dy())/scale,
		)
	}
	sx, sy := r.W/float32(key.Width), r.H/float32(key.Height)
	return geom.R(r.X+float32(key.Clip.Min.X)*sx, r.Y+float32(key.Clip.Min.Y)*sy,
		float32(key.Clip.Dx())*sx, float32(key.Clip.Dy())*sy)
}
