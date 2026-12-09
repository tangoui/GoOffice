package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/ooxml/docx"
	wordlayout "gooffice/internal/ui/layout"
	"gooffice/internal/ui/widget"
)

var wordEquations = []struct{ name, input string }{
	{"二次方程求根公式", `x = \frac{-b ± \sqrt{b^2-4ac}}{2a}`},
	{"勾股定理", "a^2 + b^2 = c^2"},
	{"圆的面积", "S = πr^2"},
	{"求和", `\sum{i=1}{n}{x_i}`},
	{"分数", `\frac{a}{b}`},
}

func (s *Shell) drawWordEquation(c *ui.Context, v *wordDocument) {
	p := &v.insert
	widget.Dialog(c, &widget.DialogSpec{
		Title: "公式", Width: 520, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextField(c, "线性输入", &p.equationInput)
				ui.Row(c, func() {
					for _, option := range wordEquations[3:] {
						if ui.Button(c, option.name).Clicked() {
							p.equationInput += option.input
						}
					}
					if ui.Button(c, "根式").Clicked() {
						p.equationInput += `\sqrt{x}`
					}
				}, layout.Gap(8))
			}, layout.Pad(16), layout.Gap(10))
		},
		OnOK: func() bool {
			eq, err := docx.ParseEquation(p.equationInput)
			if err != nil {
				widget.Toast(err.Error())
				return false
			}
			if p.equationTarget == nil {
				v.editor.InsertInline(eq)
			} else {
				v.editor.ReplaceEquation(p.equationTarget, eq)
			}
			p.equationTarget = nil
			s.wordChanged(v)
			return true
		},
	}, &p.equationOpen)
}

func (p wordPainter) drawEquation(box *wordlayout.MathBox, x, baseline float32) {
	for _, label := range box.Labels {
		runes := []rune(label.Text)
		glyphs := make([]wordlayout.Glyph, len(runes))
		for i, r := range runes {
			glyphs[i].Rune = r
		}
		span := wordlayout.Span{Run: -1, SizePt: label.Size, Glyphs: glyphs}
		drawWordGlyphs(p.list, span, wordlayout.Run{Font: wordlayout.FontSpec{Family: "Cambria Math", Italic: true}},
			0, x+float32(label.X)*p.scale, baseline+float32(label.Baseline)*p.scale, p.scale, p.ink)
	}
	for _, rule := range box.Rules {
		rx, ry := x+float32(rule.X)*p.scale, baseline+float32(rule.Y)*p.scale
		p.list.Line(geom.Pt(rx, ry), geom.Pt(rx+float32(rule.Width)*p.scale, ry), max(.7, p.scale), p.ink)
	}
}
