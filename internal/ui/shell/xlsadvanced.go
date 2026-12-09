package shell

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/sheet"
)

type xlsAdvanced struct {
	pivot      xlsPivotDialog
	validation xlsValidationDialog
	names      xlsNameEditor
}

func (x *xlsDocument) runXLSAdvanced(action string) (bool, error) {
	switch action {
	case "x:pivot":
		return true, x.openXLSPivot()
	case "x:validation":
		return true, x.openXLSValidation()
	}
	return false, nil
}

func (s *Shell) drawXLSAdvanced(c *ui.Context, x *xlsDocument) {
	s.drawXLSPivot(c, x)
	s.drawXLSValidation(c, x)
	s.drawXLSAdvancedNames(c, x)
}

type xlsPivotDialog struct {
	open                                        bool
	sourceSheet, source, destination, target    string
	row, column, value, filter, choice, summary string
}

func (x *xlsDocument) openXLSPivot() error {
	ws, _ := x.current()
	source := x.dataRegion()
	d := xlsPivotDialog{
		open: true, sourceSheet: ws.Name(), source: xlsAdvancedRange(source),
		destination: "新工作表", target: "A1", summary: string(sheet.PivotSum),
	}
	if headers, err := x.book.PivotHeaders(ws.Name(), source); err == nil {
		d.row, d.value = headers[0], headers[len(headers)-1]
	}
	x.advanced.pivot = d
	return nil
}

func xlsAdvancedRange(region sheet.Range) string {
	return sheet.FormatRef(region.Start) + ":" + sheet.FormatRef(region.End)
}

func (s *Shell) drawXLSPivot(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.pivot
	if !d.open {
		return
	}
	xlsAdvancedModal(c, &d.open, "创建数据透视表", 510, func() {
		ui.Column(c, func() {
			s.xlsAdvancedField(c, "数据区域", &d.source, nil)
			region, err := sheet.ParseRange(d.source)
			headers, headerErr := x.book.PivotHeaders(d.sourceSheet, region)
			if err == nil && headerErr == nil {
				if !slices.Contains(headers, d.value) {
					d.value = headers[len(headers)-1]
				}
				optional := append([]ui.Option{{Label: "（无）"}}, ui.Opts(headers...)...)
				s.xlsAdvancedField(c, "行", &d.row, optional)
				s.xlsAdvancedField(c, "列", &d.column, optional)
				s.xlsAdvancedField(c, "值", &d.value, ui.Opts(headers...))
				s.xlsAdvancedField(c, "汇总方式", &d.summary, xlsOptions(
					[]string{"求和", "计数", "平均值"},
					[]string{string(sheet.PivotSum), string(sheet.PivotCount), string(sheet.PivotAverage)},
				))
				if s.xlsAdvancedField(c, "筛选", &d.filter, optional) {
					d.choice = ""
				}
				if d.filter != "" {
					choices := x.xlsPivotChoices(d.sourceSheet, region, headers, d.filter)
					options := []ui.Option{{Label: "（全部）"}}
					for i, choice := range choices {
						options = append(options, ui.Option{Label: xlsPivotChoiceLabel(choice), Value: strconv.Itoa(i)})
					}
					s.xlsAdvancedField(c, "筛选项", &d.choice, options)
				}
			} else {
				label(c, "请输入包含有效表头的数据区域", 12, s.palette().Ink3)
			}
			s.xlsAdvancedField(c, "放置位置", &d.destination, ui.Opts("新工作表", "现有工作表"))
			if d.destination == "现有工作表" {
				s.xlsAdvancedField(c, "起始单元格", &d.target, nil)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, x.applyXLSPivot)
}

func (x *xlsDocument) xlsPivotChoices(name string, region sheet.Range, headers []string, field string) []sheet.Value {
	ws := x.book.Sheet(name)
	if ws == nil {
		return nil
	}
	top, left, bottom, _ := region.Limits()
	for i, title := range headers {
		if title != field {
			continue
		}
		seen := make(map[sheet.Value]bool)
		var choices []sheet.Value
		for r := top + 1; r <= bottom && len(choices) < 1000; r++ {
			v := ws.Cell(r, left+i).Value
			key := v
			key.Str = strings.ToLower(key.Str)
			if !seen[key] {
				seen[key] = true
				choices = append(choices, v)
			}
		}
		return choices
	}
	return nil
}

func xlsPivotChoiceLabel(value sheet.Value) string {
	switch value.Kind {
	case sheet.Empty:
		return "（空白）"
	default:
		return xlsDisplay(value, "")
	}
}

func (x *xlsDocument) applyXLSPivot() error {
	d := &x.advanced.pivot
	region, err := sheet.ParseRange(d.source)
	if err != nil {
		return fmt.Errorf("数据区域无效")
	}
	headers, err := x.book.PivotHeaders(d.sourceSheet, region)
	if err != nil {
		return err
	}
	op := sheet.InsertPivotTable{
		SourceSheet: d.sourceSheet, Source: region, Row: d.row, Column: d.column, Value: d.value,
		Filter: d.filter, Aggregate: sheet.PivotAggregate(d.summary), TargetSheet: d.sourceSheet,
	}
	if d.filter != "" && d.choice != "" {
		choices := x.xlsPivotChoices(d.sourceSheet, region, headers, d.filter)
		i, err := strconv.Atoi(d.choice)
		if err != nil || i < 0 || i >= len(choices) {
			return fmt.Errorf("请选择有效的筛选项")
		}
		op.FilterValue = &choices[i]
	}
	var ops []sheet.Op
	if d.destination == "新工作表" {
		op.TargetSheet = "数据透视表"
		for i := 2; x.book.Sheet(op.TargetSheet) != nil; i++ {
			op.TargetSheet = "数据透视表 " + strconv.Itoa(i)
		}
		ops = append(ops, sheet.AddSheet{Name: op.TargetSheet})
	} else {
		op.At, err = sheet.ParseRef(d.target)
		if err != nil {
			return fmt.Errorf("请输入有效的目标单元格")
		}
		if op.At.Sheet != "" {
			op.TargetSheet = op.At.Sheet
		}
	}
	for i := 1; ; i++ {
		op.Name = "数据透视表" + strconv.Itoa(i)
		if !x.book.HasPivotName(op.Name) {
			break
		}
	}
	if err := x.mutate(append(ops, op)...); err != nil {
		return err
	}
	if err := x.switchSheet(op.TargetSheet); err != nil {
		return err
	}
	ws, view := x.current()
	return view.GoTo(ws, sheet.FormatRef(sheet.Ref{Row: op.At.Row, Col: op.At.Col}))
}

// A select popup can extend beyond its dialog. MaskClosable(false) keeps
// the dialog open while the popup handles the pointer press.
func xlsAdvancedModal(c *ui.Context, open *bool, title string, width float32, body func(), apply func() error) {
	modal := ui.Modal(c, open, title).Width(min(width, .92*c.Size().W)).Centered().
		MaskClosable(false).OkText("确定").CancelText("取消").Body(body)
	if modal.Ok() {
		err := apply()
		xlsToast(err)
		if err == nil {
			*open = false
			c.Invalidate()
		}
	}
}

func (s *Shell) xlsAdvancedField(c *ui.Context, title string, value *string, options []ui.Option) bool {
	if len(options) == 0 {
		s.xlsField(c, title, value, nil)
		return false
	}
	changed := false
	ui.Row(c, func() {
		label(c, title, 12.8, s.palette().Ink2).Layout(layout.W(85), layout.Shrink(0))
		changed = ui.Select(c, value, options).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(0)).Changed()
	}, layout.Gap(8), layout.Middle())
	return changed
}
