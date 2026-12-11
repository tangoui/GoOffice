package shell

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
)

func wordSemanticPageCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, item := range []struct{ label, value string }{
		{"白色", "FFFFFF"}, {"浅灰", "F2F3F5"}, {"浅蓝", "DBEAFE"}, {"浅绿", "DCFCE7"}, {"浅黄", "FEF3C7"}, {"浅粉", "FCE7F3"},
	} {
		tc := semanticCase("page", "背景", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "page background", m.word.PageBackground, item.value)
		}
		cases = append(cases, tc)
	}
	background := semanticCase("page", "背景", "其他填充颜色…")
	background.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("word.appearance.color"), "ab0255") }
	background.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "page background", m.word.PageBackground, "AB0255")
	}
	cases = append(cases, background)
	border := semanticCase("page", "页面边框")
	border.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("word.appearance.color"), "AB0255")
		semanticType(t, d, i18n.T("word.appearance.widthPt"), "2.5")
	}
	border.check = func(t *testing.T, m ribbonSemanticModel) {
		b := m.word.Sections[0].PageBorder
		semanticEqual(t, "line color", b.Color, "AB0255")
		semanticEqual(t, "line width in eighths", b.SizeEighthPt, 20)
		semanticEqual(t, "line style", b.Style, "single")
	}
	cases = append(cases, border)
	paper := semanticCase("page", "纸张大小", "其他纸张大小…")
	paper.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("word.view.widthCm"), "20.32")
		semanticType(t, d, i18n.T("word.view.heightCm"), "25.4")
	}
	paper.check = func(t *testing.T, m ribbonSemanticModel) {
		p := m.word.Sections[0]
		semanticEqual(t, "paper in twips", [2]int{p.PageWTwips, p.PageHTwips}, [2]int{11520, 14400})
	}
	cases = append(cases, paper)
	for _, item := range []struct{ label, direction string }{{"竖排（从右到左）", "tbRl"}, {"文字旋转 270°", "btLr"}} {
		tc := semanticCase("page", "文字方向", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "text direction", m.word.Sections[0].TextDirection, item.direction)
		}
		cases = append(cases, tc)
	}
	direction := semanticCase("page", "文字方向", "文字方向选项…")
	direction.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCombobox, i18n.T("doc.parity.textDirection"))
		click(t, d, a11y.RoleOption, i18n.T("doc.parity.directionVertical"))
	}
	direction.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "text direction", m.word.Sections[0].TextDirection, "tbRl")
	}
	cases = append(cases, direction)
	for _, item := range []struct{ label, mode string }{
		{"连续", "continuous"}, {"每页重新编号", "newPage"}, {"每节重新编号", "newSection"},
		{"取消当前段落行号", ""},
	} {
		tc := semanticCase("page", "行号", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			if item.mode == "" {
				semanticEqual(t, "paragraph suppresses line number", wordSemanticParagraph(t, m).Props.SuppressLineNumbers, true)
			} else {
				line := m.word.Sections[0].LineNumbering
				semanticEqual(t, "restart mode", line.Restart, item.mode)
				semanticEqual(t, "interval", line.CountBy, 1)
			}
		}
		cases = append(cases, tc)
	}
	line := semanticCase("page", "行号", "行号选项…")
	line.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("doc.dropdown.startNumber"), "3")
		semanticType(t, d, i18n.T("doc.dropdown.numberInterval"), "2")
		semanticType(t, d, i18n.T("doc.dropdown.gapCM"), "1.27")
	}
	line.check = func(t *testing.T, m ribbonSemanticModel) {
		numbering := m.word.Sections[0].LineNumbering
		semanticEqual(t, "numbering offset", numbering.Start, 3)
		semanticEqual(t, "numbering cadence", numbering.CountBy, 2)
		semanticEqual(t, "numbering gap", numbering.DistanceTwips, 720)
	}
	cases = append(cases, line)
	for _, tab := range []string{"insert", "page"} {
		for _, entry := range []struct {
			label, breakType string
			section          bool
		}{
			{"分页符", "page", false}, {"分栏符", "column", false}, {"文字环绕分隔符", "textWrapping", false},
			{"分节符 · 下一页", "nextPage", true}, {"分节符 · 连续", "continuous", true},
			{"分节符 · 偶数页", "evenPage", true}, {"分节符 · 奇数页", "oddPage", true}, {"分节符 · 横向", "nextPage", true},
		} {
			tc := semanticCase(tab, "分隔符", entry.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				if entry.section {
					if len(m.word.Sections) != 2 {
						t.Fatalf("sections = %+v", m.word.Sections)
					}
					semanticEqual(t, "new section break", m.word.Sections[1].BreakType, entry.breakType)
					semanticEqual(t, "new section orientation", m.word.Sections[1].Landscape, entry.label == "分节符 · 横向")
					return
				}
				semanticEqual(t, "explicit break", slices.ContainsFunc(wordSemanticParagraph(t, m).Inlines, func(inline docx.Inline) bool {
					run, ok := inline.(*docx.Run)
					if !ok {
						return false
					}
					if entry.breakType == "textWrapping" {
						return strings.Contains(run.Text, "\n") &&
							!slices.Contains(slices.Collect(maps.Values(run.BreakTypes)), "page") &&
							!slices.Contains(slices.Collect(maps.Values(run.BreakTypes)), "column")
					}
					return slices.Contains(slices.Collect(maps.Values(run.BreakTypes)), entry.breakType)
				}), true)
			}
			cases = append(cases, tc)
		}
	}
	return append(cases, wordSemanticPictureCases()...)
}

func wordSemanticFindImage(m ribbonSemanticModel) *docx.Image {
	for _, item := range m.word.Body {
		if p, ok := item.(*docx.Paragraph); ok {
			for _, inline := range p.Inlines {
				if img, ok := inline.(*docx.Image); ok {
					return img
				}
			}
		}
	}
	return nil
}

func wordSemanticPictureCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, entry := range []struct{ label, wrap string }{
		{"嵌入型", "inline"}, {"四周型", "square"}, {"上下型", "topBottom"},
		{"紧密型环绕", "tight"}, {"衬于文字下方", "behind"}, {"浮于文字上方", "front"},
	} {
		for _, tab := range []string{"home", "pictureTools"} {
			tc := semanticCase(tab, entry.label)
			if tab == "home" {
				tc = semanticCase(tab, "排列", "环绕方式", entry.label)
			}
			if tab == "pictureTools" && (entry.wrap == "tight" || entry.wrap == "behind" || entry.wrap == "front") {
				tc = semanticCase(tab, "大小", entry.label)
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				img := wordSemanticFindImage(m)
				if img == nil {
					t.Fatal("image missing")
				}
				semanticEqual(t, "floating", img.Floating, entry.wrap != "inline")
				if entry.wrap != "inline" {
					semanticEqual(t, "wrap mode", img.Wrap, entry.wrap)
				}
			}
			cases = append(cases, tc)
		}
	}
	for i, label := range []string{"左对齐", "居中", "右对齐"} {
		for _, tab := range []string{"home", "pictureTools"} {
			tc := semanticCase(tab, label)
			if tab == "home" {
				tc = semanticCase(tab, "排列", "对齐", label)
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				img := wordSemanticFindImage(m)
				if img == nil {
					t.Fatal("image missing")
				}
				want := (int64(468*12700) - img.WidthEMU) * int64(i) / 2
				semanticEqual(t, "horizontal alignment", img.OffsetXEMU, want)
			}
			cases = append(cases, tc)
		}
	}
	for _, percent := range []int{25, 50, 75, 100} {
		tc := semanticCase("pictureTools", "大小", fmt.Sprintf("%d%% 页面宽度", percent))
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			img := wordSemanticFindImage(m)
			if img == nil {
				t.Fatal("image missing")
			}
			width := int64(468*12700) * int64(percent) / 100
			semanticEqual(t, "image width", img.WidthEMU, width)
			semanticEqual(t, "image aspect", img.HeightEMU, width*3/4)
		}
		cases = append(cases, tc)
	}
	crop := semanticCase("pictureTools", "裁剪")
	crop.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("word.crop.left"), "12.5")
		semanticType(t, d, i18n.T("word.crop.right"), "7")
	}
	crop.check = func(t *testing.T, m ribbonSemanticModel) {
		img := wordSemanticFindImage(m)
		if img == nil {
			t.Fatal("image missing")
		}
		semanticEqual(t, "crop", img.Crop, [4]int{12500, 0, 7000, 0})
	}
	cases = append(cases, crop)
	for _, tc := range []ribbonSemanticCase{semanticCase("pictureTools", "边框"), semanticCase("pictureTools", "删除")} {
		remove := tc.button == "删除"
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			img := wordSemanticFindImage(m)
			if remove {
				semanticEqual(t, "image deleted", img == nil, true)
			} else {
				if img == nil {
					t.Fatal("image missing")
				}
				semanticEqual(t, "border enabled", img.Border, true)
			}
		}
		cases = append(cases, tc)
	}
	replacement := semanticCase("pictureTools", "替换图片")
	replacement.check = func(t *testing.T, m ribbonSemanticModel) {
		img := wordSemanticFindImage(m)
		if img == nil {
			t.Fatal("replacement missing")
		}
		semanticEqual(t, "image bytes", bytes.HasPrefix(m.word.ImageData(img), []byte("\x89PNG")), true)
		semanticEqual(t, "size retained", img.WidthEMU, int64(457200))
	}
	cases = append(cases, replacement)
	link := semanticCase("insert", "超链接")
	link.setup = func(_ *testing.T, s *Shell) {
		s.activeDocument().editor.SetCaret(docview.Pos{Path: []int{0}, Offset: 0}, false)
	}
	link.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("word.insert.textToDisplay"), "Internal anchor")
		semanticType(t, d, i18n.T("word.insert.address"), "#audit-anchor")
	}
	link.check = func(t *testing.T, m ribbonSemanticModel) {
		for _, i := range wordSemanticParagraph(t, m).Inlines {
			if link, ok := i.(*docx.Hyperlink); ok {
				semanticEqual(t, "link target", link.Anchor, "audit-anchor")
				semanticEqual(t, "link text", link.Inlines[0].(*docx.Run).Text, "Internal anchor")
				return
			}
		}
		t.Fatal("hyperlink missing")
	}
	cases = append(cases, link)
	return cases
}
