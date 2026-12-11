package shell

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

func pptSemanticDeckCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, group := range []struct {
		tab, button, leaf string
		duplicate         bool
	}{
		{"home", "新建幻灯片", "新建幻灯片", false}, {"insert", "新建幻灯片", "新建幻灯片", false},
		{"home", "新建幻灯片", "复制幻灯片", true}, {"insert", "新建幻灯片", "复制幻灯片", true},
		{"home", "复制幻灯片", "", true},
	} {
		tc := semanticCase(group.tab, group.button)
		if group.leaf != "" {
			tc.path = []string{group.leaf}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			if len(m.deck.Slides) != 3 {
				t.Fatalf("slides = %d, want 3", len(m.deck.Slides))
			}
			text := strings.Join(pptx.ShapeText(m.deck.Slides[1].Shapes), "")
			semanticEqual(t, "inserted slide copied source text", strings.Contains(text, "Alpha 中文審閱 audit slide"), group.duplicate)
		}
		cases = append(cases, tc)
	}
	for _, layout := range []struct{ label, kind string }{
		{"标题幻灯片", "title"}, {"标题和内容", "obj"}, {"两栏内容", "twoObj"}, {"仅标题", "titleOnly"}, {"比较", "twoTxTwoObj"},
	} {
		for _, tab := range []string{"home", "design"} {
			tc := semanticCase(tab, "版式", layout.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				slide := m.deck.Slides[0]
				if slide.Layout == nil {
					t.Fatal("slide lacks a layout")
				}
				semanticEqual(t, "layout kind", slide.Layout.Kind, layout.kind)
				pptSemanticText(t, m)
			}
			cases = append(cases, tc)
		}
	}
	for _, group := range []struct {
		tab, button string
		path        []string
	}{
		{"home", "重置", nil}, {"design", "幻灯片母版", []string{"重置"}},
	} {
		tc := semanticCase(group.tab, group.button, group.path...)
		tc.setup = func(_ *testing.T, s *Shell) {
			v := s.activePPT()
			layout := v.p.Layouts[1]
			v.current().Layout = layout
			v.current().AddShape(&pptx.SpShape{Placeholder: &pptx.PH{Type: "title", Index: 0}, Xfrm: dml.Xfrm{OffX: 2320000, OffY: 150000}})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, item := range m.deck.Slides[0].Shapes {
				if shape, ok := item.(*pptx.SpShape); ok && shape.Placeholder != nil && shape.Placeholder.Type == "title" {
					semanticEqual(t, "placeholder uses layout transform", shape.Xfrm, dml.Xfrm{})
					return
				}
			}
			t.Fatal("title placeholder missing")
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct{ label, accent string }{
		{"品牌蓝", "1E4FD8"}, {"简白", "334155"}, {"深夜", "60A5FA"}, {"暖橙", "EA580C"},
	} {
		for _, button := range []string{"", "主题", "配色方案"} {
			tc := semanticCase("design", entry.label)
			if button != "" {
				tc = semanticCase("design", button, entry.label)
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				if m.deck.Theme == nil {
					t.Fatal("expected applied theme")
				}
				semanticEqual(t, "theme name", m.deck.Theme.Name, entry.label)
				semanticEqual(t, "first accent", m.deck.Theme.Colors["accent1"].Value, entry.accent)
			}
			cases = append(cases, tc)
		}
	}
	for _, entry := range []struct {
		label string
		want  int
	}{{"增大字号", 2645}, {"减小字号", 2001}} {
		tc := semanticCase("home", entry.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "font size", pptSemanticText(t, m).Text.Paras[0].Runs[0].SizeHundredthPt, entry.want)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct {
		label string
		level int
	}{{"减少缩进", 0}, {"增加缩进", 1}} {
		tc := semanticCase("home", entry.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "paragraph level", pptSemanticText(t, m).Text.Paras[0].Level, entry.level)
		}
		cases = append(cases, tc)
	}

	for _, entry := range []struct{ label, mode string }{
		{"左对齐", "left"}, {"水平居中", "center"}, {"右对齐", "right"}, {"顶端对齐", "top"},
		{"垂直居中", "middle"}, {"底端对齐", "bottom"}, {"横向分布", "distH"}, {"纵向分布", "distV"},
	} {
		for _, tab := range []string{"home", "drawingTools"} {
			tc := semanticCase(tab, "对齐", entry.label)
			if tab == "home" {
				tc = semanticCase(tab, "排列", "对齐", entry.label)
			}
			tc.setup = func(_ *testing.T, s *Shell) {
				v := s.activePPT()
				v.view().Selected = nil
				for _, x := range []int64{100000, 1800000, 5400000} {
					sh := &pptx.SpShape{Name: "Alignment marker", Geom: "rect", Xfrm: dml.Xfrm{OffX: x, OffY: x / 2, ExtCX: 820000, ExtCY: 410000}}
					v.current().AddShape(sh)
					v.view().Selected = append(v.view().Selected, sh.ID)
				}
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				var frames []dml.Xfrm
				for _, item := range m.deck.Slides[0].Shapes {
					if x, ok := item.(*pptx.SpShape); ok && x.Name == "Alignment marker" {
						frames = append(frames, x.Xfrm)
					}
				}
				if len(frames) != 3 {
					t.Fatalf("alignment markers = %+v", frames)
				}
				for i, f := range frames {
					wantX, wantY := f.OffX, f.OffY
					switch entry.mode {
					case "left":
						wantX = 100000
					case "center":
						wantX = 2750000
					case "right":
						wantX = 5400000
					case "top":
						wantY = 50000
					case "middle":
						wantY = 1375000
					case "bottom":
						wantY = 2700000
					case "distH":
						wantX = []int64{100000, 2750000, 5400000}[i]
					case "distV":
						wantY = []int64{50000, 1375000, 2700000}[i]
					}
					semanticEqual(t, "horizontal offset", f.OffX, wantX)
					semanticEqual(t, "vertical offset", f.OffY, wantY)
				}
			}
			cases = append(cases, tc)
		}
	}
	for _, entry := range []struct {
		label         string
		before, after int
	}{
		{"置于顶层", 0, 2}, {"置于底层", 2, 0}, {"上移一层", 0, 1}, {"下移一层", 2, 1},
	} {
		for _, tab := range []string{"home", "drawingTools"} {
			tc := semanticCase(tab, entry.label)
			if tab == "home" {
				tc = semanticCase(tab, "排列", entry.label)
			}
			tc.setup = func(_ *testing.T, s *Shell) {
				v := s.activePPT()
				for i := range 3 {
					name := "Layer marker"
					if i == entry.before {
						name = "Selected layer marker"
					}
					sh := &pptx.SpShape{Name: name, Geom: "rect", Xfrm: dml.Xfrm{OffX: int64(i) * 890000, ExtCX: 100000, ExtCY: 100000}}
					v.current().AddShape(sh)
					if i == entry.before {
						v.view().Selected = []int{sh.ID}
					}
				}
				v.current().Shapes = v.current().Shapes[len(v.current().Shapes)-3:]
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				shapes := m.deck.Slides[0].Shapes
				if len(shapes) != 3 {
					t.Fatalf("shapes = %d", len(shapes))
				}
				semanticEqual(t, "new z order", shapes[entry.after].(*pptx.SpShape).Name, "Selected layer marker")
			}
			cases = append(cases, tc)
		}
	}
	for _, entry := range []struct {
		label string
		media pptx.MediaKind
		ext   string
	}{
		{"音频", pptx.AudioMedia, "wav"}, {"视频", pptx.VideoMedia, "mp4"},
	} {
		leaf := "插入音频"
		if entry.media == pptx.VideoMedia {
			leaf = "本地视频"
		}
		tc := semanticCase("insert", entry.label, leaf)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			media := m.deck.Slides[0].Media()
			if len(media) != 1 {
				t.Fatalf("media entries = %+v", media)
			}
			semanticEqual(t, "media kind", media[0].Kind, entry.media)
			semanticEqual(t, "media extension", strings.TrimPrefix(media[0].Asset.Extension, "."), entry.ext)
			if len(media[0].Asset.Data()) == 0 {
				t.Fatal("missing embedded media bytes")
			}
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{semanticCase("insert", "对象"), semanticCase("insert", "附件", "文件对象")} {
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			slide := m.deck.Slides[0]
			for _, item := range slide.Shapes {
				if frame, ok := item.(*pptx.GraphicFrame); ok && frame.Attachment != nil {
					name, data, err := slide.AttachmentData(frame)
					if err != nil {
						t.Fatal(err)
					}
					semanticEqual(t, "attachment file name", name, "audit.png")
					semanticEqual(t, "PNG payload", bytes.HasPrefix(data, []byte("\x89PNG")), true)
					return
				}
			}
			t.Fatal("attachment missing")
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("review", "转换为简体中文"), semanticCase("review", "转换为繁体中文"),
	} {
		want := "审阅"
		if strings.Contains(tc.button, "繁体") {
			want = "審閱"
		}
		tc.setup = func(_ *testing.T, s *Shell) {
			if want == "審閱" {
				for _, item := range s.activePPT().current().Shapes {
					if shape, ok := item.(*pptx.SpShape); ok && shape.Text != nil && strings.Contains(shape.Text.PlainText(), "審閱") {
						shape.Text.Paras[0].Runs[0].Text = "审阅"
					}
				}
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "Chinese conversion", strings.Contains(strings.Join(pptx.ShapeText(m.deck.Slides[0].Shapes), "\n"), want), true)
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("home", "查找", "替换"), semanticCase("home", "替换"), semanticCase("home", "统一字体"), semanticCase("design", "统一字体", "批量设置字体"),
	} {
		replace := tc.button == "查找" || tc.button == "替换"
		if replace {
			tc.confirm = "全部替换"
		}
		tc.fill = func(t *testing.T, d *ui.Driver) {
			if replace {
				semanticType(t, d, i18n.T("ribbon.toolbar.find"), "audit")
				semanticType(t, d, i18n.T("word.spelling.replaceWith"), "tested")
			} else {
				semanticType(t, d, i18n.T("ribbon.toolbar.font"), "Courier New")
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			if replace {
				full := strings.Join(pptx.ShapeText(m.deck.Slides[0].Shapes), "\n")
				semanticEqual(t, "new text", strings.Contains(full, "tested slide"), true)
			} else {
				run := pptSemanticText(t, m).Text.Paras[0].Runs[0]
				semanticEqual(t, "Latin font", run.Font, "Courier New")
				semanticEqual(t, "East Asian font", run.EastAsiaFont, "Courier New")
			}
		}
		cases = append(cases, tc)
	}
	cases = append(cases, pptSemanticOtherCases()...)
	return cases
}

func pptSemanticOtherCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tc := range []ribbonSemanticCase{
		semanticCase("animations", "删除动画", "删除所选对象的所有动画"),
		semanticCase("animations", "删除动画", "删除当前幻灯片的所有动画"),
		semanticCase("animations", "删除动画", "删除演示文稿中的所有动画"),
	} {
		scope := tc.path[0]
		tc.setup = func(_ *testing.T, s *Shell) {
			v := s.activePPT()
			for _, slide := range v.p.Slides {
				sh := &pptx.SpShape{Name: "Other animation", Geom: "rect"}
				slide.AddShape(sh)
				if slide.Timing == nil {
					slide.Timing = &pptx.Timing{}
				}
				slide.Timing.Effects = append(slide.Timing.Effects, pptx.Effect{Shape: sh.ID, Kind: "entr", Preset: "1", DurMs: 500})
				slide.Touch()
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for i, slide := range m.deck.Slides {
				var count int
				if slide.Timing != nil {
					count = len(slide.Timing.Effects)
				}
				want := 1
				if scope == "删除演示文稿中的所有动画" || i == 0 && scope == "删除当前幻灯片的所有动画" {
					want = 0
				}
				semanticEqual(t, "remaining animations", count, want)
			}
		}
		cases = append(cases, tc)
	}
	apply := semanticCase("transitions", "应用到全部")
	apply.check = func(t *testing.T, m ribbonSemanticModel) {
		for _, slide := range m.deck.Slides {
			if slide.Transition == nil {
				t.Fatal("transition missing")
			}
			semanticEqual(t, "applied transition", slide.Transition.Kind, "fade")
			semanticEqual(t, "applied duration", slide.Transition.DurMs, 500)
		}
	}
	cases = append(cases, apply)
	sound := semanticCase("transitions", "声音")
	sound.check = func(t *testing.T, m ribbonSemanticModel) {
		asset := m.deck.Slides[0].TransitionAudio()
		semanticEqual(t, "sound is WAV", bytes.HasPrefix(asset.Data(), []byte("RIFF")), true)
	}
	cases = append(cases, sound)
	hide := semanticCase("slideShow", "隐藏幻灯片")
	hide.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "active slide is hidden", m.deck.Slides[0].Hidden, true)
		semanticEqual(t, "next slide stays visible", m.deck.Slides[1].Hidden, false)
	}
	cases = append(cases, hide)
	for _, label := range []string{"无效果", "外部阴影"} {
		tc := semanticCase("drawingTools", "形状效果", label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "outer shadow", pptSemanticText(t, m).OuterShadow, label == "外部阴影")
		}
		cases = append(cases, tc)
	}
	for _, group := range []struct {
		tab, button string
		path        []string
	}{
		{"drawingTools", "删除", nil}, {"pictureTools", "删除", nil}, {"tableTools", "删除", []string{"删除表格"}},
	} {
		tc := semanticCase(group.tab, group.button, group.path...)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			shapes := m.deck.Slides[0].Shapes
			for _, item := range shapes {
				switch s := item.(type) {
				case *pptx.SpShape:
					if group.tab == "drawingTools" && s.Text != nil && strings.Contains(s.Text.PlainText(), "Alpha") {
						t.Fatal("text box survived")
					}
				case *pptx.Pic:
					if group.tab == "pictureTools" {
						t.Fatal("picture survived")
					}
				case *pptx.GraphicFrame:
					if group.tab == "tableTools" && s.Table != nil {
						t.Fatal("table survived")
					}
				}
			}
		}
		cases = append(cases, tc)
	}
	for _, tab := range []string{"home", "insert"} {
		for _, entry := range []struct{ label, vertical string }{{"横排文本框", ""}, {"竖排文本框", "vert"}} {
			tc := semanticCase(tab, "文本框", entry.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				shapes := m.deck.Slides[0].Shapes
				last, ok := shapes[len(shapes)-1].(*pptx.SpShape)
				if !ok || last.Text == nil {
					t.Fatalf("text box not inserted: %T", shapes[len(shapes)-1])
				}
				semanticEqual(t, "text direction", last.Text.Vertical, entry.vertical)
			}
			cases = append(cases, tc)
		}
	}
	dup := semanticCase("drawingTools", "复制")
	dup.check = func(t *testing.T, m ribbonSemanticModel) {
		var ids []int
		for _, item := range m.deck.Slides[0].Shapes {
			if sh, ok := item.(*pptx.SpShape); ok && sh.Text != nil && sh.Text.PlainText() == "Alpha 中文審閱 audit slide" {
				ids = append(ids, sh.ID)
			}
		}
		if len(ids) != 2 || ids[0] == ids[1] {
			t.Fatalf("duplicated object IDs = %v", ids)
		}
	}
	cases = append(cases, dup)
	return cases
}
