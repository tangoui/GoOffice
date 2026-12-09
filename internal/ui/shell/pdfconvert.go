package shell

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	convert "gooffice/internal/core/convert/pdf"
	"gooffice/internal/core/pdf/engine"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/widget"
)

type pdfConvertView struct {
	open, finished, busy                bool
	format                              convert.Format
	title, rangeMode, pageRange         string
	mode, imageFormat, dpi, destination string
	recognize, overlay, longImage       bool
	progress                            string
	output                              string
	cancel                              context.CancelFunc
}

var pdfConversionFormats = map[convert.Format][2]string{
	convert.Word: {"Word", "docx"}, convert.Excel: {"Excel", "xlsx"},
	convert.PowerPoint: {"PPT", "pptx"}, convert.Images: {"图片", "png"}, convert.Text: {"纯文本", "txt"},
}

func (s *Shell) registerPDFConversions(add func(command.Command)) {
	for kind, title := range pdfConversionFormats {
		add(command.Command{ID: "pd:conv:" + string(kind), Label: "PDF 转 " + title[0],
			Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
				s.openPDFConversion(s.activePDF(), kind, false)
			}})
	}
}

func (s *Shell) openPDFConversion(v *pdfDocument, format convert.Format, long bool) {
	info := pdfConversionFormats[format]
	doc := s.ws.Active()
	name := strings.TrimSuffix(doc.Title, filepath.Ext(doc.Title)) + "." + info[1]
	if v.conversion.busy {
		return
	}
	v.conversion = pdfConvertView{open: true, format: format, title: "PDF 转 " + info[0],
		rangeMode: "全部页面", imageFormat: "PNG", dpi: "150", longImage: long, recognize: true,
		destination: filepath.Join(filepath.Dir(doc.Path), name)}
	switch format {
	case convert.Word:
		v.conversion.mode = "保留版式（适合打印）"
	case convert.Excel:
		v.conversion.mode = "只转换表格"
	}
}

func (s *Shell) openPDFConversionMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil {
		return false
	}
	var items []widget.MenuItem
	switch title {
	case "转图片":
		items = []widget.MenuItem{
			{Label: "每页一张图片", Icon: "image", Run: func() { s.openPDFConversion(v, convert.Images, false) }},
			{Label: "长图（所有页拼接）", Run: func() { s.openPDFConversion(v, convert.Images, true) }},
		}
	case "更多转换":
		items = []widget.MenuItem{
			{Label: "转纯文本", Run: func() { s.openPDFConversion(v, convert.Text, false) }},
			{Label: "转 Markdown（给 AI）", Icon: "ai", Run: s.openAI},
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) drawPDFConversion(c *ui.Context, v *pdfDocument) {
	d := &v.conversion
	if !d.open && !d.finished {
		return
	}
	ui.ConfigProvider(c).PrimaryColor(s.palette().PDF).Body(func() {
		widget.Dialog(c, &widget.DialogSpec{Title: d.title, Width: 460, Centered: true, OK: "开始转换",
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					if d.busy {
						s.pdfDialogNote(c, d.progress)
						if ui.Button(c, "取消转换").Clicked() {
							d.cancel()
						}
						return
					}
					s.pdfFormRow(c, "页面范围", func() {
						ui.Select(c, &d.rangeMode, ui.Opts("全部页面", "当前页", "自定义")).Layout(layout.Grow(1))
					})
					if d.rangeMode == "自定义" {
						s.pdfFormRow(c, "", func() {
							ui.Input(c, &d.pageRange).A11yLabel("自定义页面范围").Placeholder("例如 1-2").Layout(layout.Grow(1))
						})
					}
					switch d.format {
					case convert.Word:
						s.pdfFormRow(c, "转换方式", func() {
							ui.Select(c, &d.mode, ui.Opts("保留版式（适合打印）", "流式文本（方便继续编辑）")).Layout(layout.Grow(1))
						})
					case convert.Excel:
						s.pdfFormRow(c, "表格识别", func() {
							ui.Select(c, &d.mode, ui.Opts("只转换表格", "整页内容，每页一个工作表")).Layout(layout.Grow(1))
						})
					case convert.PowerPoint:
						ui.Checkbox(c, "叠加可编辑文字", &d.overlay)
					case convert.Images:
						s.pdfFormRow(c, "格式", func() { ui.Select(c, &d.imageFormat, ui.Opts("PNG", "JPG", "TIFF")).Layout(layout.Grow(1)) })
						s.pdfFormRow(c, "清晰度", func() {
							ui.Select(c, &d.dpi, []ui.Option{{Label: "标准（150 dpi）", Value: "150"}, {Label: "高清（300 dpi）", Value: "300"}, {Label: "超清（600 dpi）", Value: "600"}}).Layout(layout.Grow(1))
						})
					}
					ui.Checkbox(c, "扫描页自动识别文字（OCR）", &d.recognize)
					s.pdfFormRow(c, "保存到", func() {
						ui.Input(c, &d.destination).A11yLabel("保存到").Layout(layout.Grow(1))
						if s.pdf.output != nil && ui.Button(c, "浏览…").Clicked() {
							path, err := s.pdf.output(d.title, filepath.Base(d.destination), false)
							if err == nil && path != "" {
								d.destination = path
							}
						}
					})
				}, layout.Pad(16), layout.Gap(9))
			}, OnOK: func() bool {
				if !d.busy {
					s.startPDFConversion(v)
				}
				return false
			}}, &d.open)
		widget.Dialog(c, &widget.DialogSpec{Title: "转换完成", Width: 400, Centered: true, OK: "打开",
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					s.pdfDialogNote(c, fmt.Sprintf("“%s”已保存。现在打开吗？", filepath.Base(d.output)))
				}, layout.Pad(16))
			},
			OnOK: func() bool { s.OpenPaths([]string{d.output}); return true }}, &d.finished)
	})
}

func (s *Shell) startPDFConversion(v *pdfDocument) {
	d := &v.conversion
	var pages []int
	switch d.rangeMode {
	case "当前页":
		pages = []int{v.Current}
	case "自定义":
		for _, page := range parsePDFRange(d.pageRange, len(v.Sizes)) {
			pages = append(pages, page-1)
		}
		if len(pages) == 0 {
			widget.Toast("页面范围不对")
			return
		}
	}
	path := strings.TrimSpace(d.destination)
	if path == "" {
		widget.Toast("请选择保存位置")
		return
	}
	format := strings.ToLower(d.imageFormat)
	ext := pdfConversionFormats[d.format][1]
	if d.format == convert.Images {
		ext = format
	}
	if !strings.EqualFold(filepath.Ext(path), "."+ext) {
		path = strings.TrimSuffix(path, filepath.Ext(path)) + "." + ext
	}
	if samePDFPath(path, s.ws.Active().Path) || s.ws.FindPath(path) != nil {
		widget.Toast("请选择其他保存位置")
		return
	}
	dpi, _ := strconv.Atoi(d.dpi)
	opt := convert.Options{Kind: d.format, Pages: pages, DPI: dpi, ImageFormat: format,
		Flowing: d.mode == "流式文本（方便继续编辑）", WholePage: d.mode == "整页内容，每页一个工作表", Overlay: d.overlay, LongImage: d.longImage}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel, d.busy, d.progress = cancel, true, "正在转换…"
	post := s.pdf.post
	if post == nil {
		post = func(f func()) { f() }
	}
	update := func(message string) { post(func() { d.progress = message }) }
	opt.Progress = func(i, total int) { update(fmt.Sprintf("正在转换第 %d / %d 页…", i, total)) }
	recognize := d.recognize
	var source engine.Doc
	if err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		source, err = engine.CopyDocument(ctx, doc)
		return err
	}); err != nil {
		cancel()
		d.busy, d.cancel = false, nil
		widget.Toast(err.Error())
		return
	}
	work := func() {
		defer cancel()
		defer source.Close()
		var files []string
		err := func(doc engine.Doc) error {
			if recognize && opt.Kind != convert.Images {
				recognized, err := s.scanPDFForConversion(ctx, doc, pages, update)
				if err != nil {
					return err
				}
				if recognized != nil {
					defer recognized.Close()
					doc = recognized
				}
			}
			var err error
			files, err = convert.Convert(ctx, doc, path, opt)
			return err
		}(source)
		post(func() {
			d.busy, d.cancel = false, nil
			if v.closed {
				return
			}
			if err != nil {
				widget.Toast(err.Error())
				return
			}
			d.open = false
			if len(files) > 0 && (opt.Kind == convert.Word || opt.Kind == convert.Excel || opt.Kind == convert.PowerPoint) {
				d.output, d.finished = files[0], true
			}
			widget.Toast("转换完成")
		})
	}
	if s.pdf.post == nil {
		work()
	} else {
		go work()
	}
}
