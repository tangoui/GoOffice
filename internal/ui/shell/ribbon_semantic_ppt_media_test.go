package shell

import (
	"bytes"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/chart"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
)

func pptSemanticMediaCases() []ribbonSemanticCase {
	chartCase := semanticCase("insert", "图表", "图表")
	chartCase.check = func(t *testing.T, m ribbonSemanticModel) {
		slide := m.deck.Slides[0]
		for _, item := range slide.Shapes {
			if f, ok := item.(*pptx.GraphicFrame); ok && strings.HasSuffix(f.URI, "/chart") {
				data, err := m.deck.ChartData(slide, f.RelID)
				if err != nil {
					t.Fatal(err)
				}
				got, err := chart.Read(data)
				if err != nil {
					t.Fatal(err)
				}
				semanticEqual(t, "chart kind", got.Kind, chart.Column)
				if len(got.Series) != 1 {
					t.Fatalf("chart series = %v", got.Series)
				}
				semanticEqual(t, "series values", slices.Equal(got.Series[0].Values, []float64{32, 45, 38, 56}), true)
				return
			}
		}
		t.Fatal("chart missing on active slide")
	}
	art := semanticCase("insert", "艺术字")
	art.check = func(t *testing.T, m ribbonSemanticModel) {
		for _, item := range m.deck.Slides[0].Shapes {
			if sh, ok := item.(*pptx.SpShape); ok && sh.Text != nil && sh.Text.PlainText() == "艺术字" {
				r := sh.Text.Paras[0].Runs[0]
				semanticEqual(t, "WordArt point size", r.SizeHundredthPt, 5800)
				semanticEqual(t, "WordArt bold", r.Bold, true)
				return
			}
		}
		t.Fatal("WordArt missing")
	}
	animate := semanticCase("animations", "智能动画")
	animate.check = func(t *testing.T, m ribbonSemanticModel) {
		id := pptSemanticText(t, m).ID
		timing := m.deck.Slides[0].Timing
		if timing == nil || len(timing.Effects) != 1 {
			t.Fatalf("animation = %+v", timing)
		}
		effect := timing.Effects[0]
		semanticEqual(t, "selected shape", effect.Shape, id)
		semanticEqual(t, "kind", effect.Kind, "entr")
		semanticEqual(t, "fade preset", effect.Preset, "10")
	}
	findPic := func(t *testing.T, m ribbonSemanticModel) *pptx.Pic {
		t.Helper()
		for _, item := range m.deck.Slides[0].Shapes {
			if p, ok := item.(*pptx.Pic); ok {
				return p
			}
		}
		t.Fatal("slide picture missing")
		return nil
	}
	crop := semanticCase("pictureTools", "裁剪")
	crop.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("slides.commands.left"), "10")
		semanticType(t, d, i18n.T("slides.commands.right"), "12.5")
	}
	crop.check = func(t *testing.T, m ribbonSemanticModel) {
		l, _, r, _ := findPic(t, m).Crop()
		semanticEqual(t, "left crop", l, "10000")
		semanticEqual(t, "right crop", r, "12500")
	}
	replace := semanticCase("pictureTools", "更换图片")
	replace.setup = func(t *testing.T, s *Shell) {
		var data bytes.Buffer
		if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 15, 10))); err != nil {
			t.Fatal(err)
		}
		s.pdf.pickImage = func() ([]byte, error) { return data.Bytes(), nil }
	}
	replace.check = func(t *testing.T, m ribbonSemanticModel) {
		pic := findPic(t, m)
		data, err := m.deck.ImageData(m.deck.Slides[0], pic.RelID)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		semanticEqual(t, "replacement dimensions", [2]int{cfg.Width, cfg.Height}, [2]int{15, 10})
		semanticEqual(t, "shape width retained", pic.Xfrm.ExtCX, int64(2438400))
	}
	footer := semanticCase("insert", "页眉页脚", "设置页眉和页脚")
	footer.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("word.insert.footer"), "PPT audit footer") }
	footer.check = func(t *testing.T, m ribbonSemanticModel) {
		for _, item := range m.deck.Slides[0].Shapes {
			if sh, ok := item.(*pptx.SpShape); ok && sh.Text != nil && sh.Text.PlainText() == "PPT audit footer" {
				semanticEqual(t, "footer top offset", sh.Xfrm.OffY, int64(6240780))
				return
			}
		}
		t.Fatal("footer text missing")
	}
	icon := semanticCase("insert", "图标")
	icon.fill = func(*testing.T, *ui.Driver) {}
	icon.confirm = i18n.T("slides.parity.iconStar")
	icon.cancel = i18n.T("shell.commands.close")
	icon.check = func(t *testing.T, m ribbonSemanticModel) {
		slide := m.deck.Slides[0]
		for _, item := range slide.Shapes {
			if p, ok := item.(*pptx.Pic); ok && p.Name == i18n.T("slides.parity.iconStar") {
				data, err := m.deck.ImageData(slide, p.RelID)
				if err != nil {
					t.Fatal(err)
				}
				cfg, err := png.DecodeConfig(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				semanticEqual(t, "rendered icon size", [2]int{cfg.Width, cfg.Height}, [2]int{160, 160})
				return
			}
		}
		t.Fatal("icon was not inserted")
	}
	return []ribbonSemanticCase{chartCase, art, animate, crop, replace, footer, icon}
}
