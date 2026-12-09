package shell

import (
	"context"
	"image/color"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/pdf/engine"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/widget"
)

type pdfAppearance struct {
	cropOpen, cropAll, watermarkOpen          bool
	cropPage                                  int
	crop                                      engine.Rect
	watermark, watermarkColor, watermarkRange string
	watermarkLayout                           string
}

func (s *Shell) registerPDFAppearance(add func(command.Command)) {
	add(command.Command{ID: "pd:crop", Label: "裁剪", Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		s.setPDFTool(s.activePDF(), "crop")
	}})
}

func (s *Shell) openPDFAppearanceMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil {
		return false
	}
	var items []widget.MenuItem
	switch title {
	case "水印":
		for _, item := range [][2]string{{"内部资料", "内部资料 请勿外传"}, {"机密", "机密"}, {"草稿", "草稿"}} {
			items = append(items, widget.MenuItem{Label: item[0], Run: func() {
				s.setPDFWatermark(v, engine.Watermark{Text: item[1], Color: [3]uint8{229, 72, 77}, Diagonal: true})
			}})
		}
		items = append(items, widget.MenuItem{Separator: true}, widget.MenuItem{Label: "自定义水印…", Icon: "water", Run: func() {
			d := &v.appearance
			if d.watermark == "" {
				d.watermark, d.watermarkColor, d.watermarkRange, d.watermarkLayout = "内部资料 请勿外传", "浅红", "整篇文档", "倾斜"
			}
			d.watermarkOpen = true
		}}, widget.MenuItem{Label: "删除水印", Icon: "trash", Run: func() {
			s.setPDFWatermark(v, engine.Watermark{})
		}})
	case "背景":
		for _, entry := range []struct {
			label string
			rgb   [3]uint8
		}{
			{"无背景", [3]uint8{255, 255, 255}}, {"浅红", [3]uint8{255, 239, 240}},
			{"浅黄", [3]uint8{255, 247, 224}}, {"浅蓝", [3]uint8{234, 245, 252}},
		} {
			col := color.NRGBA{R: entry.rgb[0], G: entry.rgb[1], B: entry.rgb[2], A: 255}
			items = append(items, widget.MenuItem{Label: entry.label, Swatch: &col, Run: func() {
				s.runPDFRewrite(v, "背景已更新", false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
					return engine.SetPDFBackground(ctx, doc, entry.rgb)
				})
			}})
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) setPDFWatermark(v *pdfDocument, options engine.Watermark) bool {
	return s.runPDFRewrite(v, "水印已更新", false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
		return engine.SetPDFWatermark(ctx, doc, options)
	})
}

func (s *Shell) drawPDFAppearanceDialogs(c *ui.Context, v *pdfDocument) {
	d := &v.appearance
	ui.ConfigProvider(c).PrimaryColor(s.palette().PDF).Body(func() {
		widget.Dialog(c, &widget.DialogSpec{Title: "裁剪页面", Width: 400, Centered: true, OK: "裁剪",
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() { ui.Checkbox(c, "应用到全部页面", &d.cropAll) }, layout.Pad(16))
			},
			OnOK: func() bool {
				pages := []int{d.cropPage}
				if d.cropAll {
					for i := range v.Sizes {
						if i != d.cropPage {
							pages = append(pages, i)
						}
					}
				}
				if !s.runPDFRewrite(v, "页面已裁剪", false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
					return engine.CropPDFPages(ctx, doc, pages, d.crop)
				}) {
					return false
				}
				s.setPDFTool(v, "select")
				return true
			}}, &d.cropOpen)
		widget.Dialog(c, &widget.DialogSpec{Title: "自定义水印", Width: 420, Centered: true,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					s.pdfFormRow(c, "文字", func() { ui.Input(c, &d.watermark).A11yLabel("文字").Layout(layout.Grow(1)) })
					s.pdfFormRow(c, "颜色", func() { ui.Select(c, &d.watermarkColor, ui.Opts("浅红", "浅灰", "浅蓝")).Layout(layout.Grow(1)) })
					s.pdfFormRow(c, "版式", func() { ui.RadioGroup(c, &d.watermarkLayout, ui.Opts("倾斜", "水平")) })
					s.pdfFormRow(c, "应用于", func() { ui.Select(c, &d.watermarkRange, ui.Opts("整篇文档", "当前页")).Layout(layout.Grow(1)) })
				}, layout.Pad(16), layout.Gap(10))
			}, OnOK: func() bool {
				opt := engine.Watermark{Text: d.watermark, Diagonal: d.watermarkLayout == "倾斜"}
				opt.Color = map[string][3]uint8{"浅红": {229, 72, 77}, "浅灰": {31, 35, 40}, "浅蓝": {43, 108, 240}}[d.watermarkColor]
				if d.watermarkRange == "当前页" {
					opt.Pages = []int{v.Current}
				}
				return s.setPDFWatermark(v, opt)
			}}, &d.watermarkOpen)
	})
}
