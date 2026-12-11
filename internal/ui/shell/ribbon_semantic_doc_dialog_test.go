package shell

import (
	"bytes"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
)

func wordSemanticSupplementalDialogs() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, label := range []string{"拼音指南", "带圈字符", "双行合一"} {
		tc := semanticCase("home", "中文版式", label)
		want := "Alpha"
		if label == "带圈字符" {
			want = "甲"
		}
		tc.fill = func(t *testing.T, d *ui.Driver) {
			switch label {
			case "拼音指南":
				semanticType(t, d, i18n.T("m6d.pinyin"), "ā")
			case "带圈字符":
				semanticType(t, d, i18n.T("m6d.baseText"), want)
				click(t, d, a11y.RoleCombobox, i18n.T("m6d.enclosureShape"))
				click(t, d, a11y.RoleOption, i18n.T("ribbon.toolbar.square"))
			case "双行合一":
				click(t, d, a11y.RoleCombobox, i18n.T("m6d.brackets"))
				click(t, d, a11y.RoleOption, i18n.T("m6d.roundBrackets"))
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, item := range wordSemanticParagraph(t, m).Inlines {
				r, ok := item.(*docx.Run)
				if !ok || r.Text != want {
					continue
				}
				switch label {
				case "拼音指南":
					semanticEqual(t, "pinyin guide", r.Ruby, "ā")
				case "带圈字符":
					semanticEqual(t, "enclosure", r.Enclosure, "□")
				case "双行合一":
					semanticEqual(t, "combined text", r.Props.Combine, true)
					semanticEqual(t, "brackets", r.Props.CombineBrackets, "round")
				}
				return
			}
			t.Fatal("formatted text missing at original selection")
		}
		cases = append(cases, tc)
	}
	converted := semanticCase("review", "繁简转换")
	converted.setup = func(_ *testing.T, s *Shell) {
		v := s.activeDocument()
		v.editor.Paste("審閱")
		v.editor.SetCaret(docview.Pos{Path: []int{0}}, false)
		v.editor.SetCaret(docview.Pos{Path: []int{0}, Offset: 2}, true)
	}
	converted.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCombobox, i18n.T("m6d.convertTo"))
		click(t, d, a11y.RoleOption, i18n.T("m6d.simplified"))
	}
	converted.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "simplified selection", strings.HasPrefix(wordSemanticParagraph(t, m).Text(), "审阅"), true)
	}
	cases = append(cases, converted)
	grid := semanticCase("page", "稿纸设置")
	grid.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCombobox, i18n.T("m6d.gridStyle"))
		click(t, d, a11y.RoleOption, i18n.T("ribbon.toolbar.grid"))
		semanticType(t, d, i18n.T("m6d.rowsPerPage"), "25")
		semanticType(t, d, i18n.T("m6d.charactersPerRow"), "30")
	}
	grid.check = func(t *testing.T, m ribbonSemanticModel) {
		s := m.word.Sections[0]
		semanticEqual(t, "grid type", s.Grid.Type, "linesAndChars")
		semanticEqual(t, "line pitch", (s.PageHTwips-s.Margins[0]-s.Margins[2])/s.Grid.LinePitch, 25)
	}
	cases = append(cases, grid)
	for _, button := range []string{"图表库", "更多对象"} {
		for _, label := range []string{"条形码", "二维码"} {
			tc := semanticCase("insert", button, label)
			tc.fill = func(t *testing.T, d *ui.Driver) {
				semanticType(t, d, i18n.T("doc.dropdown.barcodeContent"), "DOC-AUDIT-27")
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				for _, in := range wordSemanticParagraph(t, m).Inlines {
					if img, ok := in.(*docx.Image); ok {
						data := m.word.ImageData(img)
						config, err := png.DecodeConfig(bytes.NewReader(data))
						if err != nil {
							t.Fatal(err)
						}
						if config.Width == 32 && config.Height == 24 {
							continue
						}
						semanticEqual(t, "square QR geometry", config.Width == config.Height, label == "二维码")
						return
					}
				}
				t.Fatal("inserted barcode image missing")
			}
			cases = append(cases, tc)
		}
	}
	chem := semanticCase("insert", "图表库", "化学公式")
	chem.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("word.equation.linearInput"), "O_2") }
	chem.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "chemical expression inserted", slices.ContainsFunc(wordSemanticParagraph(t, m).Inlines, func(i docx.Inline) bool {
			e, ok := i.(*docx.Equation)
			return ok && strings.Contains(e.Linear(), "O")
		}), true)
	}
	cases = append(cases, chem)
	attach := semanticCase("insert", "附件", "添加附件")
	attach.fill = func(*testing.T, *ui.Driver) {}
	attach.confirm = i18n.T("doc.parity.addAttachment")
	attach.cancel = i18n.T("shell.commands.close")
	attach.check = func(t *testing.T, m ribbonSemanticModel) {
		items := m.word.Attachments()
		if len(items) != 1 {
			t.Fatalf("attachments = %+v", items)
		}
		data, err := m.word.AttachmentData(items[0])
		if err != nil {
			t.Fatal(err)
		}
		semanticEqual(t, "attachment file name", items[0].Name, "audit.png")
		semanticEqual(t, "attachment retains PNG", bytes.HasPrefix(data, []byte("\x89PNG")), true)
	}
	cases = append(cases, attach)
	icon := semanticCase("insert", "图标")
	icon.fill = func(*testing.T, *ui.Driver) {}
	icon.confirm = i18n.T("slides.parity.iconStar")
	icon.cancel = i18n.T("shell.commands.close")
	icon.check = func(t *testing.T, m ribbonSemanticModel) {
		for _, in := range wordSemanticParagraph(t, m).Inlines {
			if img, ok := in.(*docx.Image); ok {
				cfg, err := png.DecodeConfig(bytes.NewReader(m.word.ImageData(img)))
				if err != nil {
					t.Fatal(err)
				}
				if cfg.Width == 160 && cfg.Height == 160 {
					return
				}
			}
		}
		t.Fatal("requested icon missing")
	}
	return append(cases, icon)
}
