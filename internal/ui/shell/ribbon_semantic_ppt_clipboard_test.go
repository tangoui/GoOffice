package shell

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/slideview"
)

func pptSemanticClipboardCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, label := range []string{"保留源格式", "使用目标主题", "粘贴为图片", "只保留文本"} {
		tc := semanticCase("home", "粘贴", label)
		tc.setup = func(t *testing.T, s *Shell) {
			v := s.activePPT()
			shape := pptSemanticText(t, ribbonSemanticModel{deck: v.p})
			source := pptx.New()
			source.SetTheme(&dml.Theme{Name: "Audit source", Colors: map[string]dml.Color{
				"accent1": {Kind: "srgbClr", Value: "982356"},
			}})
			copied := slideview.CloneShapes([]pptx.Shape{shape})[0].(*pptx.SpShape)
			run := &copied.Text.Paras[0].Runs[0]
			run.Font, run.Bold = "Courier New", true
			run.Color = dml.Color{Kind: "schemeClr", Value: "accent1"}
			source.Slides[0].AddShape(copied)
			s.pptClipboard = pptClipboardState{shapes: []pptx.Shape{copied}, slide: source.Slides[0]}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			shapes := m.deck.Slides[0].Shapes
			if label == "粘贴为图片" {
				picture, ok := shapes[len(shapes)-1].(*pptx.Pic)
				if !ok {
					t.Fatal("clipboard image missing")
				}
				data, err := m.deck.ImageData(m.deck.Slides[0], picture.RelID)
				if err != nil || !bytes.HasPrefix(data, []byte("\x89PNG")) {
					t.Fatalf("clipboard PNG missing (%v)", err)
				}
				return
			}
			shape, ok := shapes[len(shapes)-1].(*pptx.SpShape)
			if !ok || shape.Text == nil {
				t.Fatal("pasted text box missing")
			}
			semanticEqual(t, "pasted text", shape.Text.PlainText(), "Alpha 中文審閱 audit slide")
			run := shape.Text.Paras[0].Runs[0]
			switch label {
			case "保留源格式":
				semanticEqual(t, "source font", run.Font, "Courier New")
				semanticEqual(t, "source color", run.Color.Value, "982356")
			case "使用目标主题":
				semanticEqual(t, "explicit font retained", run.Font, "Courier New")
				semanticEqual(t, "theme color remains linked", run.Color.Kind, "schemeClr")
				semanticEqual(t, "destination accent", run.Color.Value, "accent1")
			case "只保留文本":
				semanticEqual(t, "bold style removed", run.Bold, false)
			}
		}
		cases = append(cases, tc)
	}
	cut := semanticCase("home", "剪切")
	cut.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "original text removed", strings.Contains(strings.Join(pptx.ShapeText(m.deck.Slides[0].Shapes), ""), "Alpha"), false)
	}
	cases = append(cases, cut)
	for _, tab := range []string{"home", "textTools"} {
		tc := semanticCase(tab, "字体颜色")
		tc.setup = func(t *testing.T, s *Shell) {
			pptSemanticText(t, ribbonSemanticModel{deck: s.activePPT().p}).Text.Paras[0].Runs[0].Color = dml.Color{Kind: "srgbClr", Value: "AB0255"}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "default ribbon color", pptSemanticText(t, m).Text.Paras[0].Runs[0].Color.Value, "334155")
		}
		cases = append(cases, tc)
	}
	clear := semanticCase("home", "清除格式")
	clear.setup = func(t *testing.T, s *Shell) {
		pptSemanticText(t, ribbonSemanticModel{deck: s.activePPT().p}).Text.Paras[0].Runs[0].Bold = true
	}
	clear.check = func(t *testing.T, m ribbonSemanticModel) {
		r := pptSemanticText(t, m).Text.Paras[0].Runs[0]
		semanticEqual(t, "bold removed", r.Bold, false)
		semanticEqual(t, "font size reset", r.SizeHundredthPt, 0)
		semanticEqual(t, "color reset", r.Color.Value, "")
	}
	cases = append(cases, clear)
	for _, label := range []string{"组合", "取消组合"} {
		tc := semanticCase("home", "排列", label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			groups := 0
			for _, item := range m.deck.Slides[0].Shapes {
				if _, ok := item.(*pptx.Group); ok {
					groups++
				}
			}
			expected := 0
			if label == "组合" {
				expected = 1
			}
			semanticEqual(t, "object groups", groups, expected)
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{semanticCase("insert", "日期"), semanticCase("insert", "符号", "日期"), semanticCase("insert", "页眉页脚", "日期")} {
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			want := time.Now().Format(i18n.T("slides.commands.january22006"))
			semanticEqual(t, "formatted date", strings.Contains(strings.Join(pptx.ShapeText(m.deck.Slides[0].Shapes), ""), want), true)
		}
		cases = append(cases, tc)
	}
	show := semanticCase("slideShow", "放映设置", "手动放映")
	show.setup = func(t *testing.T, s *Shell) {
		if err := s.activePPT().p.SetUseShowTimings(true); err != nil {
			t.Fatal(err)
		}
	}
	show.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "automatic timings disabled", m.deck.UseShowTimings(), false)
	}
	cases = append(cases, show)
	return cases
}
