package shell

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

func pptSemanticEditCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, entry := range []struct{ label, rgb string }{
		{"黑色", "0F172A"}, {"白色", "FFFFFF"}, {"蓝色", "1E4FD8"}, {"浅蓝", "DBEAFE"},
		{"红色", "E5484D"}, {"橙色", "EA580C"}, {"绿色", "1F9D55"}, {"紫色", "7C5CFF"},
		{"跟随主题", ""},
	} {
		for _, group := range []struct{ tab, button string }{
			{"home", "形状填充"}, {"drawingTools", "形状填充"},
			{"home", "形状轮廓"}, {"drawingTools", "形状轮廓"},
			{"home", "字体颜色选项"}, {"textTools", "字体颜色选项"}, {"textTools", "艺术字样式"},
			{"tableTools", "底纹"}, {"design", "背景"},
		} {
			tc := semanticCase(group.tab, group.button, entry.label)
			if group.tab == "design" {
				tc.path = []string{"填充背景", entry.label}
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				want := dml.Color{Kind: "srgbClr", Value: entry.rgb}
				var got dml.Color
				switch group.button {
				case "形状填充":
					got = pptSemanticText(t, m).Fill.Color
				case "形状轮廓":
					got = pptSemanticText(t, m).Line.Color
				case "字体颜色选项", "艺术字样式":
					got = pptSemanticText(t, m).Text.Paras[0].Runs[0].Color
				case "底纹":
					for _, item := range m.deck.Slides[0].Shapes {
						if frame, ok := item.(*pptx.GraphicFrame); ok && frame.Table != nil {
							got = frame.Table.Rows[1].Cells[1].Fill.Color
						}
					}
				case "背景":
					got = m.deck.Slides[0].Background.Color
				}
				if entry.rgb == "" {
					want = dml.Color{Kind: "schemeClr", Value: "accent1"}
					switch group.button {
					case "字体颜色选项", "艺术字样式":
						want.Value = "tx1"
					case "背景":
						want = dml.Color{}
					}
				}
				semanticEqual(t, "color kind", got.Kind, want.Kind)
				semanticEqual(t, "color value", got.Value, want.Value)
			}
			cases = append(cases, tc)
		}
	}
	for _, group := range []struct{ tab, button, leaf string }{
		{"home", "形状填充", "无填充"}, {"drawingTools", "形状填充", "无填充"},
		{"home", "形状轮廓", "无线条"}, {"drawingTools", "形状轮廓", "无线条"},
	} {
		tc := semanticCase(group.tab, group.button, group.leaf)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			shape := pptSemanticText(t, m)
			paint := shape.Fill
			if group.button == "形状轮廓" {
				paint = shape.Line
			}
			semanticEqual(t, "paint", paint.Kind, "noFill")
		}
		cases = append(cases, tc)
	}

	for _, tab := range []string{"home", "textTools"} {
		for _, entry := range []struct{ button, label, value string }{
			{"文本对齐", "顶端对齐", "t"}, {"文本对齐", "中部对齐", "ctr"}, {"文本对齐", "底端对齐", "b"},
			{"文字方向", "横排", "horz"}, {"文字方向", "竖排", "vert"},
		} {
			tc := semanticCase(tab, entry.button, entry.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				text := pptSemanticText(t, m).Text
				value := text.Anchor
				if entry.button == "文字方向" {
					value = text.Vertical
				}
				semanticEqual(t, "text body property", value, entry.value)
			}
			cases = append(cases, tc)
		}
		for _, item := range []struct{ label, kind string }{{"项目符号", "buChar"}, {"编号", "buAutoNum"}} {
			tc := semanticCase(tab, item.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				semanticEqual(t, "bullet type", pptSemanticText(t, m).Text.Paras[0].BulletKind, item.kind)
			}
			cases = append(cases, tc)
		}
	}
	for _, entry := range []struct {
		label        string
		rot          int
		flipH, flipV bool
	}{
		{"向左旋转 90°", 16200000, false, false}, {"向右旋转 90°", 5400000, false, false},
		{"水平翻转", 0, true, false}, {"垂直翻转", 0, false, true},
	} {
		for _, tab := range []string{"home", "drawingTools", "pictureTools"} {
			tc := semanticCase(tab, "旋转", entry.label)
			if tab == "home" {
				tc = semanticCase(tab, "排列", "旋转", entry.label)
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				frame := pptSemanticText(t, m).Xfrm
				if tab == "pictureTools" {
					for _, item := range m.deck.Slides[0].Shapes {
						if pic, ok := item.(*pptx.Pic); ok {
							frame = pic.Xfrm
							break
						}
					}
				}
				semanticEqual(t, "rotation", frame.RotDeg60k, entry.rot)
				semanticEqual(t, "horizontal flip", frame.FlipH, entry.flipH)
				semanticEqual(t, "vertical flip", frame.FlipV, entry.flipV)
			}
			cases = append(cases, tc)
		}
	}
	for _, tab := range []string{"drawingTools", "pictureTools", "tableTools"} {
		tc := semanticCase(tab, "大小和位置")
		tc.fill = func(t *testing.T, d *ui.Driver) {
			for _, field := range []struct{ key, value string }{
				{"slides.commands.width", "20"}, {"slides.commands.height", "25"},
				{"ribbon.toolbar.rotate", "30"}, {"slides.commands.horizontal", "12"}, {"slides.commands.vertical", "15"},
			} {
				semanticType(t, d, i18n.T(field.key), field.value)
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			frame := pptSemanticText(t, m).Xfrm
			for _, item := range m.deck.Slides[0].Shapes {
				switch x := item.(type) {
				case *pptx.Pic:
					if tab == "pictureTools" {
						frame = x.Xfrm
					}
				case *pptx.GraphicFrame:
					if tab == "tableTools" && x.Table != nil {
						frame = x.Xfrm
					}
				}
			}
			semanticNear(t, "width percent", math.Round(float64(frame.ExtCX)*1000/float64(m.deck.SlideWEMU))/10, 20)
			semanticNear(t, "height percent", math.Round(float64(frame.ExtCY)*1000/float64(m.deck.SlideHEMU))/10, 25)
			semanticNear(t, "x percent", math.Round(float64(frame.OffX)*1000/float64(m.deck.SlideWEMU))/10, 12)
			semanticNear(t, "y percent", math.Round(float64(frame.OffY)*1000/float64(m.deck.SlideHEMU))/10, 15)
			semanticEqual(t, "rotation", frame.RotDeg60k, 1800000)
		}
		cases = append(cases, tc)
	}
	for _, tab := range []string{"insert", "review"} {
		tc := semanticCase(tab, "新建批注")
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("word.review.commentText"), "Review slide audit")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			items, err := m.deck.Slides[0].Comments()
			if err != nil || len(items) != 1 {
				t.Fatalf("slide comments = %+v, err %v", items, err)
			}
			semanticEqual(t, "comment content", items[0].Text, "Review slide audit")
		}
		cases = append(cases, tc)
	}
	for _, tab := range []string{"home", "insert"} {
		tc := semanticCase(tab, "图片", "本机图片…")
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			var count int
			for _, item := range m.deck.Slides[0].Shapes {
				if pic, ok := item.(*pptx.Pic); ok {
					count++
					data, err := m.deck.ImageData(m.deck.Slides[0], pic.RelID)
					if err != nil || !bytes.HasPrefix(data, []byte("\x89PNG")) {
						t.Fatalf("inserted picture image data is malformed (%v)", err)
					}
				}
			}
			semanticEqual(t, "pictures on active slide", count, 2)
		}
		cases = append(cases, tc)
	}
	for _, glyph := range []string{"©", "®", "™", "✓", "★", "∞", "±", "×", "μ", "Ω", "€", "¥", "→"} {
		tc := semanticCase("insert", "符号", glyph)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			text := pptx.ShapeText(m.deck.Slides[0].Shapes)
			semanticEqual(t, "symbol on active slide", strings.Contains(strings.Join(text, "\n"), glyph), true)
		}
		cases = append(cases, tc)
	}
	return cases
}
