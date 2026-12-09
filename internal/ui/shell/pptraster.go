package shell

import (
	"image"
	"math"
	"reflect"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type pptRasterKey struct {
	source image.Image
	device geom.Rect
}

type pptImageRaster struct {
	key     pptRasterKey
	img     *image.RGBA
	pending bool
}

// replace reuses the opaque interior of a translated picture at the same
// device geometry. The renderer still blends the picture's fractional edges.
func (r *pptImageRaster) replace(list *paint.List, start int, scale float32, post func(func())) {
	if scale != 1 && scale != 2 {
		return
	}
	transform := geom.Identity()
	masked := false
	type scope struct {
		transform geom.Affine
		masked    bool
	}
	var scopes [16]scope
	stack := scopes[:0]
	for i := start; i < len(list.Ops); i++ {
		switch op := list.Ops[i].(type) {
		case paint.PushTransform:
			stack = append(stack, scope{transform, masked})
			transform = transform.Mul(op.M)
		case paint.PushClip:
			stack = append(stack, scope{transform, masked})
			masked = masked || !op.Radii.IsZero() || !transform.AxisAligned() || transform.A != transform.D
		case paint.PushOpacity:
			stack = append(stack, scope{transform, masked})
			masked = true
		case paint.Pop:
			if len(stack) == 0 {
				return
			}
			last := stack[len(stack)-1]
			transform, masked = last.transform, last.masked
			stack = stack[:len(stack)-1]
		case paint.Image:
			if masked || transform.A != 1 || transform.D != 1 || transform.B != 0 || transform.C != 0 ||
				!op.Radii.IsZero() || op.Img == nil || reflect.TypeOf(op.Img).Kind() != reflect.Pointer {
				continue
			}
			bounds := transform.Bounds(op.Rect)
			device := geom.R(bounds.X*scale, bounds.Y*scale, bounds.W*scale, bounds.H*scale)
			if !paint.ImageDrawable(paint.Image{Img: op.Img, Rect: device}) || paint.ImageAligned(device, op.Img.Bounds().Size()) {
				continue
			}
			rect := image.Rect(int(math.Ceil(float64(device.X))), int(math.Ceil(float64(device.Y))),
				int(math.Floor(float64(device.Right()))), int(math.Floor(float64(device.Bottom()))))
			if rect.Dx() < 96 || rect.Dy() < 96 || int64(rect.Dx())*int64(rect.Dy()) > 1_500_000 {
				continue
			}
			key := pptRasterKey{op.Img, device}
			if r.key != key && !r.pending {
				r.pending = true
				sample := func() {
					img := samplePPTImage(key, rect)
					done := func() { r.key, r.img, r.pending = key, img, false }
					if post == nil {
						done()
					} else {
						post(done)
					}
				}
				if post == nil {
					sample()
				} else {
					go sample()
				}
			}
			if r.key != key || r.img == nil {
				continue
			}
			out := paint.List{Ops: append(make([]paint.Op, 0, len(list.Ops)+15), list.Ops[:i]...)}
			out.Transform(geom.Translate(-transform.E, -transform.F))
			inner := geom.R(float32(rect.Min.X)/scale, float32(rect.Min.Y)/scale, float32(rect.Dx())/scale, float32(rect.Dy())/scale)
			x, y := bounds.X-1, bounds.Y-1
			right, bottom := bounds.Right()+1, bounds.Bottom()+1
			for _, edge := range [...]geom.Rect{
				geom.R(x, y, right-x, inner.Y-y), geom.R(x, inner.Bottom(), right-x, bottom-inner.Bottom()),
				geom.R(x, inner.Y, inner.X-x, inner.H), geom.R(inner.Right(), inner.Y, right-inner.Right(), inner.H),
			} {
				out.Clip(edge, geom.Rad(0))
				out.DrawImage(op.Img, bounds, geom.Rad(0))
				out.Pop()
			}
			out.DrawImage(r.img, inner, geom.Rad(0))
			out.Pop()
			list.Ops = append(out.Ops, list.Ops[i+1:]...)
			return
		}
	}
}

func samplePPTImage(key pptRasterKey, rect image.Rectangle) *image.RGBA {
	opaque, ok := key.source.(interface{ Opaque() bool })
	if !ok || !opaque.Opaque() {
		return nil
	}
	w, h := paint.ImageReduction(key.source.Bounds(), key.device.W, key.device.H)
	source := paint.PrepareImage(key.source, w, h)
	out := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	for y := range rect.Dy() {
		v := (float32(y+rect.Min.Y) + 0.5 - key.device.Y) / key.device.H
		for x := range rect.Dx() {
			u := (float32(x+rect.Min.X) + 0.5 - key.device.X) / key.device.W
			out.SetRGBA(x, y, paint.SampleCatmullRom(source, u, v))
		}
	}
	return out
}
