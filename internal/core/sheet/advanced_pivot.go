package sheet

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

type PivotAggregate string

const (
	PivotSum     PivotAggregate = "sum"
	PivotCount   PivotAggregate = "count"
	PivotAverage PivotAggregate = "average"
)

type InsertPivotTable struct {
	SourceSheet, TargetSheet, Name string
	Source                         Range
	At                             Ref
	Row, Column, Value, Filter     string
	FilterValue                    *Value
	Aggregate                      PivotAggregate
}

type pivotFields struct {
	row, column, value, filter int
}

func (w *Workbook) PivotHeaders(name string, region Range) ([]string, error) {
	s, err := w.requireSheet(name)
	if err != nil {
		return nil, err
	}
	region, err = localRange(region, s)
	if err != nil {
		return nil, err
	}
	if region.Start.Row == region.End.Row {
		return nil, fmt.Errorf("源区域至少需要一行表头和一行数据")
	}
	headers := make([]string, 0, region.End.Col-region.Start.Col+1)
	seen := make(map[string]bool)
	for c := region.Start.Col; c <= region.End.Col; c++ {
		title, err := w.file.GetCellValue(s.name, FormatRef(Ref{Row: region.Start.Row, Col: c}))
		key := strings.ToLower(strings.TrimSpace(title))
		if err != nil {
			return nil, err
		}
		if key == "" || seen[key] {
			return nil, fmt.Errorf("每个数据列必须有非空且唯一的表头")
		}
		seen[key] = true
		headers = append(headers, title)
	}
	return headers, nil
}

func (w *Workbook) HasPivotName(name string) bool {
	for _, ws := range w.sheets {
		definitions, _ := w.file.GetPivotTables(ws.name)
		for _, definition := range definitions {
			if strings.EqualFold(definition.Name, name) {
				return true
			}
		}
	}
	return false
}

func (op InsertPivotTable) Apply(w *Workbook) (Op, error) {
	source, err := w.requireSheet(op.SourceSheet)
	if err != nil {
		return nil, err
	}
	target, err := w.requireSheet(op.TargetSheet)
	if err != nil {
		return nil, err
	}
	if !op.At.Valid() || op.At.Sheet != "" && !strings.EqualFold(op.At.Sheet, target.name) {
		return nil, fmt.Errorf("目标单元格无效")
	}
	if target.Protected() {
		return nil, fmt.Errorf("目标工作表已保护")
	}
	region, err := localRange(op.Source, source)
	if err != nil {
		return nil, err
	}
	headers, err := w.PivotHeaders(source.name, region)
	if err != nil {
		return nil, err
	}
	fieldColumns := make(map[string]int, len(headers))
	for i, header := range headers {
		fieldColumns[header] = region.Start.Col + i
	}
	axis := func(label string) int {
		if col, ok := fieldColumns[label]; ok {
			return col
		}
		return -1
	}
	fields := pivotFields{axis(op.Row), axis(op.Column), axis(op.Value), axis(op.Filter)}
	if fields.value < 0 || op.Row != "" && fields.row < 0 || op.Column != "" && fields.column < 0 ||
		op.Filter != "" && fields.filter < 0 || op.FilterValue != nil && fields.filter < 0 {
		return nil, fmt.Errorf("请选择源区域中的字段")
	}
	if fields.row >= 0 && (fields.row == fields.column || fields.row == fields.filter) ||
		fields.column >= 0 && fields.column == fields.filter {
		return nil, fmt.Errorf("行、列和筛选需要使用不同的字段")
	}
	if op.Aggregate == "" {
		op.Aggregate = PivotSum
	}
	if op.Aggregate != PivotSum && op.Aggregate != PivotCount && op.Aggregate != PivotAverage {
		return nil, fmt.Errorf("未知的汇总方式")
	}
	if op.Name == "" {
		op.Name = "数据透视表_" + FormatRef(Ref{Row: op.At.Row, Col: op.At.Col})
	}
	for _, s := range w.sheets {
		definitions, err := w.file.GetPivotTables(s.name)
		if err != nil {
			return nil, err
		}
		for _, existing := range definitions {
			if strings.EqualFold(existing.Name, op.Name) {
				return nil, fmt.Errorf("已有同名数据透视表 %q", op.Name)
			}
		}
	}

	results, err := op.summarize(source, region, fields)
	if err != nil {
		return nil, err
	}
	filterRows := 0
	if fields.filter >= 0 {
		filterRows = 2
	}
	body := rectangle(op.At.Row+filterRows, op.At.Col, op.At.Row+len(results)-1, op.At.Col+len(results[filterRows])-1)
	full := Range{Start: Ref{Row: op.At.Row, Col: op.At.Col}, End: body.End}
	if !full.End.Valid() || source == target && pivotOverlaps(region, full) {
		return nil, fmt.Errorf("透视表结果超出工作表范围或覆盖源区域")
	}
	occupied := false
	target.Iter(full, func(_, _ int, _ Cell) bool {
		occupied = true
		return false
	})
	for _, merge := range target.Merges() {
		occupied = occupied || pivotOverlaps(full, merge)
	}
	if occupied {
		return nil, fmt.Errorf("透视表目标区域已有数据或合并单元格")
	}
	if strings.Contains(source.name, "!") || strings.Contains(target.name, "!") {
		return nil, fmt.Errorf("透视表所用的工作表名称不能含感叹号")
	}
	def := excelize.PivotTableOptions{
		Name: op.Name, DataRange: source.name + "!" + advancedRangeText(region),
		PivotTableRange: target.name + "!" + advancedRangeText(body),
		RowGrandTotals:  fields.column >= 0, ColGrandTotals: fields.row >= 0,
		ShowRowHeaders: true, ShowColHeaders: true, PivotTableStyleName: "PivotStyleMedium9",
		Data: []excelize.PivotTableField{{Data: op.Value, Name: pivotCaption(op.Aggregate) + " · " + op.Value, Subtotal: string(op.Aggregate)}},
	}
	for label, dest := range map[*[]excelize.PivotTableField]string{&def.Rows: op.Row, &def.Columns: op.Column, &def.Filter: op.Filter} {
		if dest != "" {
			*label = []excelize.PivotTableField{{Data: dest}}
		}
	}
	return w.reshape(Change{Sheet: target.name, Rng: full, Structural: true}, [2]string{}, func() error {
		if err := w.file.AddPivotTable(&def); err != nil {
			return err
		}
		for i, values := range results {
			if len(values) == 0 {
				continue
			}
			axis := FormatRef(Ref{Row: op.At.Row + i, Col: op.At.Col})
			if err := w.file.SetSheetRow(target.name, axis, &values); err != nil {
				return err
			}
		}
		header, err := w.file.NewStyle(&excelize.Style{
			Font: &excelize.Font{Bold: true, Color: "216044"},
			Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E2F3E8"}},
		})
		if err != nil {
			return err
		}
		endHeader := Ref{Row: body.Start.Row, Col: body.End.Col}
		return w.file.SetCellStyle(target.name, FormatRef(body.Start), FormatRef(endHeader), header)
	})
}

func pivotOverlaps(a, b Range) bool {
	at, al, ab, ar := a.Limits()
	bt, bl, bb, br := b.Limits()
	return at <= bb && bt <= ab && al <= br && bl <= ar
}

func advancedRangeText(r Range) string {
	return FormatRef(r.Start) + ":" + FormatRef(r.End)
}

func pivotCaption(op PivotAggregate) string {
	switch op {
	case PivotCount:
		return "计数"
	case PivotAverage:
		return "平均值"
	default:
		return "求和"
	}
}

type pivotTotal struct {
	sum               float64
	numbers, nonempty int
}

func (t *pivotTotal) add(v Value) {
	if v.Kind != Empty {
		t.nonempty++
	}
	if v.Kind == Number {
		t.sum += v.Num
		t.numbers++
	}
}

func (t pivotTotal) result(op PivotAggregate) any {
	switch op {
	case PivotCount:
		return t.nonempty
	case PivotAverage:
		if t.numbers > 0 {
			return t.sum / float64(t.numbers)
		}
		return nil
	default:
		return t.sum
	}
}

type pivotLabels struct {
	keys   map[Value]int
	values []Value
}

func (a *pivotLabels) index(v Value) int {
	key := comparisonKey(v)
	if i, ok := a.keys[key]; ok {
		return i
	}
	i := len(a.values)
	a.keys[key] = i
	a.values = append(a.values, v)
	return i
}

func (op InsertPivotTable) summarize(source *Sheet, region Range, fields pivotFields) ([][]any, error) {
	return op.summarizeMatching(source, region, fields, nil)
}

func (op InsertPivotTable) summarizeMatching(source *Sheet, region Range, fields pivotFields, match func(int) bool) ([][]any, error) {
	rowLabels := pivotLabels{keys: make(map[Value]int)}
	colLabels := pivotLabels{keys: make(map[Value]int)}
	totals := make(map[[2]int]*pivotTotal)
	add := func(row, col int, v Value) {
		key := [2]int{row, col}
		if totals[key] == nil {
			totals[key] = &pivotTotal{}
		}
		totals[key].add(v)
	}
	for r := region.Start.Row + 1; r <= region.End.Row; r++ {
		if match != nil && !match(r) {
			continue
		}
		if op.FilterValue != nil && comparisonKey(source.Cell(r, fields.filter).Value) != comparisonKey(*op.FilterValue) {
			continue
		}
		row := rowLabels.index(source.Cell(r, fields.row).Value)
		col := colLabels.index(source.Cell(r, fields.column).Value)
		value := source.Cell(r, fields.value).Value
		add(row, col, value)
		add(row, -1, value)
		add(-1, col, value)
		add(-1, -1, value)
	}
	w, h := len(colLabels.values), len(rowLabels.values)
	if w > MaxCols-2 || h > MaxRows-4 || (w+2)*(h+2) > 1_000_000 {
		return nil, fmt.Errorf("透视表结果过大，请缩小源区域或调整字段")
	}
	var rows [][]any
	if fields.filter >= 0 {
		selected := "（全部）"
		if op.FilterValue != nil {
			selected = pivotLabel(*op.FilterValue)
		}
		rows = append(rows, []any{op.Filter, selected}, nil)
	}
	header := []any{op.Row}
	if fields.row < 0 {
		header[0] = "值"
	}
	if fields.column < 0 {
		header = append(header, pivotCaption(op.Aggregate)+" · "+op.Value)
	} else {
		for _, col := range colLabels.values {
			header = append(header, pivotLabel(col))
		}
		header = append(header, "总计")
	}
	rows = append(rows, header)
	appendRow := func(label string, row int) {
		line := []any{label}
		for col := range colLabels.values {
			if total := totals[[2]int{row, col}]; total != nil {
				line = append(line, total.result(op.Aggregate))
			} else {
				line = append(line, nil)
			}
		}
		if fields.column >= 0 || w == 0 {
			total := pivotTotal{}
			if value := totals[[2]int{row, -1}]; value != nil {
				total = *value
			}
			line = append(line, total.result(op.Aggregate))
		}
		rows = append(rows, line)
	}
	if fields.row >= 0 {
		for i, label := range rowLabels.values {
			appendRow(pivotLabel(label), i)
		}
	}
	appendRow("总计", -1)
	return rows, nil
}

func pivotLabel(v Value) string {
	if v.Kind == Empty || v.Kind == String && v.Str == "" {
		return "（空白）"
	}
	return valueText(v)
}
