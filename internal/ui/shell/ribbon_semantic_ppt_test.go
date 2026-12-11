package shell

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestRibbonSemantic_PPT(t *testing.T) {
	cases := append(pptSemanticObjectCases(), pptSemanticTimingCases()...)
	cases = append(cases, pptSemanticEditCases()...)
	cases = append(cases, pptSemanticDeckCases()...)
	cases = append(cases, pptSemanticViews()...)
	cases = append(cases, pptSemanticDialogs()...)
	cases = append(cases, pptSemanticClipboardCases()...)
	cases = append(cases, pptSemanticMediaCases()...)
	cases = append(cases, pptSemanticWorkflowCases()...)
	runRibbonSemantic(t, kind.PPT, append(cases, pptSemanticToolsCases()...))
}

func pptSemanticText(t *testing.T, m ribbonSemanticModel) *pptx.SpShape {
	t.Helper()
	for _, item := range m.deck.Slides[0].Shapes {
		if shape, ok := item.(*pptx.SpShape); ok && shape.Text != nil && shape.Text.PlainText() == "Alpha 中文審閱 audit slide" {
			return shape
		}
	}
	t.Fatal("seeded text box not found")
	return nil
}

func pptSemanticTable(t *testing.T, m ribbonSemanticModel, rows, cols int) {
	t.Helper()
	var table *pptx.Table
	for _, item := range m.deck.Slides[0].Shapes {
		if frame, ok := item.(*pptx.GraphicFrame); ok && frame.Table != nil {
			table = frame.Table
		}
	}
	if table == nil {
		t.Fatal("slide has no table")
	}
	semanticEqual(t, "rows", len(table.Rows), rows)
	semanticEqual(t, "columns", len(table.ColumnWidthsEMU), cols)
	for _, row := range table.Rows {
		semanticEqual(t, "row cell count", len(row.Cells), cols)
	}
}

func pptSemanticObjectCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for rows := 1; rows <= 8; rows++ {
		for cols := 1; cols <= 10; cols++ {
			tc := semanticCase("insert", "表格", fmt.Sprintf("%d 行 %d 列", rows, cols))
			tc.check = func(t *testing.T, m ribbonSemanticModel) { pptSemanticTable(t, m, rows, cols) }
			cases = append(cases, tc)
		}
	}
	table := semanticCase("insert", "表格", "插入表格")
	table.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("slides.menus.rows"), "5")
		semanticType(t, d, i18n.T("slides.menus.columns"), "7")
	}
	table.check = func(t *testing.T, m ribbonSemanticModel) { pptSemanticTable(t, m, 5, 7) }
	cases = append(cases, table)
	for _, item := range []struct {
		trigger, leaf string
		rows, cols    int
	}{
		{"插入", "插入行", 3, 2}, {"插入", "插入列", 2, 3}, {"删除", "删除行", 1, 2}, {"删除", "删除列", 2, 1},
	} {
		tc := semanticCase("tableTools", item.trigger, item.leaf)
		tc.check = func(t *testing.T, m ribbonSemanticModel) { pptSemanticTable(t, m, item.rows, item.cols) }
		cases = append(cases, tc)
	}
	for _, tab := range []string{"home", "insert"} {
		for _, item := range []struct{ label, geom string }{
			{"矩形", "rect"}, {"圆角矩形", "roundRect"}, {"椭圆", "ellipse"}, {"三角形", "triangle"}, {"直角三角形", "rtTriangle"},
			{"菱形", "diamond"}, {"五边形", "pentagon"}, {"六边形", "hexagon"}, {"五角星", "star5"}, {"心形", "heart"},
			{"云形", "cloud"}, {"图文框", "frame"}, {"直线", "line"}, {"箭头", "straightConnector1"}, {"右箭头", "rightArrow"},
			{"双向箭头", "leftRightArrow"}, {"上箭头", "upArrow"}, {"燕尾形", "chevron"}, {"对话气泡", "wedgeRectCallout"},
			{"椭圆标注", "wedgeEllipseCallout"}, {"大括号", "bracePair"},
		} {
			tc := semanticCase(tab, "形状", item.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				shapes := m.deck.Slides[0].Shapes
				shape, ok := shapes[len(shapes)-1].(*pptx.SpShape)
				if !ok {
					t.Fatalf("inserted shape is %T", shapes[len(shapes)-1])
				}
				semanticEqual(t, "preset geometry", shape.Geom, item.geom)
			}
			cases = append(cases, tc)
		}
	}
	for _, tab := range []string{"home", "textTools"} {
		for _, font := range []string{"微软雅黑", "黑体", "宋体", "楷体", "Arial"} {
			tc := semanticCase(tab, "字体", font)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				semanticEqual(t, "Latin font", pptSemanticText(t, m).Text.Paras[0].Runs[0].Font, font)
			}
			cases = append(cases, tc)
		}
		for _, size := range []int{8, 10, 12, 14, 16, 18, 20, 24, 28, 32, 36, 40, 48, 60, 72} {
			tc := semanticCase(tab, "字号", strconv.Itoa(size))
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				semanticEqual(t, "font size", pptSemanticText(t, m).Text.Paras[0].Runs[0].SizeHundredthPt, size*100)
			}
			cases = append(cases, tc)
		}
		for _, item := range []struct{ label, value string }{
			{"左对齐", "l"}, {"居中", "ctr"}, {"右对齐", "r"}, {"两端对齐", "just"},
		} {
			if tab == "textTools" && item.label == "两端对齐" {
				continue
			}
			tc := semanticCase(tab, item.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				semanticEqual(t, "alignment", pptSemanticText(t, m).Text.Paras[0].Align, item.value)
			}
			cases = append(cases, tc)
		}
		for _, item := range []struct {
			label string
			check func(*testing.T, dml.Run)
		}{
			{"加粗", func(t *testing.T, r dml.Run) { semanticEqual(t, "bold", r.Bold, true) }},
			{"倾斜", func(t *testing.T, r dml.Run) { semanticEqual(t, "italic", r.Italic, true) }},
			{"下划线", func(t *testing.T, r dml.Run) { semanticEqual(t, "underline", r.Underline, "sng") }},
			{"删除线", func(t *testing.T, r dml.Run) { semanticEqual(t, "strike", r.Strike, "sngStrike") }},
		} {
			if tab == "textTools" && item.label == "删除线" {
				continue
			}
			tc := semanticCase(tab, item.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) { item.check(t, pptSemanticText(t, m).Text.Paras[0].Runs[0]) }
			cases = append(cases, tc)
		}
	}
	for _, item := range []struct {
		label         string
		width, height int64
	}{
		{"标准（4:3）", 9144000, 6858000}, {"宽屏（16:9）", 12192000, 6858000}, {"自定义大小…", 9720000, 5400000},
	} {
		tc := semanticCase("design", "幻灯片大小", item.label)
		if item.label == "自定义大小…" {
			tc.fill = func(t *testing.T, d *ui.Driver) {
				semanticType(t, d, i18n.T("word.view.widthCm"), "27")
				semanticType(t, d, i18n.T("word.view.heightCm"), "15")
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "slide size", [2]int64{m.deck.SlideWEMU, m.deck.SlideHEMU}, [2]int64{item.width, item.height})
		}
		cases = append(cases, tc)
	}
	return cases
}

func pptSemanticTimingCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, item := range []struct{ label, value string }{{"无", ""}, {"淡出", "fade"}, {"推入", "push"}, {"擦除", "wipe"}, {"缩放", "zoom"}} {
		for _, button := range []string{"", "切换效果"} {
			tc := semanticCase("transitions", item.label)
			if button != "" {
				tc = semanticCase("transitions", button, item.label)
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				var value string
				if tr := m.deck.Slides[0].Transition; tr != nil {
					value = tr.Kind
				}
				semanticEqual(t, "transition", value, item.value)
			}
			cases = append(cases, tc)
		}
	}
	for _, item := range []struct{ label, direction string }{{"自右侧", "l"}, {"自左侧", "r"}, {"自底部", "u"}, {"自顶部", "d"}} {
		tc := semanticCase("transitions", "效果选项", item.label)
		tc.setup = func(_ *testing.T, s *Shell) { s.activePPT().current().Transition.Kind = "push" }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "direction", m.deck.Slides[0].Transition.Direction, item.direction)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		button, label string
		ms            int
	}{
		{"速度", "快速", 250}, {"速度", "慢速", 1000}, {"持续时间", "0.3 秒", 300}, {"持续时间", "0.7 秒", 700}, {"持续时间", "1.2 秒", 1200}, {"持续时间", "2.0 秒", 2000},
	} {
		tc := semanticCase("transitions", item.button, item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "transition ms", m.deck.Slides[0].Transition.DurMs, item.ms)
		}
		cases = append(cases, tc)
	}
	for _, sec := range []int{1, 3, 5, 10, 30, 60} {
		tc := semanticCase("transitions", "自动换片", fmt.Sprintf("%d.0 秒", sec))
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			delay, ok := m.deck.Slides[0].AdvanceTime()
			semanticEqual(t, "automatic", ok, true)
			semanticEqual(t, "delay", delay, time.Duration(sec)*time.Second)
		}
		cases = append(cases, tc)
	}
	effects := []struct{ label, kind, id string }{
		{"淡入", "entr", "10"}, {"飞入", "entr", "2"}, {"缩放", "entr", "23"}, {"浮入", "entr", "42"}, {"擦除", "entr", "22"},
		{"脉冲", "emph", "6"}, {"旋转", "emph", "8"}, {"变大／缩小", "emph", "1"}, {"消失", "exit", "1"}, {"淡出", "exit", "10"},
		{"飞出", "exit", "2"}, {"缩小", "exit", "23"}, {"擦出", "exit", "22"},
	}
	pptEffect := func(t *testing.T, m ribbonSemanticModel, match func(pptx.Effect) bool) pptx.Effect {
		t.Helper()
		shape := pptSemanticText(t, m)
		if timing := m.deck.Slides[0].Timing; timing != nil {
			for _, effect := range timing.Effects {
				if effect.Shape == shape.ID && match(effect) {
					return effect
				}
			}
		}
		t.Fatal("expected effect on the selected text box")
		return pptx.Effect{}
	}
	for i, item := range effects {
		for _, button := range []string{"", "动画效果", "添加效果"} {
			if button == "" && i >= 5 {
				continue
			}
			tc := semanticCase("animations", item.label)
			if button != "" {
				tc = semanticCase("animations", button, item.label)
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				pptEffect(t, m, func(e pptx.Effect) bool { return e.Kind == item.kind && e.Preset == item.id })
			}
			cases = append(cases, tc)
		}
	}
	for _, item := range []struct {
		button, label string
		ms            int
	}{
		{"持续时间", "0.3 秒", 300}, {"持续时间", "0.8 秒", 800}, {"持续时间", "1.2 秒", 1200}, {"持续时间", "2.0 秒", 2000},
		{"延迟", "0.5 秒", 500}, {"延迟", "1.0 秒", 1000}, {"延迟", "2.0 秒", 2000}, {"延迟", "5.0 秒", 5000},
	} {
		tc := semanticCase("animations", item.button, item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			e := pptEffect(t, m, func(e pptx.Effect) bool { return e.Kind == "entr" && e.Preset == "1" })
			value := e.DurMs
			if item.button == "延迟" {
				value = e.DelayMs
			}
			semanticEqual(t, "milliseconds", value, item.ms)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct{ label, trigger string }{{"与上一动画同时", "withPrev"}, {"在上一动画之后", "afterPrev"}} {
		tc := semanticCase("animations", "开始", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			e := pptEffect(t, m, func(e pptx.Effect) bool { return e.Kind == "entr" && e.Preset == "1" })
			semanticEqual(t, "animation trigger", e.Trigger, item.trigger)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label string
		value pptx.TextBuild
	}{{"按段落", pptx.TextByParagraph}, {"按词", pptx.TextByWord}, {"按字", pptx.TextByLetter}} {
		tc := semanticCase("animations", "文本播放方式", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			e := pptEffect(t, m, func(e pptx.Effect) bool { return e.Kind == "entr" && e.Preset == "1" })
			semanticEqual(t, "text build", e.TextBuild, item.value)
		}
		cases = append(cases, tc)
	}
	return cases
}
