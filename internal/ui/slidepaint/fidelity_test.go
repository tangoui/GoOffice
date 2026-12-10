package slidepaint

import (
	"context"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/ooxml/xmlx"
	"onepage-office/internal/ui/layout"
)

func fidelityText(t *testing.T, contents string) *dml.TextBody {
	t.Helper()
	node, err := xmlx.Parse([]byte(`<txBody xmlns:a="` + dml.Namespace + `">` + contents + `</txBody>`))
	if err != nil {
		t.Fatal(err)
	}
	return dml.ReadText(node, dml.Namespace)
}

func TestTextListParagraphDefaults(t *testing.T) {
	body := fidelityText(t, `<a:bodyPr lIns="0" tIns="0"/>
		<a:lstStyle><a:lvl1pPr algn="ctr" marL="127000"><a:spcBef><a:spcPts val="300"/></a:spcBef><a:defRPr sz="1000"/></a:lvl1pPr></a:lstStyle>
		<a:p><a:r><a:t>A</a:t></a:r></a:p>
		<a:p><a:pPr algn="l" marL="0"/><a:r><a:t>B</a:t></a:r></a:p>`)
	box := LayoutText(body, 100, 80, nil, fixedShaper{})
	first, second := box.Paras[0].Lines[0], box.Paras[1].Lines[0]
	if first.X < 40 || first.Y != 3 || second.X != 0 {
		t.Fatalf("first line = (%.1f, %.1f), second x = %.1f", first.X, first.Y, second.X)
	}
}

func TestNormalAutofitLineReduction(t *testing.T) {
	body := fidelityText(t, `<a:bodyPr><a:normAutofit fontScale="70000" lnSpcReduction="10000"/></a:bodyPr>
		<a:p><a:pPr><a:lnSpc><a:spcPct val="120000"/></a:lnSpc><a:defRPr sz="2000"/></a:pPr>
		<a:r><a:t>A</a:t></a:r></a:p>`)
	box := LayoutText(body, 100, 80, nil, fixedShaper{})
	line := box.Paras[0].Lines[0]
	if math.Abs(line.Height-15.4) > .001 || box.Paras[0].Runs[0].SizePt != 14 {
		t.Fatalf("line height = %.2f, want 15.4 at 14pt", line.Height)
	}
}

func TestPlaceholderInheritsExplicitBodyInsets(t *testing.T) {
	ph := &pptx.PH{Type: "title"}
	shape := &pptx.SpShape{Placeholder: ph, Text: fidelityText(t, `<a:bodyPr tIns="0"/><a:p><a:r><a:t>A</a:t></a:r></a:p>`)}
	layout := &pptx.SpShape{Placeholder: ph, Text: fidelityText(t, `<a:bodyPr lIns="127000" tIns="127000"/><a:p/>`)}
	master := &pptx.SpShape{Placeholder: ph, Text: fidelityText(t, `<a:bodyPr lIns="254000" rIns="254000"/><a:p/>`)}
	slide := &pptx.Slide{Layout: &pptx.Layout{Shapes: []pptx.Shape{layout}, Master: &pptx.Master{Shapes: []pptx.Shape{master}}}}
	box := LayoutText(InheritPlaceholder(slide, shape).Text, 100, 80, nil, fixedShaper{})
	if box.X != 10 || box.Y != 0 || box.Width != 70 {
		t.Fatalf("text inset = (%.1f, %.1f), width = %.1f", box.X, box.Y, box.Width)
	}
}

func TestTextNoWrapKeepsExplicitLineBreak(t *testing.T) {
	body := fidelityText(t, `<a:bodyPr wrap="none" lIns="0" rIns="0"/>
		<a:p><a:pPr algn="ctr"><a:defRPr sz="1000"/></a:pPr>
		<a:r><a:t>ABCDEFGH</a:t></a:r><a:br/><a:r><a:t>A</a:t></a:r></a:p>`)
	box := LayoutText(body, 30, 80, nil, fixedShaper{})
	lines := box.Paras[0].Lines
	if len(lines) != 2 || lines[0].X != -11 || lines[1].X != 11.75 {
		t.Fatalf("line boxes = %+v", lines)
	}
}

func TestCustomGeometryShadowFollowsPathAndSlideDirection(t *testing.T) {
	p := pptx.New()
	p.SlideWEMU, p.SlideHEMU = 100*EMUPerPoint, 100*EMUPerPoint
	s := p.Slides[0]
	node, err := xmlx.Parse([]byte(`<p:sp xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="` + dml.Namespace + `">
		<p:nvSpPr><p:cNvPr id="2" name="Triangle"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
		<p:spPr><a:xfrm rot="5400000"><a:off x="254000" y="254000"/><a:ext cx="508000" cy="508000"/></a:xfrm>
		<a:custGeom><a:pathLst><a:path w="100" h="100"><a:moveTo><a:pt x="0" y="0"/></a:moveTo>
		<a:lnTo><a:pt x="100" y="0"/></a:lnTo><a:lnTo><a:pt x="0" y="100"/></a:lnTo><a:close/></a:path></a:pathLst></a:custGeom>
		<a:solidFill><a:srgbClr val="0000FF"/></a:solidFill>
		<a:effectLst><a:outerShdw dist="254000" dir="5400000" rotWithShape="0"><a:srgbClr val="FF0000"><a:alpha val="50000"/></a:srgbClr></a:outerShdw></a:effectLst>
		</p:spPr></p:sp>`))
	if err != nil {
		t.Fatal(err)
	}
	s.AddShape(&pptx.RawShape{ID: 2, Node: *node})
	path := filepath.Join(t.TempDir(), "triangle.pptx")
	if err := p.Save(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	p, err = pptx.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Slides[0].Shapes) != 1 {
		t.Fatalf("fixture shapes = %v", p.Slides[0].Shapes)
	}
	triangle, ok := p.Slides[0].Shapes[0].(*pptx.SpShape)
	if !ok || triangle.Xfrm.ExtCX != 40*EMUPerPoint || !triangle.OuterShadow {
		t.Fatalf("fixture did not reopen as a triangle with shadow: %+v", p.Slides[0].Shapes[0])
	}
	img := Thumbnail(p.Slides[0], p, 100, 100, Opt{})
	for _, sample := range []struct {
		x, y int
		want color.RGBA
	}{
		{55, 65, color.RGBA{255, 127, 127, 255}},
		{25, 70, color.RGBA{255, 255, 255, 255}},
		{55, 35, color.RGBA{0, 0, 255, 255}},
	} {
		if got := img.RGBAAt(sample.x, sample.y); got != sample.want {
			t.Errorf("pixel (%d,%d) = %v, want %v", sample.x, sample.y, got, sample.want)
		}
	}
}

func TestEastAsianThemeFontsFollowRunScript(t *testing.T) {
	node, err := xmlx.Parse([]byte(`<a:theme xmlns:a="` + dml.Namespace + `"><a:themeElements><a:fontScheme>
		<a:minorFont><a:latin typeface="Western"/><a:ea typeface=""/><a:font script="Hans" typeface="Simplified"/><a:font script="Hant" typeface="Traditional"/></a:minorFont>
	</a:fontScheme></a:themeElements></a:theme>`))
	if err != nil {
		t.Fatal(err)
	}
	theme := dml.ReadTheme(node, dml.Namespace)
	body := fidelityText(t, `<a:bodyPr/><a:p><a:pPr><a:defRPr><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/></a:defRPr></a:pPr>
		<a:r><a:rPr lang="zh-TW"/><a:t>AB&#x570B;CD</a:t></a:r>
		<a:r><a:rPr lang="zh-CN"><a:ea typeface="Explicit"/></a:rPr><a:t>&#x5B57;</a:t></a:r>
	</a:p>`)
	runs := LayoutText(body, 200, 80, theme, fixedShaper{}).Paras[0].Runs
	wantFonts := []string{"Western", "Traditional", "Western", "Explicit"}
	if len(runs) != len(wantFonts) {
		t.Fatalf("font runs = %+v", runs)
	}
	for i, want := range wantFonts {
		if runs[i].Font.Family != want {
			t.Errorf("run %d font = %q, want %q", i, runs[i].Font.Family, want)
		}
	}
}

func TestDrawingMLLetterSpacingInheritsAndAllowsZero(t *testing.T) {
	body := fidelityText(t, `<a:bodyPr><a:normAutofit fontScale="50000"/></a:bodyPr>
		<a:lstStyle><a:lvl1pPr><a:defRPr sz="2000" spc="300"/></a:lvl1pPr></a:lstStyle>
		<a:p><a:r><a:t>AB</a:t></a:r><a:r><a:rPr spc="0"/><a:t>CD</a:t></a:r></a:p>
		<a:p><a:pPr><a:defRPr spc="0"/></a:pPr><a:r><a:t>EF</a:t></a:r></a:p>`)
	box := LayoutText(body, 100, 80, nil, fixedShaper{})
	line, zero := box.Paras[0].Lines[0], box.Paras[1].Lines[0]
	if len(line.Spans) != 2 || line.Spans[0].Width != 16 || line.Spans[1].Width != 13 || zero.Width != 13 {
		t.Fatalf("measured line and explicit zero = %+v, %.1f", line.Spans, zero.Width)
	}
}

func TestScaledLinearGradientFollowsShapeAspectRatio(t *testing.T) {
	node, err := xmlx.Parse([]byte(`<a:gradFill xmlns:a="` + dml.Namespace + `">
		<a:gsLst><a:gs pos="0"><a:srgbClr val="000000"/></a:gs>
		<a:gs pos="100000"><a:srgbClr val="FFFFFF"/></a:gs></a:gsLst>
		<a:lin ang="2700000" scaled="1"/></a:gradFill>`))
	if err != nil {
		t.Fatal(err)
	}
	var list paint.List
	painter{c: &list, scale: 1}.fill(nil, geom.R(0, 0, 200, 40), dml.Paint{Kind: "gradFill", Source: node})
	gradient := list.Ops[0].(paint.Gradient)
	if math.Abs(float64(gradient.Start.X)) > .01 || math.Abs(float64(gradient.Start.Y)) > .01 ||
		math.Abs(float64(gradient.End.X-200)) > .01 || math.Abs(float64(gradient.End.Y-40)) > .01 {
		t.Fatalf("gradient endpoints = %v, %v, want (0,0) and (200,40)", gradient.Start, gradient.End)
	}
}

func TestSlideTextBaselineUsesShapedFaceMetrics(t *testing.T) {
	const size = 54
	const value = "\u5b57\u4f53"
	const family = "Microsoft YaHei"
	style, _ := textStyle(layout.FontSpec{Family: family}, size, []rune(value))
	shaped := text.Shape(value, style, text.Options{NoWrap: true})
	var ascent float32
	for _, glyph := range shaped.Glyphs {
		if face, ok := glyph.Src.(*text.Face); ok {
			a, _ := face.Metrics(size)
			ascent = max(ascent, a)
		}
	}
	if ascent <= 0 {
		t.Skip("font metrics unavailable")
	}
	body := testBody(value, size*100)
	body.Paras[0].Runs[0].Font = family
	line := LayoutText(body, 200, 100, nil, nil).Paras[0].Lines[0]
	if math.Abs(line.Ascent-float64(ascent)) > .01 {
		t.Fatalf("baseline = %.2f, shaped face ascent = %.2f", line.Ascent, ascent)
	}
}
