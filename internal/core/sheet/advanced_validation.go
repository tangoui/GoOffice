package sheet

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/sheet/formula"
)

type ValidationRule struct {
	Type, Operator, First, Second string
	Choices                       []string
	AllowBlank                    bool
}

type SetValidation struct {
	Sheet string
	Range Range
	Rule  *ValidationRule // nil clears validation in the selected range.
}

func (op SetValidation) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if ws.Protected() {
		return nil, fmt.Errorf("工作表已保护，无法修改数据验证")
	}
	region, err := localRange(op.Range, ws)
	if err != nil {
		return nil, err
	}
	var validation *excelize.DataValidation
	if op.Rule != nil {
		validation, err = op.Rule.toExcelize(w)
		if err != nil {
			return nil, err
		}
		validation.Sqref = advancedRangeText(region)
	}
	return w.reshape(Change{Sheet: ws.name, Rng: region}, [2]string{}, func() error {
		if err := w.file.DeleteDataValidation(ws.name, advancedRangeText(region)); err != nil {
			return err
		}
		if validation != nil {
			return w.file.AddDataValidation(ws.name, validation)
		}
		return nil
	})
}

func (r ValidationRule) toExcelize(w *Workbook) (*excelize.DataValidation, error) {
	dv := excelize.NewDataValidation(r.AllowBlank)
	dv.SetError(excelize.DataValidationErrorStyleStop, "数据验证", "输入的值不符合此单元格的数据验证规则")
	switch r.Type {
	case "list":
		if len(r.Choices) == 0 {
			source := strings.TrimPrefix(strings.TrimSpace(r.First), "=")
			if source == "" {
				return nil, fmt.Errorf("请输入允许的列表值或源区域")
			}
			dv.SetSqrefDropList(xmlValidationFormula(source))
		} else {
			for _, choice := range r.Choices {
				if choice == "" || strings.ContainsAny(choice, ",\r\n") {
					return nil, fmt.Errorf("列表值不能为空或包含逗号、换行，请改用源区域")
				}
			}
			if err := dv.SetDropList(r.Choices); err != nil {
				return nil, fmt.Errorf("列表超过 255 个字符，请使用源区域")
			}
		}
	case "whole", "decimal", "date", "time", "textLength":
		first, second := strings.TrimSpace(r.First), strings.TrimSpace(r.Second)
		if first == "" {
			return nil, fmt.Errorf("请输入限制值")
		}
		op := r.Operator
		switch op {
		case "", "between", "notBetween":
			if second == "" {
				return nil, fmt.Errorf("请输入第二个限制值")
			}
			if op == "" {
				op = "between"
			}
		case "equal", "notEqual", "lessThan", "lessThanOrEqual", "greaterThan", "greaterThanOrEqual":
			second = ""
		default:
			return nil, fmt.Errorf("请选择有效的比较条件")
		}
		if r.Type == "date" || r.Type == "time" {
			if serial, ok := w.validationSerial(r.Type, first); ok {
				first = strconv.FormatFloat(serial, 'g', -1, 64)
			}
			if serial, ok := w.validationSerial(r.Type, second); ok {
				second = strconv.FormatFloat(serial, 'g', -1, 64)
			}
		}
		dv.Type, dv.Operator = r.Type, op
		dv.Formula1, dv.Formula2 = xmlValidationFormula(first), xmlValidationFormula(second)
	default:
		return nil, fmt.Errorf("请选择数据验证类型")
	}
	return dv, nil
}

func xmlValidationFormula(expression string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(strings.TrimPrefix(expression, "="))
}

type validationAt struct {
	definition *excelize.DataValidation
	anchor     Ref
}

func (w *Workbook) validationAt(name string, at Ref) (validationAt, error) {
	ws, err := w.requireSheet(name)
	if err != nil {
		return validationAt{}, err
	}
	rules, err := w.file.GetDataValidations(ws.name)
	if err != nil {
		return validationAt{}, err
	}
	for _, rule := range rules {
		for _, reference := range strings.Fields(rule.Sqref) {
			region, err := ParseRange(reference)
			if err == nil && pivotOverlaps(region, Range{Start: at, End: at}) {
				return validationAt{rule, region.Start}, nil
			}
		}
	}
	return validationAt{}, nil
}

func (w *Workbook) ValidationAt(name string, at Ref) (ValidationRule, bool, error) {
	found, err := w.validationAt(name, at)
	if err != nil || found.definition == nil {
		return ValidationRule{}, false, err
	}
	dv := found.definition
	rule := ValidationRule{Type: dv.Type, Operator: dv.Operator, First: dv.Formula1, Second: dv.Formula2, AllowBlank: dv.AllowBlank}
	if dv.Type == "list" {
		if choices, ok := validationInlineList(dv.Formula1); ok {
			rule.Choices, rule.First = choices, ""
		}
	}
	return rule, true, nil
}

func validationInlineList(s string) ([]string, bool) {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return nil, false
	}
	return strings.Split(strings.ReplaceAll(s[1:len(s)-1], `""`, `"`), ","), true
}

func (w *Workbook) validationRange(name, expression string) (*Sheet, Range, bool) {
	expression = strings.TrimPrefix(expression, "=")
	if region, err := ParseRange(expression); err == nil {
		if region.Start.Sheet != "" {
			name = region.Start.Sheet
		}
		ws := w.Sheet(name)
		return ws, region, ws != nil
	}
	var global *DefinedName
	for _, defined := range w.DefinedNames() {
		if !strings.EqualFold(defined.Name, expression) {
			continue
		}
		if strings.EqualFold(defined.Scope, name) {
			global = &defined
			break
		}
		if defined.Scope == "Workbook" {
			global = &defined
		}
	}
	if global != nil {
		if region, err := ParseRange(strings.TrimPrefix(global.Ref, "=")); err == nil {
			if region.Start.Sheet != "" {
				name = region.Start.Sheet
			}
			ws := w.Sheet(name)
			return ws, region, ws != nil
		}
	}
	return nil, Range{}, false
}

func (w *Workbook) ValidationChoices(name string, at Ref) ([]string, error) {
	found, err := w.validationAt(name, at)
	if err != nil || found.definition == nil || found.definition.Type != "list" || found.definition.ShowDropDown {
		return nil, err
	}
	return w.validationChoices(name, at, found), nil
}

func (w *Workbook) validationChoices(name string, at Ref, found validationAt) []string {
	source := found.definition.Formula1
	if choices, ok := validationInlineList(source); ok {
		return choices
	}
	s, region, ok := w.validationRange(name, formula.Translate(source, at.Row-found.anchor.Row, at.Col-found.anchor.Col))
	if !ok {
		return nil
	}
	var choices []string
	s.Iter(region, func(_, _ int, cell Cell) bool {
		choices = append(choices, valueText(cell.Value))
		return len(choices) < 32768
	})
	return choices
}

// ValidateInput checks an interactive cell edit against its Excel stop rule.
func (w *Workbook) ValidateInput(name string, at Ref, cell Cell) error {
	found, err := w.validationAt(name, at)
	if err != nil || found.definition == nil {
		return err
	}
	dv := found.definition
	if !dv.ShowErrorMessage || dv.ErrorStyle != nil && *dv.ErrorStyle != "stop" || dv.Type == "" || dv.Type == "none" {
		return nil
	}
	value := cell.Value
	if cell.Formula != "" {
		if err := w.validateFormulaInput(name, at, cell, &value); err != nil {
			return err
		}
	}
	if !w.validationMatches(name, at, value, found) {
		if dv.Error != nil && *dv.Error != "" {
			return fmt.Errorf("%s", *dv.Error)
		}
		return fmt.Errorf("输入的值不符合此单元格的数据验证规则")
	}
	return nil
}

func (w *Workbook) validationMatches(name string, at Ref, value Value, found validationAt) bool {
	dv := found.definition
	if (value.Kind == Empty || value.Kind == String && value.Str == "") && dv.AllowBlank {
		return true
	}
	switch dv.Type {
	case "custom":
		return w.matchesDuplicateEntryRule(w.Sheet(name), at, value, found)
	case "list":
		for _, option := range w.validationChoices(name, at, found) {
			if strings.EqualFold(valueText(value), option) {
				return true
			}
		}
		return false
	case "whole", "decimal", "date", "time", "textLength":
		return w.validationNumberMatches(name, at, value, found)
	}
	return true
}

// InvalidCells returns up to 255 violations for Excel's validation circles.
func (w *Workbook) InvalidCells(name string) ([]Ref, error) {
	ws, err := w.requireSheet(name)
	if err != nil {
		return nil, err
	}
	rules, err := w.file.GetDataValidations(ws.name)
	if err != nil {
		return nil, err
	}
	var invalid []Ref
	seen := make(map[Ref]bool)
	for _, rule := range rules {
		switch rule.Type {
		case "list", "whole", "decimal", "date", "time", "textLength":
		default:
			continue
		}
		for _, reference := range strings.Fields(rule.Sqref) {
			region, err := ParseRange(reference)
			if err != nil {
				continue
			}
			found := validationAt{rule, region.Start}
			top, left, bottom, right := region.Limits()
			for row := top; row <= bottom; row++ {
				for col := left; col <= right; col++ {
					at := Ref{Row: row, Col: col}
					if !seen[at] && !w.validationMatches(ws.name, at, ws.Cell(row, col).Value, found) {
						seen[at] = true
						invalid = append(invalid, at)
						if len(invalid) == 255 {
							return invalid, nil
						}
					}
				}
			}
		}
	}
	return invalid, nil
}

func (w *Workbook) validateFormulaInput(name string, at Ref, cell Cell, value *Value) error {
	data, err := w.file.WriteToBuffer()
	if err != nil {
		return err
	}
	file, err := excelize.OpenReader(data)
	if err != nil {
		return err
	}
	defer file.Close()
	axis := FormatRef(Ref{Row: at.Row, Col: at.Col})
	if err := file.SetCellFormula(name, axis, strings.TrimPrefix(cell.Formula, "=")); err != nil {
		return err
	}
	result, err := file.CalcCellValue(name, axis, excelize.Options{RawCellValue: true})
	*value = calcValue(result, err, cell.Formula)
	return nil
}

func (w *Workbook) validationNumberMatches(name string, at Ref, value Value, found validationAt) bool {
	dv := found.definition
	num := value.Num
	switch dv.Type {
	case "textLength":
		num = float64(len(utf16.Encode([]rune(valueText(value)))))
	case "whole":
		if value.Kind != Number || math.Trunc(num) != num {
			return false
		}
	default:
		if value.Kind != Number {
			num, _ = w.validationSerial(dv.Type, valueText(value))
			if math.IsNaN(num) {
				return false
			}
		}
		if dv.Type == "date" {
			num = math.Floor(num)
		}
		if dv.Type == "time" {
			num -= math.Floor(num)
		}
	}
	limit := func(expression string) (float64, bool) {
		if n, ok := w.validationSerial(dv.Type, expression); ok {
			return n, true
		}
		source := formula.Translate(expression, at.Row-found.anchor.Row, at.Col-found.anchor.Col)
		s, region, ok := w.validationRange(name, source)
		if !ok || region.Start != region.End {
			return 0, false
		}
		value := s.Cell(region.Start.Row, region.Start.Col).Value
		return value.Num, value.Kind == Number
	}
	first, ok := limit(dv.Formula1)
	if !ok {
		return false
	}
	switch dv.Operator {
	case "equal":
		return num == first
	case "notEqual":
		return num != first
	case "lessThan":
		return num < first
	case "lessThanOrEqual":
		return num <= first
	case "greaterThan":
		return num > first
	case "greaterThanOrEqual":
		return num >= first
	default:
		last, ok := limit(dv.Formula2)
		if !ok {
			return false
		}
		if dv.Operator == "notBetween" {
			return num < first || num > last
		}
		return num >= first && num <= last
	}
}

func (w *Workbook) validationSerial(kind, expression string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimPrefix(expression, "="), 64)
	if err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
		return n, true
	}
	if kind == "time" {
		for _, format := range []string{"15:04", "15:04:05"} {
			if t, err := time.Parse(format, expression); err == nil {
				return float64(t.Hour()*3600+t.Minute()*60+t.Second()) / 86400, true
			}
		}
	}
	if kind == "date" {
		if t, err := time.Parse(time.DateOnly, expression); err == nil {
			epoch := time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)
			options, _ := w.file.GetWorkbookProps()
			if options.Date1904 != nil && *options.Date1904 {
				epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
			}
			days := float64((t.Unix() - epoch.Unix()) / 86400)
			if epoch.Year() == 1899 && days >= 60 {
				days++ // Excel reserves serial 60 for 1900-02-29.
			}
			return days, true
		}
	}
	return math.NaN(), false
}
