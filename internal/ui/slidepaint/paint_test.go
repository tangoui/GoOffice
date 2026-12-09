package slidepaint

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"github.com/tangoui/tango/ui/geom"
	"math"
	"os"
	"path/filepath"
	"testing"

	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/ooxml/xmlx"
	"gooffice/internal/ui/layout"
)

func TestPresetPaths(t *testing.T) {
	for _, tc := range []struct {
		name string
		x, y float64
	}{
		{"rect", 0, 0}, {"roundRect", 10, 0}, {"ellipse", 0, 30},
		{"rightArrow", 0, 15}, {"star5", 60, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := PresetPath(tc.name, 120, 60, nil)
			for _, op := range path {
				if math.Abs(op.X-tc.x) < .1 && math.Abs(op.Y-tc.y) < .1 && op.Kind != ClosePath {
					return
				}
			}
			t.Fatalf("missing point (%v, %v) in %+v", tc.x, tc.y, path)
		})
	}
}

func TestThemeColorTransforms(t *testing.T) {
	node, err := xmlx.Parse([]byte(`<a:solidFill xmlns:a="` + dml.Namespace + `"><a:schemeClr val="accent1"><a:lumMod val="75000"/></a:schemeClr></a:solidFill>`))
	if err != nil {
		t.Fatal(err)
	}
	theme := &dml.Theme{Colors: map[string]dml.Color{"accent1": {Kind: "srgbClr", Value: "336699"}}}
	got := ResolveColor(dml.ReadColor(node, dml.Namespace), theme, nil)
	want := color.NRGBA{38, 77, 115, 255}
	if math.Abs(float64(int(got.R)-int(want.R))) > 1 || math.Abs(float64(int(got.G)-int(want.G))) > 1 || math.Abs(float64(int(got.B)-int(want.B))) > 1 || got.A != 255 {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestInheritPlaceholder(t *testing.T) {
	ph := &pptx.PH{Type: "title"}
	master := &pptx.SpShape{Placeholder: ph, Xfrm: dml.Xfrm{OffX: 10, ExtCX: 95, ExtCY: 40}, Text: testBody("", 2800)}
	template := &pptx.SpShape{Placeholder: ph, Xfrm: dml.Xfrm{OffX: 18, OffY: 9, ExtCX: 90, ExtCY: 42}, Text: testBody("", 3600)}
	shape := &pptx.SpShape{Placeholder: ph, Text: testBody("Launch", 0)}
	slide := &pptx.Slide{Layout: &pptx.Layout{Shapes: []pptx.Shape{template}, Master: &pptx.Master{Shapes: []pptx.Shape{master}}}}
	resolved := InheritPlaceholder(slide, shape)
	if resolved.Xfrm != template.Xfrm || resolved.Text.Paras[0].Runs[0].SizeHundredthPt != 3600 || resolved.Text.PlainText() != "Launch" {
		t.Fatalf("unexpected inherited shape %+v, text %+v", resolved, resolved.Text.Paras)
	}
}

func TestTextBodyUsesLayout(t *testing.T) {
	box := LayoutText(testBody("AA AA AA", 1000), 38, 100, nil, fixedShaper{})
	if len(box.Paras) != 1 || len(box.Paras[0].Lines) != 3 || box.Paras[0].HitTest(0, 0) != 0 {
		t.Fatalf("unexpected paragraph layout %+v", box.Paras)
	}
}

func TestThumbnailMatchesGolden(t *testing.T) {
	p, err := pptx.Open(context.Background(), "../../core/ooxml/testdata/basic.pptx")
	if err != nil {
		t.Fatal(err)
	}
	for i, slide := range p.Slides {
		path := filepath.Join("testdata", fmt.Sprintf("basic-%d.png", i+1))
		got := Thumbnail(slide, p, 320, 180, Opt{Shaper: fixedShaper{}, DrawText: drawGoldenText})
		if os.Getenv("GOOFFICE_M4_UPDATE_GOLDEN") == "1" {
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			file, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(file, got); err != nil {
				file.Close()
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
		}
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		want, err := png.Decode(file)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		if want.Bounds() != got.Bounds() {
			t.Fatalf("slide %d bounds %v, want %v", i+1, got.Bounds(), want.Bounds())
		}
		var changed int
		for y := range got.Bounds().Dy() {
			for x := range got.Bounds().Dx() {
				if got.RGBAAt(x, y) != color.RGBAModel.Convert(want.At(x, y)) {
					changed++
				}
			}
		}
		if changed > got.Bounds().Dx()*got.Bounds().Dy()/1000 {
			t.Errorf("slide %d changed at %d pixels", i+1, changed)
		}
	}
}

func testBody(text string, size int) *dml.TextBody {
	return &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: text, SizeHundredthPt: size}}}}}
}

type fixedShaper struct{}

func (fixedShaper) Shape(chars []rune, _ layout.FontSpec, size float64) []layout.Glyph {
	glyphs := make([]layout.Glyph, len(chars))
	for i, r := range chars {
		glyphs[i] = layout.Glyph{Rune: r, Advance: size * .65, Cluster: i}
	}
	return glyphs
}

// Golden thumbnails use a fixed font face so that raster output is portable.
func drawGoldenText(c PaintTarget, span TextSpan) {
	face := basicfont.Face7x13
	width := font.MeasureString(face, span.Text).Ceil()
	if width <= 0 {
		return
	}
	img := image.NewRGBA(image.Rect(0, 0, width, 13))
	painter := font.Drawer{Dst: img, Src: image.NewUniform(span.Color), Face: face, Dot: fixed.P(0, 11)}
	painter.DrawString(span.Text)
	size := min(span.Size, 13)
	c.DrawImage(img, geom.R(span.Origin.X, span.Origin.Y-size*11/13, span.Width, size), geom.Rad(0))
}
