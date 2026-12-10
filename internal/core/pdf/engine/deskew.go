package engine

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// DeskewPages rotates page content around the center of each displayed page.
func DeskewPages(ctx context.Context, doc Doc, pages []int, clockwise float64) ([]byte, error) {
	if len(pages) == 0 || clockwise == 0 || math.IsNaN(clockwise) || math.Abs(clockwise) > 15 {
		return nil, errors.New("pdf: deskew angle must be within 15 degrees")
	}
	corrections := make([]DeskewPage, len(pages))
	for i, page := range pages {
		corrections[i] = DeskewPage{Page: page, Angle: clockwise}
	}
	return ApplyDeskew(ctx, doc, corrections)
}

type DeskewPage struct {
	Page  int
	Angle float64 // Clockwise degrees in displayed page coordinates.
}

func ApplyDeskew(ctx context.Context, doc Doc, pages []DeskewPage) ([]byte, error) {
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		for _, correction := range pages {
			if err := ctx.Err(); err != nil {
				return err
			}
			i, clockwise := correction.Page, correction.Angle
			if math.IsNaN(clockwise) || math.Abs(clockwise) > 15 {
				return errors.New("pdf: deskew angle must be within 15 degrees")
			}
			if clockwise == 0 {
				continue
			}
			sn, cs := math.Sincos(-clockwise * math.Pi / 180)
			g, err := d.geometry(i)
			if err != nil {
				return err
			}
			page := d.page(i)
			x, y := (g.left+g.right)/2, (g.bottom+g.top)/2
			matrix := structs.FPDF_FS_MATRIX{
				A: float32(cs), B: float32(sn), C: float32(-sn), D: float32(cs),
				E: float32(x - cs*x + sn*y), F: float32(y - sn*x - cs*y),
			}
			if _, err := d.worker.FPDFPage_TransFormWithClip(&requests.FPDFPage_TransFormWithClip{Page: page, Matrix: &matrix}); err != nil {
				return err
			}
			if _, err := d.worker.FPDFPage_TransformAnnots(&requests.FPDFPage_TransformAnnots{Page: page, Transform: matrix}); err != nil {
				return err
			}
		}
		return nil
	})
}

func DetectDeskew(ctx context.Context, doc Doc, page int) (float64, error) {
	im, err := doc.Render(ctx, page, 1, RenderOpt{MaxPixels: 900_000, SkipCache: true})
	if err != nil {
		return 0, err
	}
	return EstimateDeskew(ctx, im)
}

// EstimateDeskew finds the rotation that concentrates dark pixels in
// horizontal bands. Sampling and a coarse-to-fine search bound the work.
func EstimateDeskew(ctx context.Context, im image.Image) (float64, error) {
	r := im.Bounds()
	stride := max(1, (max(r.Dx(), r.Dy())+719)/720)
	w, h := r.Dx()/stride, r.Dy()/stride
	marginX, marginY := w/20, h/20
	var ink []image.Point
	for y := marginY; y < h-marginY; y++ {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		for x := marginX; x < w-marginX; x++ {
			pixel := im.At(r.Min.X+x*stride, r.Min.Y+y*stride)
			if color.GrayModel.Convert(pixel).(color.Gray).Y < 155 {
				ink = append(ink, image.Pt(x-w/2, y+h/2))
			}
		}
	}
	if len(ink) < 30 || len(ink) > w*h/2 {
		return 0, ctx.Err()
	}
	bins := make([]int, 2*h+w+2)
	score := func(angle float64) int64 {
		clear(bins)
		slope := math.Tan(angle * math.Pi / 180)
		for _, p := range ink {
			bins[int(math.Round(float64(p.Y)+float64(p.X)*slope))+w/2]++
		}
		var sum int64
		for _, n := range bins {
			sum += int64(n) * int64(n)
		}
		return sum
	}
	zero := score(0)
	best, angle := zero, 0.0
	for a := -15; a <= 15; a++ {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if n := score(float64(a)); n > best {
			best, angle = n, float64(a)
		}
	}
	coarse := angle
	for d := -9; d <= 9; d++ {
		a := coarse + float64(d)/10
		if math.Abs(a) <= 15 {
			if n := score(a); n > best {
				best, angle = n, a
			}
		}
	}
	if best < zero+zero/50 || math.Abs(angle) < .15 {
		return 0, ctx.Err()
	}
	return angle, ctx.Err()
}

func DeskewPreview(src *image.RGBA, clockwise float64) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	r := dst.Bounds()
	cx, cy := float64(r.Min.X+r.Max.X-1)/2, float64(r.Min.Y+r.Max.Y-1)/2
	sn, cs := math.Sincos(clockwise * math.Pi / 180)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			sx := int(math.Round(cx + dx*cs + dy*sn))
			sy := int(math.Round(cy - dx*sn + dy*cs))
			if image.Pt(sx, sy).In(r) {
				dst.SetRGBA(x, y, src.RGBAAt(sx, sy))
			} else {
				dst.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	return dst
}
