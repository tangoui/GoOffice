package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/widget"
)

type xlsValidationDialog struct {
	open   bool
	name   string
	region sheet.Range
	rule   sheet.ValidationRule
	list   string
}

func (x *xlsDocument) openXLSValidation() error {
	ws, v := x.current()
	rule, found, err := x.book.ValidationAt(ws.Name(), v.Active())
	if err != nil {
		return err
	}
	if !found {
		rule = sheet.ValidationRule{Type: "none", Operator: "between", AllowBlank: true}
	}
	if rule.Operator == "" {
		rule.Operator = "between"
	}
	x.advanced.validation = xlsValidationDialog{true, ws.Name(), v.Primary(), rule, strings.Join(rule.Choices, ", ")}
	return nil
}

func (s *Shell) drawXLSValidation(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.validation
	if !d.open {
		return
	}
	r := &d.rule
	xlsAdvancedModal(c, &d.open, "数据验证", 460, func() {
		ui.Column(c, func() {
			label(c, xlsAdvancedRange(d.region), 12, s.palette().Ink3)
			s.xlsAdvancedField(c, "允许", &r.Type, xlsOptions(
				[]string{"任何值", "整数", "小数", "序列", "日期", "时间", "文本长度"},
				[]string{"none", "whole", "decimal", "list", "date", "time", "textLength"},
			))
			switch r.Type {
			case "none", "":
			case "list":
				s.xlsAdvancedField(c, "列表值", &d.list, nil)
				s.xlsAdvancedField(c, "源区域", &r.First, nil)
			default:
				s.xlsAdvancedField(c, "比较条件", &r.Operator, xlsOptions(
					[]string{"介于", "不介于", "等于", "不等于", "大于", "大于或等于", "小于", "小于或等于"},
					[]string{"between", "notBetween", "equal", "notEqual", "greaterThan", "greaterThanOrEqual", "lessThan", "lessThanOrEqual"},
				))
				first := "值"
				if r.Operator == "between" || r.Operator == "notBetween" {
					first = "最小值"
				}
				s.xlsAdvancedField(c, first, &r.First, nil)
				if first == "最小值" {
					s.xlsAdvancedField(c, "最大值", &r.Second, nil)
				}
			}
			if r.Type != "none" {
				ui.Checkbox(c, "忽略空值", &r.AllowBlank)
			}
		}, layout.Pad(16), layout.Gap(9))
	}, x.applyXLSValidation)
}

func (x *xlsDocument) applyXLSValidation() error {
	d := &x.advanced.validation
	op := sheet.SetValidation{Sheet: d.name, Range: d.region}
	if d.rule.Type != "none" && d.rule.Type != "" {
		r := d.rule
		r.Choices = nil
		if r.Type == "list" && strings.TrimSpace(d.list) != "" {
			for _, item := range strings.Split(strings.ReplaceAll(d.list, "，", ","), ",") {
				r.Choices = append(r.Choices, strings.TrimSpace(item))
			}
		}
		op.Rule = &r
	}
	return x.mutate(op)
}

func (x *xlsDocument) xlsValidationChoicesMenu(items []widget.MenuItem) []widget.MenuItem {
	ws, v := x.current()
	name, at := ws.Name(), v.Active()
	choices, _ := x.book.ValidationChoices(name, at)
	if len(choices) == 0 {
		return items
	}
	entry := widget.MenuItem{Label: "从验证列表选择", Icon: "valid", Sub: func() []widget.MenuItem {
		var options []widget.MenuItem
		seen := make(map[string]bool)
		for _, choice := range choices {
			if seen[choice] {
				continue
			}
			seen[choice] = true
			label := choice
			if label == "" {
				label = "（空白）"
			}
			options = append(options, widget.MenuItem{Label: label, Run: func() {
				xlsToast(x.setCellInput(name, at, choice))
			}})
		}
		return options
	}}
	return append([]widget.MenuItem{entry, {Separator: true}}, items...)
}
