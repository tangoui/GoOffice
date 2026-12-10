package sheet

import "testing"

func TestPrintAreaAppendAndResetBreaksRoundTrip(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	first, second := rectangle(0, 0, 2, 1), rectangle(5, 4, 8, 6)
	scale, zero := uint(72), 0
	mustDo(t, book, SetPrintArea{Sheet: "Sheet1", Range: &first},
		SetPrintArea{Sheet: "Sheet1", Range: &second, Append: true},
		SetPrintLayout{Sheet: "Sheet1", Scale: &scale, FitWidth: &zero, FitHeight: &zero},
		ChangePageBreak{Sheet: "Sheet1", At: Ref{Row: 3, Col: 2}},
		ChangePageBreak{Sheet: "Sheet1", At: Ref{Row: 6, Col: 8}})
	copy := reopenAdvancedWorkbook(t, book)
	ws := copy.ActiveSheet()
	settings := ws.PrintSettings()
	if len(settings.Areas) != 2 || settings.Scale != 72 || settings.Fit || len(settings.RowBreaks) != 2 || len(settings.ColumnBreaks) != 2 {
		t.Fatalf("unexpected initial print settings: %+v", settings)
	}
	mustDo(t, copy, ResetPageBreaks{Sheet: ws.Name()})
	if got := ws.PrintSettings(); len(got.RowBreaks) != 0 || len(got.ColumnBreaks) != 0 || len(got.Areas) != 2 || got.Scale != 72 {
		t.Fatalf("reset changed other print settings: %+v", got)
	}
	if !copy.Undo() || len(ws.PrintSettings().RowBreaks) != 2 {
		t.Fatal("reset page breaks did not undo")
	}
}
