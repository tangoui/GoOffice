package ofd

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"sync"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/fontscan"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/math/f64"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"onepage-office/internal/core/pdf/engine"
)

const maxRenderPixels = 20_000_000

type fonts struct {
	doc      *Document
	embedded map[string]*font.Face
	regular  *font.Face
}

var systemFonts struct {
	sync.Mutex
	catalog   *fontscan.FontMap
	attempted bool
}

func newFonts(doc *Document) *fonts {
	return &fonts{doc: doc, embedded: map[string]*font.Face{}}
}

func (f *fonts) glyph(spec fontResource, r rune, glyph uint16, explicit bool) (*font.Face, font.GID) {
	if spec.file != "" {
		face, seen := f.embedded[spec.file]
		if !seen {
			if data, err := f.doc.archive.Read(spec.file); err == nil {
				if faces, err := font.ParseTTC(bytes.NewReader(data)); err == nil && len(faces) > 0 {
					face = faces[0]
				}
			}
			f.embedded[spec.file] = face
		}
		if face != nil {
			if explicit {
				return face, font.GID(glyph)
			}
			if id, ok := face.NominalGlyph(r); ok {
				return face, id
			}
		}
	}
	systemFonts.Lock()
	defer systemFonts.Unlock()
	if spec.name != "" || spec.family != "" || r >= 0x3000 {
		if !systemFonts.attempted {
			systemFonts.attempted = true
			m := fontscan.NewFontMap(discardFontLogs{})
			if m.UseSystemFonts("") == nil {
				systemFonts.catalog = m
			}
		}
		if m := systemFonts.catalog; m != nil {
			m.SetQuery(fontscan.Query{Families: []string{spec.name, spec.family}})
			if face := m.ResolveFace(r); face != nil {
				if id, ok := face.NominalGlyph(r); ok {
					// Face caches are mutable. Take a private Face per rendering pass.
					return font.NewFace(face.Font), id
				}
			}
		}
	}
	if f.regular == nil {
		f.regular, _ = font.ParseTTF(bytes.NewReader(goregular.TTF))
	}
	if f.regular != nil {
		id, _ := f.regular.NominalGlyph(r)
		return f.regular, id
	}
	return nil, 0
}

type discardFontLogs struct{}

func (discardFontLogs) Printf(string, ...interface{}) {}

func (d *Document) Render(ctx context.Context, i int, scale float64, opt engine.RenderOpt) (*image.RGBA, error) {
	return d.render(ctx, i, scale, opt, false)
}

func (d *Document) render(ctx context.Context, i int, scale float64, opt engine.RenderOpt, transparent bool) (*image.RGBA, error) {
	w, h := d.PageSize(i)
	if w == 0 || h == 0 {
		return nil, engine.ErrPage
	}
	size, err := rasterSize(w, h, scale, opt)
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
	bg := opt.Background
	if bg.A == 0 && !transparent {
		bg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	}
	draw.Draw(out, out.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	p := &d.pages[i]
	sx, sy := float64(size.X)/p.box.w, float64(size.Y)/p.box.h
	view := matrix{sx, 0, 0, sy, -p.box.x * sx, -p.box.y * sy}
	fonts := newFonts(d)
	layers := [][]object{p.earlier, p.content, p.later}
	if opt.Annotations {
		layers = append(layers, p.annotations)
	}
	layers = append(layers, p.seals)
	for _, layer := range layers {
		for _, obj := range layer {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if obj.alpha == 0 || !validTransform(obj.transform) {
				continue
			}
			transform := view.mul(obj.transform)
			switch {
			case obj.text != nil:
				fill := withAlpha(obj.fill, obj.alpha)
				if fill.A == 0 {
					continue
				}
				obj.glyphs(fonts, true, func(g glyph) {
					drawGlyph(out, transform, fill, g)
				})
			case len(obj.path) > 0:
				fillPath(out, obj.path, transform, withAlpha(obj.fill, obj.alpha))
				if obj.stroke.A != 0 {
					fillPath(out, strokeOutline(obj.path, obj.lineWidth), transform, withAlpha(obj.stroke, obj.alpha))
				}
			case obj.image != "" || obj.imageData != nil:
				d.drawImage(ctx, out, obj, transform)
			}
		}
	}
	return out, ctx.Err()
}

func validTransform(m matrix) bool {
	for _, v := range m {
		if math.IsNaN(v) || math.Abs(v) > 1e8 {
			return false
		}
	}
	return true
}

func rasterSize(w, h, scale float64, opt engine.RenderOpt) (image.Point, error) {
	limit := opt.MaxPixels
	if limit <= 0 {
		limit = maxRenderPixels
	}
	limit = min(limit, maxRenderPixels)
	if size := opt.PixelSize; size.X > 0 && size.Y > 0 {
		if size.X > limit/size.Y {
			return image.Point{}, fmt.Errorf("OFD 页面位图超过大小限制")
		}
		return size, nil
	}
	if !(scale > 0) || math.IsInf(scale, 0) {
		return image.Point{}, fmt.Errorf("无效的 OFD 渲染比例")
	}
	scale = min(scale, math.Sqrt(float64(limit)/(w*h)))
	x, y := max(1, int(math.Ceil(w*scale))), max(1, int(math.Ceil(h*scale)))
	if x > limit/y {
		if x >= y {
			x = max(1, limit/y)
		} else {
			y = max(1, limit/x)
		}
	}
	return image.Pt(x, y), nil
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = uint8(uint16(c.A) * uint16(a) / 255)
	return c
}

func (d *Document) drawImage(ctx context.Context, dst *image.RGBA, obj object, transform matrix) {
	data := obj.imageData
	if data == nil {
		var err error
		data, err = d.archive.Read(obj.image)
		if err != nil {
			return
		}
	}
	src, err := decodeImage(data)
	if err != nil && obj.imageData != nil && len(data) <= 8<<20 && bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		// A seal picture can itself be a one-page OFD. Nested signatures
		// are skipped so a seal cannot create recursive rendering work.
		if seal, openErr := read(ctx, bytes.NewReader(data), int64(len(data)), false); openErr == nil {
			src, err = seal.render(ctx, 0, 1, engine.RenderOpt{MaxPixels: 1_000_000}, true)
		}
	}
	if err != nil {
		return
	}
	s := src.Bounds()
	w, h := obj.bounds.w, obj.bounds.h
	if obj.imageUnit {
		w, h = 1, 1
	}
	m := transform.mul(matrix{w / float64(s.Dx()), 0, 0, h / float64(s.Dy()), 0, 0}).mul(translation(-float64(s.Min.X), -float64(s.Min.Y)))
	if !validTransform(m) {
		return
	}
	opts := &xdraw.Options{}
	if obj.alpha < 255 {
		opts.SrcMask = image.NewUniform(color.Alpha{A: obj.alpha})
	}
	xdraw.BiLinear.Transform(dst, f64.Aff3{m[0], m[2], m[4], m[1], m[3], m[5]}, src, s, xdraw.Over, opts)
}

func decodeImage(data []byte) (image.Image, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width <= 0 || c.Height <= 0 || c.Width > maxRenderPixels/c.Height {
		return nil, fmt.Errorf("OFD 图片不可读取或尺寸超出限制")
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	return im, err
}

type glyph struct {
	r                            rune
	x, y, advance, size, stretch float64
	face                         *font.Face
	id                           font.GID
}

func (obj object) glyphs(fonts *fonts, paint bool, use func(glyph)) {
	t := obj.text
	for _, code := range t.codes {
		x, y := code.x, code.y
		index := 0
		for _, r := range code.text {
			explicitID, explicit := code.glyphs[index]
			var face *font.Face
			var id font.GID
			if paint || index >= len(code.dx) {
				face, id = fonts.glyph(t.font, r, explicitID, explicit)
			}
			advance := t.size * t.scale * .5
			if index < len(code.dx) {
				advance = code.dx[index]
			} else if face != nil {
				advance = float64(face.HorizontalAdvance(id)) / float64(max(1, face.Font.Upem())) * t.size * t.scale
			}
			use(glyph{r: r, x: x, y: y, advance: advance, size: t.size, stretch: t.scale, face: face, id: id})
			x += advance
			if index < len(code.dy) {
				y += code.dy[index]
			}
			index++
		}
	}
}

func drawGlyph(out *image.RGBA, transform matrix, c color.NRGBA, g glyph) {
	if g.face == nil {
		return
	}
	outline, ok := g.face.GlyphDataOutline(g.id)
	if !ok || len(outline.Segments) == 0 || len(outline.Segments) > 100_000 {
		return
	}
	var path []pathCommand
	for _, segment := range outline.Segments {
		cmd := pathCommand{}
		switch segment.Op {
		case opentype.SegmentOpMoveTo:
			if len(path) > 0 {
				path = append(path, pathCommand{op: 'C'})
			}
			cmd.op = 'M'
		case opentype.SegmentOpLineTo:
			cmd.op = 'L'
		case opentype.SegmentOpQuadTo:
			cmd.op = 'Q'
		case opentype.SegmentOpCubeTo:
			cmd.op = 'B'
		}
		for i, p := range segment.ArgsSlice() {
			cmd.p[i] = point{float64(p.X), float64(p.Y)}
		}
		path = append(path, cmd)
	}
	path = append(path, pathCommand{op: 'C'})
	scale := g.size / float64(max(1, g.face.Font.Upem()))
	transform = transform.mul(matrix{scale * g.stretch, 0, 0, -scale, g.x, g.y})
	fillPath(out, path, transform, c)
}
