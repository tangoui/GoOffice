package sheet

import "testing"

func TestSelectedChineseConversionPreservesFormulas(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, SetCells{Sheet: name, Cells: [][]Cell{{literal("简体中文"), literal("开发"), {Formula: `"简体"`}}}})
	mustDo(t, w, ConvertChinese{Sheet: name, Ranges: []Range{rectangle(0, 0, 0, 2)}, Mode: "s2t"})
	s := w.ActiveSheet()
	if s.Cell(0, 0).Value.Str != "簡體中文" || s.Cell(0, 1).Value.Str != "開發" || s.Cell(0, 2).Formula != `"简体"` {
		t.Fatal("conversion changed formula or failed to convert text")
	}
	if !w.Undo() || s.Cell(0, 0).Value.Str != "简体中文" {
		t.Fatal("conversion was not undoable")
	}
}
