package shell

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/pdf/engine"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/widget"
)

type pdfAdvanced struct {
	headerOpen, privacyOpen, verifyOpen, editing, editOpen bool
	header                                                 engine.HeaderFooter
	headerStart                                            string
	privacy                                                engine.PrivacyOptions
	signatures                                             []*model.SignatureValidationResult
	verifyErr                                              string
	edit                                                   engine.TextEdit
	editSize, editColor                                    string
	editPage                                               int
	editPoint                                              engine.Point
}

var pdfNumberFormats = []ui.Option{
	{Label: "不加页码"}, {Value: "{n}", Label: "1, 2, 3"}, {Value: "第 {n} 页", Label: "第 1 页"},
	{Value: "第 {n} 页 共 {N} 页", Label: "第 1 页 共 3 页"}, {Value: "{n} / {N}", Label: "1 / 3"},
}

func (s *Shell) registerPDFAdvanced(add func(command.Command)) {
	enabled := func() bool { return s.activePDF() != nil }
	add(command.Command{ID: "pd:et", Label: "编辑文字", Enabled: enabled,
		Run: func(string) {
			v := s.activePDF()
			s.setPDFTool(v, "select")
			v.advanced.editing = !v.advanced.editing
		}, Checked: func() bool { return enabled() && s.activePDF().advanced.editing }})
	add(command.Command{ID: "pd:hf", Label: "页眉页脚", Enabled: enabled, Run: func(string) {
		s.openPDFHeaderFooter(s.activePDF(), false)
	}})
	add(command.Command{ID: "pd:hf:num", Label: "页码", Enabled: enabled, Run: func(string) {
		s.openPDFHeaderFooter(s.activePDF(), true)
	}})
	add(command.Command{ID: "pd:priv", Label: "清除隐私", Enabled: enabled, Run: func(string) {
		d := &s.activePDF().advanced
		d.privacy = engine.PrivacyOptions{Metadata: true, Hidden: true, Attachments: true, Actions: true}
		d.privacyOpen = true
	}})
	add(command.Command{ID: "pd:verify", Label: "验证签名", Enabled: enabled, Run: func(string) {
		v := s.activePDF()
		d := &v.advanced
		d.verifyErr = ""
		err := v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			d.signatures, err = engine.VerifySignatures(context.Background(), doc, nil)
			return err
		})
		if err != nil {
			d.verifyErr = err.Error()
		}
		d.verifyOpen = true
	}})
}

func (s *Shell) openPDFHeaderFooter(v *pdfDocument, number bool) {
	d := &v.advanced
	if d.headerStart == "" {
		d.headerStart = "1"
	}
	if number && d.header.Number == "" {
		d.header.Number = "第 {n} 页 共 {N} 页"
	}
	d.headerOpen = true
}

func (s *Shell) openPDFAdvancedMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil || title != "页眉页脚" {
		return false
	}
	widget.OpenMenu(c, title, []widget.MenuItem{
		{Label: "页眉页脚…", Icon: "header", Run: func() { s.openPDFHeaderFooter(v, false) }},
		{Label: "删除页眉页脚", Icon: "trash", Run: func() {
			if s.runPDFRewrite(v, "页眉页脚已删除", false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.WriteHeaderFooter(ctx, doc, engine.HeaderFooter{})
			}) {
				v.advanced.header = engine.HeaderFooter{}
				v.advanced.headerStart = "1"
			}
		}},
	}, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) drawPDFAdvanced(c *ui.Context, v *pdfDocument) {
	d := &v.advanced
	if !d.headerOpen && !d.privacyOpen && !d.verifyOpen && !d.editOpen {
		return
	}
	ui.ConfigProvider(c).PrimaryColor(s.palette().PDF).Body(func() {
		s.drawPDFHeaderFooterDialog(c, v)
		s.drawPDFPrivacyDialog(c, v)
		s.drawPDFSignatureVerification(c, v)
		s.drawPDFOriginalTextDialog(c, v)
	})
}

func (s *Shell) pdfFormRow(c *ui.Context, title string, control func()) {
	ui.Row(c, func() {
		label(c, title, 13, s.palette().Ink2).Layout(layout.W(94))
		control()
	}, layout.Middle())
}

func (s *Shell) drawPDFHeaderFooterDialog(c *ui.Context, v *pdfDocument) {
	d, p := &v.advanced, s.palette()
	widget.Dialog(c, &widget.DialogSpec{Title: "页眉页脚", Width: 460, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				s.pdfFormRow(c, "页眉文字", func() {
					ui.Input(c, &d.header.Header).A11yLabel("页眉文字").Placeholder("例如：2026 年度预算报告").Layout(layout.Grow(1), layout.H(30))
				})
				s.pdfFormRow(c, "页脚文字", func() {
					ui.Input(c, &d.header.Footer).A11yLabel("页脚文字").Placeholder("例如：内部资料").Layout(layout.Grow(1), layout.H(30))
				})
				ui.Row(c, func() {
					label(c, "页码", 12, p.Ink3)
					ui.Div(c, layout.H(1), layout.Grow(1)).Bg(p.Line)
				}, layout.Middle(), layout.Gap(8), layout.Margin(geom.Insets{Top: 4}))
				s.pdfFormRow(c, "格式", func() { ui.Select(c, &d.header.Number, pdfNumberFormats).Layout(layout.Grow(1), layout.H(30)) })
				s.pdfFormRow(c, "起始页码", func() { ui.Input(c, &d.headerStart).A11yLabel("起始页码").Layout(layout.Size(84, 30)) })
				s.pdfDialogNote(c, "页码加在页脚右侧，不会覆盖原文件里已有的页码。")
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: func() bool {
			start, err := strconv.Atoi(strings.TrimSpace(d.headerStart))
			if err != nil || start < 0 {
				widget.Toast("请输入有效的起始页码")
				return false
			}
			d.header.Start = start
			return s.runPDFRewrite(v, "页眉页脚已更新", false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.WriteHeaderFooter(ctx, doc, d.header)
			})
		}}, &d.headerOpen)
}

func (s *Shell) drawPDFPrivacyDialog(c *ui.Context, v *pdfDocument) {
	d := &v.advanced
	widget.Dialog(c, &widget.DialogSpec{Title: "清除隐私信息", Width: 440, Centered: true, OK: "清除",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				s.pdfDialogNote(c, "分享文件前，清除可能泄露的隐藏信息。")
				ui.Div(c, layout.H(8))
				ui.Checkbox(c, "文档属性（作者、创建工具、修改时间）", &d.privacy.Metadata)
				ui.Checkbox(c, "批注和评论", &d.privacy.Annotations)
				ui.Checkbox(c, "隐藏的文字和图层", &d.privacy.Hidden)
				ui.Checkbox(c, "附件", &d.privacy.Attachments)
				ui.Checkbox(c, "脚本和表单动作", &d.privacy.Actions)
				ui.Checkbox(c, "指向外部网页的链接", &d.privacy.ExternalLinks)
			}, layout.Pad(16))
		}, OnOK: func() bool {
			return s.runPDFRewrite(v, "已清除隐藏信息", true, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.CleanPrivacy(ctx, doc, d.privacy)
			})
		}}, &d.privacyOpen)
}

func (s *Shell) drawPDFSignatureVerification(c *ui.Context, v *pdfDocument) {
	d, p := &v.advanced, s.palette()
	widget.Dialog(c, &widget.DialogSpec{Title: "签名面板", Width: 440, Centered: true, OK: "关闭", NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				switch {
				case d.verifyErr != "":
					ui.Text(c, "验证签名失败："+d.verifyErr).Size(13).Color(p.Err)
				case len(d.signatures) == 0:
					s.pdfDialogNote(c, "这个文件还没有数字签名。")
				default:
					s.drawPDFSignatureEvidence(c, d.signatures)
				}
			}, layout.Pad(16), layout.Gap(8))
		}}, &d.verifyOpen)
}

func (s *Shell) drawPDFSignatureEvidence(c *ui.Context, signatures []*model.SignatureValidationResult) {
	p := s.palette()
	allValid := true
	for _, sig := range signatures {
		allValid = allValid && sig.Status == model.SignatureStatusValid && sig.DocModified == model.False
	}
	ui.Row(c, func() {
		icon, tone, title := "check", p.OK, fmt.Sprintf("%d 个签名，全部有效", len(signatures))
		if !allValid {
			icon, tone, title = "info", p.Warn, fmt.Sprintf("%d 个签名，包含异常", len(signatures))
		}
		ui.Row(c, func() { s.symbol(c, icon, 18, tone) }, layout.Size(36, 36), layout.Center(), layout.Middle()).Bg(p.Panel2).Radius(18)
		ui.Column(c, func() {
			label(c, title, 14, p.Ink).Strong()
			for _, sig := range signatures {
				if sig.DocModified == model.True {
					ui.Text(c, "签名后文档已被修改。").Size(12).Color(p.Warn)
				} else if sig.DocModified == model.False {
					ui.Text(c, "签名后文档没有被修改。").Size(12).Color(p.Ink3)
				}
				for _, signer := range sig.Details.Signers {
					if signer != nil && signer.Certificate != nil {
						ui.Text(c, "签名人："+signer.Certificate.Subject).Size(12).Color(p.Ink3)
					}
				}
				if when := sig.SigningTime(); when != "" {
					ui.Text(c, "签名时间："+when).Size(12).Color(p.Ink3)
				}
				if sig.Reason != 0 {
					ui.Text(c, sig.Reason.String()).Size(12).Color(p.Warn)
				}
			}
		}, layout.Grow(1), layout.MinW(0), layout.Gap(4))
	}, layout.Gap(12))
}

func (s *Shell) runPDFRewrite(v *pdfDocument, success string, erase bool, rewrite func(context.Context, engine.Doc) ([]byte, error)) bool {
	if err := v.Session.Rewrite(context.Background(), erase, rewrite); err != nil {
		widget.Toast(err.Error())
		return false
	}
	s.applyPDFPageOp(v, nil)
	widget.Toast(success)
	return true
}

func (s *Shell) pdfDialogNote(c *ui.Context, value string) {
	p := s.palette()
	ui.Column(c, func() { ui.Text(c, value).Size(12).Color(p.Ink2) }, layout.Pad(10)).Bg(p.Panel2).Radius(6)
}

func (s *Shell) drawPDFOriginalTextBar(c *ui.Context, v *pdfDocument) {
	p := s.palette()
	ui.Row(c, func() {
		ui.Row(c, func() {
			label(c, "编辑文字：点任意段落直接修改，字体会尽量匹配原文", 12, p.Panel)
			if ui.Button(c, "完成").Clicked() {
				v.advanced.editing = false
				c.Invalidate()
			}
		}, layout.PadVH(3, 8), layout.Gap(8), layout.Middle()).Bg(p.Ink).Radius(6)
	}, layout.H(39), layout.Middle(), layout.Center()).Bg(p.Desk)
}

func (s *Shell) openPDFOriginalText(v *pdfDocument, page int, point engine.Point) {
	d := &v.advanced
	if d.editOpen {
		return
	}
	if err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		d.edit, err = engine.OriginalTextAt(context.Background(), doc, page, point)
		return err
	}); err != nil {
		return
	}
	d.editPage, d.editPoint = page, point
	d.editSize = strconv.FormatFloat(d.edit.FontSize, 'f', -1, 64)
	d.editColor = fmt.Sprintf("#%02X%02X%02X", d.edit.Color[0], d.edit.Color[1], d.edit.Color[2])
	d.editOpen = true
}

func (s *Shell) drawPDFOriginalTextDialog(c *ui.Context, v *pdfDocument) {
	d := &v.advanced
	widget.Dialog(c, &widget.DialogSpec{Title: "编辑文字", Width: 460, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.TextArea(c, &d.edit.Text).A11yLabel("原文").Rows(4)
				s.pdfFormRow(c, "字号", func() { ui.Input(c, &d.editSize).A11yLabel("字号").Layout(layout.W(84)) })
				s.pdfFormRow(c, "颜色", func() { ui.Input(c, &d.editColor).A11yLabel("颜色").Placeholder("#000000").Layout(layout.W(120)) })
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: func() bool {
			size, err := strconv.ParseFloat(d.editSize, 64)
			value := strings.TrimPrefix(strings.TrimSpace(d.editColor), "#")
			color, colorErr := strconv.ParseUint(value, 16, 24)
			if err != nil || size <= 0 || colorErr != nil || len(value) != 6 {
				widget.Toast("请输入有效的字号和颜色")
				return false
			}
			d.edit.FontSize, d.edit.Color = size, [3]uint8{uint8(color >> 16), uint8(color >> 8), uint8(color)}
			var fallback bool
			ok := s.runPDFRewrite(v, "文字已更新", false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				var data []byte
				var err error
				data, fallback, err = engine.EditOriginalText(ctx, doc, d.editPage, d.editPoint, d.edit)
				return data, err
			})
			if ok && fallback {
				widget.Toast("原字体缺少所需字形，已嵌入回退字体")
			}
			return ok
		}}, &d.editOpen)
}
