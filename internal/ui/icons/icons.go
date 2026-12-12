// Package icons draws the OnePage Office prototype's 16-unit icons with Tango.
package icons

import (
	"fmt"
	"image/color"
	"strings"
	"sync"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/paint"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const gridScale = 1.5

type layer struct {
	path               string
	stroke             float32
	dash               []float32
	tint, useLastColor bool
	color              color.NRGBA
	text               string
	x, y, size         float32
	font               string
}

type drawable struct {
	layer
	outline      *paint.Path
	normalStroke func() *paint.Path
	bigStroke    func() *paint.Path
}

var (
	registered sync.Once
	drawables  sync.Map // icon name -> func() []drawable
)

func Register() {
	registered.Do(func() {
		for name := range prototypeIcons {
			iconDrawables(name)
		}
	})
}

func iconDrawables(name string) []drawable {
	if value, ok := drawables.Load(name); ok {
		return value.(func() []drawable)()
	}
	layers := prototypeIcons[name]
	load, _ := drawables.LoadOrStore(name, sync.OnceValue(func() []drawable {
		ic := &icon.Icon{Name: name, Width: 1.3 * gridScale}
		var result []drawable
		for _, l := range layers {
			d := l.path
			if l.text != "" {
				d = glyphPath(l)
			}
			d = ScalePath(d, gridScale)
			p := paint.MustSVGPath(d)
			draw := drawable{layer: l, outline: p}
			if l.stroke != 0 {
				draw.normalStroke = strokeOutline(p, l.stroke, l.dash)
				if l.stroke == 1.3 {
					draw.bigStroke = strokeOutline(p, 1.15, l.dash)
				}
			}
			result = append(result, draw)
			ic.Parts = append(ic.Parts, icon.Part{
				D: d, Stroke: l.stroke != 0, Secondary: l.tint || l.color.A != 0,
			})
		}
		icon.Register(ic)
		return result
	}))
	return load.(func() []drawable)()
}

func strokeOutline(outline *paint.Path, width float32, dash []float32) func() *paint.Path {
	return sync.OnceValue(func() *paint.Path {
		return paint.StrokeToFill(outline, paint.StrokeStyle{Width: width * gridScale, Cap: paint.CapRound, Dash: dash})
	})
}

// Draw paints the registered prototype icon with its original per-layer
// stroke width and colors. The tint and lastColor arguments supply the
// prototype's kind accent and the most recently selected color.
func Draw(list *paint.List, name string, bounds geom.Rect, ink, tint, lastColor color.NRGBA, big bool) {
	if !Has(name) {
		name = "dot"
	}
	layers := iconDrawables(name)
	size := min(bounds.W, bounds.H)
	scale := size / 24
	origin := geom.Pt(bounds.X+(bounds.W-size)/2, bounds.Y+(bounds.H-size)/2)
	list.Transform(geom.Translate(origin.X, origin.Y).Mul(geom.Scale(scale, scale)))
	defer list.Pop()
	for _, d := range layers {
		col := ink
		switch {
		case d.useLastColor && lastColor.A != 0:
			col = lastColor
		case d.tint:
			col = tint
			col.A = uint8((22*uint16(tint.A) + 50) / 100)
		case d.color.A != 0:
			col = d.color
			col.A = uint8((uint16(col.A)*uint16(ink.A) + 127) / 255)
		}
		switch {
		case col.A == 0:
			continue
		case big && d.bigStroke != nil:
			list.Path(d.bigStroke(), col)
		case d.normalStroke != nil:
			list.Path(d.normalStroke(), col)
		default:
			list.Path(d.outline, col)
		}
	}
}

func glyphPath(l layer) string {
	data := goregular.TTF
	switch l.font {
	case "bold":
		data = gobold.TTF
	case "italic":
		data = goitalic.TTF
	}
	face, err := sfnt.Parse(data)
	if err != nil {
		panic(err)
	}
	var buffer sfnt.Buffer
	size := fixed.Int26_6(l.size*64 + .5)
	var glyphs []sfnt.GlyphIndex
	var advances []fixed.Int26_6
	var total fixed.Int26_6
	for _, r := range l.text {
		idx, err := face.GlyphIndex(&buffer, r)
		if err != nil || idx == 0 {
			panic(fmt.Sprintf("missing prototype icon glyph %q", r))
		}
		advance, err := face.GlyphAdvance(&buffer, idx, size, font.HintingNone)
		if err != nil {
			panic(err)
		}
		glyphs = append(glyphs, idx)
		advances = append(advances, advance)
		total += advance
	}

	var path strings.Builder
	x := l.x - float32(total)/128
	for i, idx := range glyphs {
		segments, err := face.LoadGlyph(&buffer, idx, size, nil)
		if err != nil {
			panic(err)
		}
		for _, seg := range segments {
			var cmd byte
			var points int
			switch seg.Op {
			case sfnt.SegmentOpMoveTo:
				cmd, points = 'M', 1
			case sfnt.SegmentOpLineTo:
				cmd, points = 'L', 1
			case sfnt.SegmentOpQuadTo:
				cmd, points = 'Q', 2
			case sfnt.SegmentOpCubeTo:
				cmd, points = 'C', 3
			}
			path.WriteByte(cmd)
			for _, p := range seg.Args[:points] {
				fmt.Fprintf(&path, "%g %g ", x+float32(p.X)/64, l.y+float32(p.Y)/64)
			}
		}
		x += float32(advances[i]) / 64
	}
	return path.String()
}

func paintColor(hex uint32, opacity uint8) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: opacity}
}

// Has reports whether name is a registered prototype icon.
func Has(name string) bool {
	_, ok := prototypeIcons[name]
	return ok
}
