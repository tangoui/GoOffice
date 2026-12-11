package shell

import (
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
)

func pptSemanticWorkflowCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	anim := semanticCase("animations", "文本播放方式", "更多文本动画")
	anim.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleRadio, i18n.T("slides.parity.byWord"))
		semanticType(t, d, i18n.T("slides.dropdown.animation.durationMs"), "850")
		semanticType(t, d, i18n.T("slides.dropdown.animation.delayMs"), "125")
	}
	anim.check = func(t *testing.T, m ribbonSemanticModel) {
		p := m.deck.Slides[0].Timing
		if p == nil || len(p.Effects) != 1 {
			t.Fatal("missing single animation")
		}
		effect := p.Effects[0]
		semanticEqual(t, "effect target", effect.Shape, pptSemanticText(t, m).ID)
		semanticEqual(t, "text build", effect.TextBuild, pptx.TextByWord)
		semanticEqual(t, "duration in ms", effect.DurMs, 850)
		semanticEqual(t, "delay in ms", effect.DelayMs, 125)
	}
	cases = append(cases, anim)
	remove := semanticCase("animations", "删除动画", "更多选项")
	remove.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleRadio, i18n.T("slides.dropdown.animation.object"))
	}
	remove.check = func(t *testing.T, m ribbonSemanticModel) {
		timing := m.deck.Slides[0].Timing
		if timing != nil && len(timing.Effects) != 0 {
			t.Fatal("selected object's animation survived")
		}
	}
	cases = append(cases, remove)
	for _, tab := range []string{"animations", "view"} {
		tc := semanticCase(tab, "动画窗格")
		tc.fill = func(t *testing.T, d *ui.Driver) {
			if _, ok := d.A11yFind(a11y.RoleButton, i18n.T("shell.commands.close")); !ok {
				t.Fatal("animation tools missing")
			}
		}
		tc.submit = func(_ *testing.T, d *ui.Driver, apply bool) {
			if !apply {
				if n, ok := d.A11yFind(a11y.RoleButton, i18n.T("shell.commands.close")); ok {
					d.Click(center(n.Bounds))
				}
			}
		}
		tc.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
			semanticEqual(t, "animation pane shown", s.activePPT().anim.pane, true)
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("review", "批注列表"), semanticCase("review", "显示/隐藏标记", "批注列表"),
	} {
		tc.setup = func(t *testing.T, s *Shell) {
			slide := s.activePPT().p.Slides[1]
			if err := slide.AddComment("Audit reviewer", "Second slide comment", 300, 300, time.Unix(120, 0)); err != nil {
				t.Fatal(err)
			}
		}
		tc.fill = func(*testing.T, *ui.Driver) {}
		tc.confirm = i18n.T("ribbon.toolbar.next")
		tc.cancel = i18n.T("sheet.advanced.ok")
		tc.checkUI = func(t *testing.T, s *Shell, d *ui.Driver) {
			semanticEqual(t, "comment slide", s.activePPT().index, 1)
			if _, found := d.FindText("Second slide comment"); !found {
				t.Fatal("comment not visible")
			}
		}
		cases = append(cases, tc)
	}
	for _, tab := range []string{"home", "insert"} {
		layout := semanticCase(tab, "新建幻灯片", "按版式新建幻灯片")
		layout.fill = func(*testing.T, *ui.Driver) {}
		layout.submit = func(t *testing.T, d *ui.Driver, apply bool) {
			if apply {
				click(t, d, a11y.RoleButton, i18n.T("slides.commands.twoContent"))
			} else {
				d.Click(geom.Pt(1800, 900))
			}
		}
		layout.check = func(t *testing.T, m ribbonSemanticModel) {
			if len(m.deck.Slides) != 3 {
				t.Fatalf("slide count = %d, want 3", len(m.deck.Slides))
			}
			newSlide := m.deck.Slides[1]
			if newSlide.Layout == nil {
				t.Fatal("new slide has no layout")
			}
			semanticEqual(t, "selected layout", newSlide.Layout.Kind, "twoObj")
		}
		cases = append(cases, layout)
		preset := semanticCase(tab, "文本框", "自定义文本框", "添加自定义文本框")
		preset.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("slides.dropdown.textbox.name"), "Audit box")
			semanticType(t, d, i18n.T("ribbon.toolbar.text"), "Reusable audit content")
			click(t, d, a11y.RoleCheckbox, i18n.T("word.insert.verticalTextBox"))
		}
		preset.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
			presets, err := s.st.PPTTextBoxPresets()
			if err != nil || len(presets) != 1 {
				t.Fatalf("stored presets = %v, error %v", presets, err)
			}
			value := presets[0]
			semanticEqual(t, "preset name", value.Name, "Audit box")
			semanticEqual(t, "preset text", value.Text, "Reusable audit content")
			semanticEqual(t, "preset orientation", value.Vertical, true)
		}
		preset.checkCancel = func(t *testing.T, s *Shell) {
			presets, err := s.st.PPTTextBoxPresets()
			if err != nil {
				t.Fatal(err)
			}
			semanticEqual(t, "cancel did not store preset", len(presets), 0)
		}
		cases = append(cases, preset)
	}

	return cases
}
