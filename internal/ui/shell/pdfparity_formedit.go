package shell

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfFormEditor struct {
	open                      bool
	mode, label, fieldType    string
	font, size, textColor     string
	background, border, width string
	area                      engine.Rect
	page                      int
	err                       string
}

func (v *pdfDocument) pdfFieldEditor() *pdfFormEditor {
	d := &v.formEditor
	if d.font == "" {
		d.font, d.size, d.textColor = "Helvetica", "12", "#20242b"
		d.background, d.border, d.width = "#f6f8fb", "#9aa9bd", "1"
	}
	return d
}

func (s *Shell) registerPDFFormEditing(add func(command.Command)) {
	add(command.Command{ID: "pd:form-add", Label: i18n.T("pdf.parity.addField"), Enabled: s.pdfEditable,
		Run: func(string) {
			v := s.activePDF()
			v.advanced.editing = false
			s.setPDFTool(v, "addField")
		}, Checked: func() bool { return s.pdfEditable() && pdfTool(s.activePDF()) == "addField" }})
	for _, action := range []struct{ mode, label string }{
		{"font", "ribbon.toolbar.font"},
		{"color", "ribbon.toolbar.fontColor"},
		{"border", "ribbon.toolbar.border"},
	} {
		add(command.Command{ID: "pd:form-style:" + action.mode, Label: i18n.T(action.label), Enabled: s.pdfEditable,
			Run: func(string) {
				d := s.activePDF().pdfFieldEditor()
				d.mode, d.open = action.mode, true
			}})
	}
}

func (s *Shell) finishPDFFieldSelection(v *pdfDocument, g *pdfGesture) bool {
	if g.tool != "addField" {
		return false
	}
	area := pdfRect(g.start, g.end)
	if g.start == g.end {
		area.Max = engine.Point{X: area.Min.X + 160, Y: area.Min.Y + 24}
	}
	w, h := v.Sizes[g.page][0], v.Sizes[g.page][1]
	area.Min.X, area.Min.Y = max(0, area.Min.X), max(0, area.Min.Y)
	area.Max.X, area.Max.Y = min(w, area.Max.X), min(h, area.Max.Y)
	if area.Max.X-area.Min.X < 12 || area.Max.Y-area.Min.Y < 12 {
		return true
	}
	d := v.pdfFieldEditor()
	d.open, d.mode, d.label, d.fieldType = true, "add", "", "text"
	d.err = ""
	d.page, d.area = g.page, area
	return true
}

func (s *Shell) drawPDFFormEditor(c *ui.Context, v *pdfDocument) {
	d := &v.formEditor
	if !d.open {
		return
	}
	title := i18n.T(map[string]string{"add": "pdf.parity.addField", "font": "ribbon.toolbar.font",
		"color": "ribbon.toolbar.fontColor", "border": "ribbon.toolbar.border"}[d.mode])
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 435, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if d.mode == "add" {
					name := i18n.T("pdf.parity.fieldName")
					ui.Input(c, &d.label).A11yLabel(name).Placeholder(name)
					ui.RadioGroup(c, &d.fieldType, []ui.Option{
						{Label: i18n.T("addons.textField"), Value: "text"},
						{Label: i18n.T("addons.multiline"), Value: "multiline"},
						{Label: i18n.T("addons.checkbox"), Value: "checkbox"},
					})
				}
				if d.mode == "font" || d.mode == "add" && d.fieldType != "checkbox" {
					s.drawPDFFormChoice(c, "field-font", i18n.T("ribbon.toolbar.font"), &d.font, []string{"Helvetica", "Times-Roman", "Courier"}, false)
					s.drawPDFFormChoice(c, "field-size", i18n.T("ribbon.toolbar.fontSize"), &d.size, []string{"9", "10", "12", "14", "16", "18"}, false)
				}
				if d.mode == "color" || d.mode == "add" && d.fieldType != "checkbox" {
					s.drawPDFFieldColor(c, i18n.T("ribbon.toolbar.fontColor"), &d.textColor)
				}
				if d.mode == "border" || d.mode == "add" {
					s.drawPDFFieldColor(c, i18n.T("pdf.parity.fieldBackground"), &d.background)
					if d.fieldType != "checkbox" || d.mode == "border" {
						s.drawPDFFieldColor(c, i18n.T("pdf.parity.fieldBorderColor"), &d.border)
						s.drawPDFFormChoice(c, "field-width", i18n.T("pdf.parity.fieldBorderWidth"), &d.width, []string{"0", "1", "2", "3"}, false)
					}
				}
				if d.err != "" {
					ui.Paragraph(c, d.err).Size(12).Color(s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			if d.mode != "add" {
				return true
			}
			name := strings.TrimSpace(d.label)
			if name == "" {
				return false
			}
			size, _ := strconv.ParseFloat(d.size, 64)
			width, _ := strconv.Atoi(d.width)
			kind := map[string]ops.FormFieldType{"text": ops.FormText, "multiline": ops.FormMultiline, "checkbox": ops.FormCheckbox}[d.fieldType]
			var id [12]byte
			_, _ = rand.Read(id[:])
			field := ops.FormField{ID: "field_" + hex.EncodeToString(id[:]), Label: name, Type: kind,
				Style: &ops.FormFieldStyle{Font: d.font, FontSize: size, TextColor: d.textColor, Background: d.background, BorderColor: d.border, BorderWidth: width}}
			area := d.area
			if kind == ops.FormCheckbox {
				side := min(area.Max.X-area.Min.X, area.Max.Y-area.Min.Y)
				area.Max.X, area.Max.Y = area.Min.X+side, area.Min.Y+side
			}
			err := v.Session.AddPDFFormField(d.page, area, field)
			if err != nil {
				d.err = err.Error()
				return false
			}
			s.applyPDFPageOp(v, nil)
			s.setPDFTool(v, "select")
			return true
		}}, &d.open)
}

func (s *Shell) drawPDFFieldColor(c *ui.Context, title string, value *string) {
	s.pdfFormRow(c, title, func() {
		ui.Select(c, value, []ui.Option{
			{Label: i18n.T("pdf.right.black"), Value: "#20242b"},
			{Label: i18n.T("word.appearance.white"), Value: "#ffffff"},
			{Label: i18n.T("word.appearance.lightGray"), Value: "#9aa9bd"},
			{Label: i18n.T("word.appearance.lightBlue"), Value: "#f6f8fb"},
			{Label: i18n.T("word.appearance.lightYellow"), Value: "#fff7d8"},
		}).A11yLabel(title).Layout(layout.Grow(1))
	})
}
