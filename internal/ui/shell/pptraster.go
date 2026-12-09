package shell

import (
	"image"
	"image/color"
	"image/draw"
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

type pptThumbKey struct {
	pptRasterKey
	paper color.NRGBA
}

type pptThumbRasters map[pptThumbKey]*image.RGBA

// Draw keeps the curved and fractionally covered edges on the original
// sampling path. Integer device-pixel scroll offsets reuse the interior.
func (cache *pptThumbRasters) draw(l *paint.List, source image.Image, r geom.Rect, scale float32, paper color.NRGBA) {
	const radius = 2
	device := geom.R(r.X*scale, r.Y*scale, r.W*scale, r.H*scale)
	if paper.A != 255 || (scale != 1 && scale != 2) || !paint.ImageDrawable(paint.Image{Img: source, Rect: device}) {
		l.DrawImage(source, r, geom.Rad(radius))
		return
	}
	if _, ok := source.(*image.RGBA); !ok {
		l.DrawImage(source, r, geom.Rad(radius))
		return
	}
	origin := image.Pt(int(math.Floor(float64(device.X))), int(math.Floor(float64(device.Y))))
	device.X -= float32(origin.X)
	device.Y -= float32(origin.Y)
	margin := float64(radius*scale) + 1
	interior := image.Rect(int(math.Ceil(float64(device.X)+margin)), int(math.Ceil(float64(device.Y)+margin)),
		int(math.Floor(float64(device.Right())-margin)), int(math.Floor(float64(device.Bottom())-margin)))
	key := pptThumbKey{pptRasterKey{source, device}, paper}
	img, found := (*cache)[key]
	if !found && !interior.Empty() {
		frame := &paint.List{Background: paper}
		frame.DrawImage(source, device, geom.Rad(radius*scale))
		cpu := paint.NewCPU()
		if err := cpu.Render(frame, geom.Size{W: device.Right(), H: device.Bottom()}, 1); err == nil {
			img = image.NewRGBA(image.Rect(0, 0, interior.Dx(), interior.Dy()))
			draw.Draw(img, img.Bounds(), cpu.Image(), interior.Min, draw.Src)
		}
		if *cache == nil {
			*cache = make(pptThumbRasters)
		}
		if len(*cache) >= 48 {
			for old := range *cache {
				delete(*cache, old)
				break
			}
		}
		(*cache)[key] = img
	}
	if img == nil {
		l.DrawImage(source, r, geom.Rad(radius))
		return
	}
	interior = interior.Add(origin)
	inner := geom.R(float32(interior.Min.X)/scale, float32(interior.Min.Y)/scale,
		float32(interior.Dx())/scale, float32(interior.Dy())/scale)
	paintPPTImageInterior(l, source, r, geom.Rad(radius), inner, img)
}

func paintPPTImageInterior(l *paint.List, source image.Image, r geom.Rect, radii geom.Radii, inner geom.Rect, img *image.RGBA) {
	x, y, right, bottom := r.X-1, r.Y-1, r.Right()+1, r.Bottom()+1
	for _, edge := range [...]geom.Rect{
		geom.R(x, y, right-x, inner.Y-y), geom.R(x, inner.Bottom(), right-x, bottom-inner.Bottom()),
		geom.R(x, inner.Y, inner.X-x, inner.H), geom.R(inner.Right(), inner.Y, right-inner.Right(), inner.H),
	} {
		l.Clip(edge, geom.Rad(0))
		l.DrawImage(source, r, radii)
		l.Pop()
	}
	l.DrawImage(img, inner, geom.Rad(0))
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
			paintPPTImageInterior(&out, op.Img, bounds, geom.Rad(0), inner, r.img)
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
