package shell

import (
	"encoding/binary"
	"image"
	"image/color"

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
	// At 1× and 2× all integer device edges have exact logical coordinates.
	// Fractional sampling requires the entire image to preserve filter taps.
	if strips == nil || scale != 1 && scale != 2 ||
		img.Rect.Dx() != pdfPixel(r.W, scale) || img.Rect.Dy() != pdfPixel(r.H, scale) {
		drawPDFBitmap(l, img, r, scale)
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

type pdfPageBitmap struct {
	source *image.RGBA
	strips []pdfBitmapStrip
}

func (s *Shell) drawPDFPageBitmap(l *paint.List, view *pdfDocument, page int, img *image.RGBA, r geom.Rect, scale float32) {
	if !s.pptCPU || view.reader.night || scale != 1 && scale != 2 {
		drawPDFBitmap(l, view.reader.viewBitmap(img), r, scale)
		return
	}
	bitmap := view.renderer.bitmaps[page]
	if bitmap.source != img {
		bitmap = pdfPageBitmap{source: img, strips: newPDFBitmapStrips(img)}
		if view.renderer.bitmaps == nil {
			view.renderer.bitmaps = make(map[int]pdfPageBitmap)
		}
		view.renderer.bitmaps[page] = bitmap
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
