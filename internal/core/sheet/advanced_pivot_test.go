package sheet

import "testing"

func TestPivotRowsColumnsValuesAndFilterRoundTrip(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	source := book.ActiveSheet().Name()
	txt := func(label string) Cell { return Cell{Value: Value{Kind: String, Str: label}} }
	num := func(value float64) Cell { return Cell{Value: Value{Kind: Number, Num: value}} }
	rows := [][]Cell{
		{txt("区域"), txt("季度"), txt("金额"), txt("状态")},
		{txt("北区"), txt("Q1"), num(12), txt("已付")},
		{txt("北区"), txt("Q2"), num(4), txt("已付")},
		{txt("南区"), txt("Q1"), num(7), txt("已付")},
		{txt("南区"), txt("Q2"), num(90), txt("未付")},
	}
	if err := book.Do(SetCells{Sheet: source, Cells: rows}); err != nil {
		t.Fatal(err)
	}
	rule := InsertPivotTable{
		SourceSheet: source, Source: rectangle(0, 0, 4, 3), TargetSheet: "汇总", Name: "区域汇总",
		Row: "区域", Column: "季度", Value: "金额", Filter: "状态", FilterValue: &rows[1][3].Value,
		Aggregate: PivotSum,
	}
	if err := book.Do(AddSheet{Name: rule.TargetSheet}, rule); err != nil {
		t.Fatal(err)
	}
	if !book.Undo() || book.Sheet(rule.TargetSheet) != nil || !book.Redo() {
		t.Fatal("pivot transaction undo/redo")
	}
	reopened := reopenAdvancedWorkbook(t, book)
	target := reopened.Sheet(rule.TargetSheet)
	if got := target.Cell(0, 1).Value.Str; got != "已付" {
		t.Errorf("filter caption = %q", got)
	}
	if got := target.Cell(5, 3).Value; got != (Value{Kind: Number, Num: 23}) {
		t.Errorf("grand total: %+v", got)
	}
	defs, err := reopened.file.GetPivotTables(rule.TargetSheet)
	if err != nil || len(defs) != 1 {
		t.Fatalf("native pivot definitions: %+v, %v", defs, err)
	}
	def := defs[0]
	if def.Rows[0].Data != "区域" || def.Columns[0].Data != "季度" || def.Data[0].Data != "金额" || def.Filter[0].Data != "状态" {
		t.Fatalf("native pivot fields: %+v", def)
	}
	rule.Name = "重叠透视"
	if err := reopened.Do(rule); err == nil {
		t.Fatal("overlapping output replaced existing cells")
	}
	if got := target.Cell(5, 3).Value.Num; got != 23 {
		t.Fatalf("failed transaction replaced total: %v", got)
	}
}

func TestPivotRejectsDuplicateHeadersAndRollsBackNewSheet(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	name := book.ActiveSheet().Name()
	cell := Cell{Value: Value{Kind: String, Str: "Name"}}
	if err := book.Do(SetCells{Sheet: name, Cells: [][]Cell{{cell, cell}}}); err != nil {
		t.Fatal(err)
	}
	err := book.Do(AddSheet{Name: "汇总"}, InsertPivotTable{
		SourceSheet: name, Source: rectangle(0, 0, 1, 1), TargetSheet: "汇总", Value: "Name",
	})
	if err == nil || book.Sheet("汇总") != nil {
		t.Fatalf("invalid pivot source committed a sheet: %v", err)
	}
}
