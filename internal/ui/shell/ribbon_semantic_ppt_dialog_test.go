package shell

import (
	"bytes"
	"fmt"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

func pptSemanticDialogs() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tc := range []ribbonSemanticCase{
		semanticCase("insert", "页眉页脚", "幻灯片编号"),
		semanticCase("insert", "幻灯片编号"),
	} {
		tc.fill = func(*testing.T, *ui.Driver) {}
		tc.confirm = i18n.T("ribbon.toolbar.applyToAll")
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for i, slide := range m.deck.Slides {
				found := false
				for _, item := range slide.Shapes {
					if shape, ok := item.(*pptx.SpShape); ok && shape.Text != nil {
						for _, para := range shape.Text.Paras {
							for _, run := range para.Runs {
								if run.FieldType == "slidenum" {
									found = true
									semanticEqual(t, "cached slide number", run.Text, fmt.Sprint(i+1))
								}
							}
						}
					}
				}
				semanticEqual(t, "slide number field", found, true)
			}
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{semanticCase("insert", "动作设置"), semanticCase("insert", "超链接", "网页")} {
		link := tc.button == "超链接"
		tc.fill = func(t *testing.T, d *ui.Driver) {
			if link {
				semanticType(t, d, i18n.T("word.insert.address"), "https://example.com/audit?slide=2")
			} else {
				semanticType(t, d, i18n.T("slides.parity.slideNumber"), "2")
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			address, target := m.deck.Slides[0].ShapeLink(pptSemanticText(t, m))
			if link {
				semanticEqual(t, "external URL", address, "https://example.com/audit?slide=2")
				semanticEqual(t, "internal destination", target == nil, true)
			} else {
				semanticEqual(t, "internal destination", target == m.deck.Slides[1], true)
			}
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct{ leaf, input string }{{"插入新公式", "x = 42"}, {"LaTeX 公式", `x = \frac{1}{2}`}} {
		tc := semanticCase("insert", "公式", item.leaf)
		tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("word.equation.linearInput"), item.input) }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, itemShape := range m.deck.Slides[0].Shapes {
				if shape, ok := itemShape.(*pptx.SpShape); ok && shape.Equation != nil {
					semanticEqual(t, "equation contents", shape.Equation.Linear(), item.input)
					return
				}
			}
			t.Fatal("equation missing")
		}
		cases = append(cases, tc)
	}
	symbol := semanticCase("insert", "符号", "其他符号")
	symbol.fill = func(t *testing.T, d *ui.Driver) { click(t, d, a11y.RoleButton, "λ") }
	symbol.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "selected symbol", strings.Contains(strings.Join(pptx.ShapeText(m.deck.Slides[0].Shapes), ""), "λ"), true)
	}
	cases = append(cases, symbol)
	for _, label := range []string{"条形码", "二维码"} {
		tc := semanticCase("insert", "其他对象", label)
		tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("ribbon.toolbar.text"), "PPT-AUDIT-27") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			shapes := m.deck.Slides[0].Shapes
			pic, ok := shapes[len(shapes)-1].(*pptx.Pic)
			if !ok {
				t.Fatal("code image missing")
			}
			data, err := m.deck.ImageData(m.deck.Slides[0], pic.RelID)
			if err != nil {
				t.Fatal(err)
			}
			semanticEqual(t, "code is PNG", bytes.HasPrefix(data, []byte("\x89PNG")), true)
			im, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			semanticEqual(t, "square QR geometry", im.Width == im.Height, label == "二维码")
		}
		cases = append(cases, tc)
	}
	background := semanticCase("design", "背景", "填充背景", "应用到全部")
	background.setup = func(_ *testing.T, s *Shell) {
		v := s.activePPT()
		v.current().Background = dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "srgbClr", Value: "123ABC"}}
		v.current().Touch()
	}
	background.check = func(t *testing.T, m ribbonSemanticModel) {
		for _, slide := range m.deck.Slides {
			semanticEqual(t, "background propagated", slide.Background.Color.Value, "123ABC")
		}
	}
	cases = append(cases, background)
	setupShow := semanticCase("slideShow", "放映设置", "放映设置")
	setupShow.setup = func(_ *testing.T, s *Shell) { s.activePPT().anim.showMode = "speaker" }
	setupShow.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleRadio, i18n.T("slides.anim.browsedAtAKioskLoopContinuously"))
		click(t, d, a11y.RoleCheckbox, i18n.T("slides.anim.loopContinuouslyUntilEsc"))
	}
	setupShow.checkCancel = func(t *testing.T, s *Shell) {
		v := s.activePPT()
		semanticEqual(t, "cancel preserved show mode", v.anim.showMode, "speaker")
		semanticEqual(t, "cancel preserved loop", v.flags["ploop"], false)
	}
	setupShow.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		v := s.activePPT()
		semanticEqual(t, "show mode", v.anim.showMode, "kiosk")
		semanticEqual(t, "loop enabled", v.flags["ploop"], true)
	}
	cases = append(cases, setupShow)
	custom := semanticCase("slideShow", "自定义放映")
	custom.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("slides.parity.showName"), "Audit sequence")
		semanticType(t, d, i18n.T("slides.parity.showSlideOrder"), "2, 1")
	}
	custom.check = func(t *testing.T, m ribbonSemanticModel) {
		shows := m.deck.CustomShows()
		if len(shows) != 1 {
			t.Fatalf("shows = %v", shows)
		}
		semanticEqual(t, "custom show name", shows[0].Name, "Audit sequence")
		semanticEqual(t, "recorded order", slices.Equal(shows[0].Slides, []*pptx.Slide{m.deck.Slides[1], m.deck.Slides[0]}), true)
	}
	cases = append(cases, custom)
	countdown := semanticCase("slideShow", "倒计时")
	countdown.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("slides.parity.countdownSeconds"), "35")
	}
	countdown.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "countdown", s.activePPT().wps.countdownSeconds, 35)
	}
	countdown.checkCancel = func(t *testing.T, s *Shell) {
		semanticEqual(t, "cancel preserved countdown", s.activePPT().wps.countdownSeconds, 0)
	}
	cases = append(cases, countdown)
	return cases
}
