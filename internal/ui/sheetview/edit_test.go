package sheetview

import (
	"testing"

	"onepage-office/internal/core/sheet"
)

func TestTypeReplacesF2Keeps(t *testing.T) {
	cell := sheet.Cell{Formula: "SUM(B2:C2)"}
	if got := EditText(cell, nil); got != "=SUM(B2:C2)" {
		t.Fatalf("F2: %q", got)
	}
	typed := "华"
	if got := EditText(cell, &typed); got != "华" {
		t.Fatalf("type: %q", got)
	}
}

func TestFormulaPointInsertRef(t *testing.T) {
	var point ReferenceEdit
	text, caret, ok := point.Insert("=SUM(", 5, "Sheet1", "三季'度", cells(0, 0, 0, 1))
	if !ok || text != "=SUM('三季''度'!A1:B1" {
		t.Fatalf("first reference = %q", text)
	}
	text, _, ok = point.Insert(text, caret, "Sheet1", "Sheet1", cells(1, 1, 1, 1))
	if !ok || text != "=SUM(B2" {
		t.Fatalf("replacement reference = %q", text)
	}
}

func TestFormulaColoredRefs(t *testing.T) {
	expr := `=IF(A1>0,'另一张表'!$C$2,A1&"D4")`
	rs := ColoredRefs(expr)
	if len(rs) != 3 || rs[0].Color != rs[2].Color || rs[0].Color == rs[1].Color ||
		expr[rs[1].Start:rs[1].End] != "'另一张表'!$C$2" || rs[1].Range.Start.Sheet != "另一张表" {
		t.Fatalf("colored references = %+v", rs)
	}
}

func TestAutocompleteAccept(t *testing.T) {
	text := "=su+1"
	start, list := FunctionMatches(text, 3)
	if start != 1 || len(list) == 0 || list[0].Name != "SUM" {
		t.Fatalf("matches = %d %+v", start, list)
	}
	got, caret := AcceptFunction(text, start, 3, list[0].Name)
	if got != "=SUM(+1" || caret != 5 {
		t.Fatalf("accepted = %q at %d", got, caret)
	}
}
