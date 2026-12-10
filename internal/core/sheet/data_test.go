package sheet

import (
	"path/filepath"
	"slices"
	"testing"
)

func literal(s string) Cell { return Cell{Value: Value{Kind: String, Str: s}} }

func TestSortStableWithHeader(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	s := w.ActiveSheet()
	mustDo(t, w, SetCells{Sheet: s.Name(), Cells: [][]Cell{
		{literal("key"), literal("label")}, {numeric(3), literal("first")}, {numeric(1), literal("early")}, {numeric(3), literal("last")},
	}})
	mustDo(t, w, SortOp{Sheet: s.Name(), Rng: rectangle(0, 0, 3, 1), Keys: []SortKey{{Col: 0}}, HasHeader: true})
	for r, want := range []string{"label", "early", "first", "last"} {
		if got := s.Cell(r, 1).Value.Str; got != want {
			t.Errorf("row %d = %q, want %q", r, got, want)
		}
	}
	if !w.Undo() || s.Cell(1, 1) != literal("first") {
		t.Fatal("undo did not restore source order")
	}
}

func TestSortMultiKey(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	s := w.ActiveSheet()
	mustDo(t, w, SetCells{Sheet: s.Name(), Cells: [][]Cell{
		{literal("A"), numeric(2)}, {literal("B"), numeric(5)}, {literal("A"), numeric(3)}, {literal("A")},
	}}, SortOp{Sheet: s.Name(), Rng: rectangle(0, 0, 3, 1), Keys: []SortKey{{Col: 0}, {Col: 1, Desc: true}}})
	if s.Cell(0, 1) != numeric(3) || s.Cell(1, 1) != numeric(2) || s.Cell(2, 1) != (Cell{}) || s.Cell(3, 0) != literal("B") {
		t.Fatal("multikey ordering did not use the tie breaker or put blank last")
	}
}

func TestFilterVisibility(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	s := w.ActiveSheet()
	mustDo(t, w, SetCells{Sheet: s.Name(), Cells: [][]Cell{{literal("group"), literal("kind")}, {literal("A"), literal("x")}, {literal("B"), literal("x")}, {literal("A"), literal("y")}}},
		SetFilter{Sheet: s.Name(), Rng: rectangle(0, 0, 3, 1), Col: 0, Allowed: []string{"A"}},
	)
	mustDo(t, w, SetFilter{Sheet: s.Name(), Rng: rectangle(0, 0, 3, 1), Col: 1, Allowed: []string{"x"}})
	if !s.RowVisible(0) || !s.RowVisible(1) || s.RowVisible(2) || s.RowVisible(3) {
		t.Fatal("combined filtering differs from expected rows")
	}
	if got := s.FilterValues(0); !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("filter values = %q", got)
	}
	if !w.Undo() || !s.RowVisible(3) || s.RowVisible(2) {
		t.Fatal("undo removed the wrong filter")
	}
}

func TestFilterRoundTripAndShift(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, SetCells{Sheet: name, Cells: [][]Cell{{literal("header")}, {literal("a")}, {literal("b")}, {literal("c")}, {literal("d")}}},
		SetHidden{Sheet: name, IsRow: true, Index: 1, Hidden: true},
		SetFilter{Sheet: name, Rng: rectangle(0, 0, 4, 0), Col: 0, Allowed: []string{"a", "c", "d"}},
		InsertRows{Sheet: name, At: 0, N: 1}, InsertCols{Sheet: name, At: 0, N: 1},
	)
	path := filepath.Join(t.TempDir(), "filter.xlsx")
	if err := w.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	copy, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	s := copy.ActiveSheet()
	if s.RowVisible(2) || s.RowVisible(3) || !s.RowVisible(4) || !s.RowVisible(5) {
		t.Fatalf("persisted filter %+v, hidden rows %+v, visibility %v %v %v %v", s.filter, s.hiddenRows, s.RowVisible(2), s.RowVisible(3), s.RowVisible(4), s.RowVisible(5))
	}
	mustDo(t, copy, SetFilter{Sheet: name, Rng: rectangle(1, 1, 5, 1), Col: 1})
	if s.RowVisible(2) || !s.RowVisible(3) {
		t.Fatal("clear filter lost manual visibility")
	}
}

func TestFillSeriesNumberTextFormula(t *testing.T) {
	nums := FillSeries([][]Cell{{numeric(1), numeric(3)}}, Right, 2)
	if len(nums) != 1 || !slices.Equal(nums[0], []Cell{numeric(5), numeric(7)}) {
		t.Errorf("number fill = %+v", nums)
	}
	for _, tc := range []struct{ src, want Cell }{
		{literal("1月"), literal("2月")},
		{literal("第01季度"), literal("第02季度")},
		{Cell{Formula: "A1+$B$2+B$3+$C1"}, Cell{Formula: "A2+$B$2+B$3+$C2"}},
	} {
		got := FillSeries([][]Cell{{tc.src}}, Down, 1)
		if len(got) != 1 || len(got[0]) != 1 || got[0][0] != tc.want {
			t.Errorf("fill %+v = %+v, want %+v", tc.src, got, tc.want)
		}
	}
}

func TestFillSeriesDateAndReverse(t *testing.T) {
	src := [][]Cell{{literal("2024-01-31")}, {literal("2024-02-29")}}
	if got := FillSeries(src, Down, 2); got[0][0] != literal("2024-03-31") || got[1][0] != literal("2024-04-30") {
		t.Errorf("date fill = %+v", got)
	}
	if got := FillSeries([][]Cell{{numeric(5)}, {numeric(7)}}, Up, 2); got[0][0] != numeric(1) || got[1][0] != numeric(3) {
		t.Errorf("reverse fill = %+v", got)
	}
}

func TestCondFmtDuplicateAndGreater(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	s := w.ActiveSheet()
	fill := "FF0000"
	mustDo(t, w, SetCells{Sheet: s.Name(), Cells: [][]Cell{{numeric(1), numeric(9)}, {numeric(1), numeric(3)}, {numeric(2), numeric(0)}}},
		AddCondFmt{Sheet: s.Name(), Rng: rectangle(0, 0, 2, 0), Rule: CondRule{Kind: CondDuplicate, Style: StylePatch{Fill: &fill}}},
		AddCondFmt{Sheet: s.Name(), Rng: rectangle(0, 1, 2, 1), Rule: CondRule{Kind: CondGreater, First: Value{Kind: Number, Num: 3}, Style: StylePatch{Fill: &fill}}},
	)
	for _, point := range [][2]int{{0, 0}, {1, 0}, {0, 1}} {
		patch, _, ok := s.CondStyle(point[0], point[1])
		if !ok || patch.Fill == nil || *patch.Fill != fill {
			t.Errorf("%v: conditional style = %+v,%v", point, patch, ok)
		}
	}
	if _, _, ok := s.CondStyle(2, 0); ok {
		t.Fatal("unique cell matched duplicate rule")
	}
	if _, _, ok := s.CondStyle(1, 1); ok {
		t.Fatal("equal cell matched greater than rule")
	}
}

func TestCondFmtBarsAndColorScale(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	s := w.ActiveSheet()
	mustDo(t, w, SetCells{Sheet: s.Name(), Cells: [][]Cell{{numeric(0), numeric(0)}, {numeric(5), numeric(5)}, {numeric(10), numeric(10)}}},
		AddCondFmt{Sheet: s.Name(), Rng: rectangle(0, 0, 2, 0), Rule: CondRule{Kind: CondDataBar, MinColor: "0080FF"}},
		AddCondFmt{Sheet: s.Name(), Rng: rectangle(0, 1, 2, 1), Rule: CondRule{Kind: CondColorScale, MinColor: "000000", MaxColor: "FFFFFF"}},
	)
	if _, bar, ok := s.CondStyle(1, 0); !ok || bar == nil || bar.Fraction != 0.5 || bar.Color != "0080FF" {
		t.Errorf("data bar = %+v,%v", bar, ok)
	}
	if patch, _, ok := s.CondStyle(1, 1); !ok || patch.Fill == nil || *patch.Fill != "808080" {
		t.Errorf("color scale = %+v,%v", patch, ok)
	}
}

func TestPasteTransposeAndArithmetic(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	s := w.ActiveSheet()
	src := Clip{Cells: [][]Cell{{numeric(1), numeric(2), numeric(3)}, {numeric(4), numeric(5), numeric(6)}}}
	mustDo(t, w, PasteSpecial{Sheet: s.Name(), Src: src, Mode: PasteTranspose})
	if s.Cell(2, 1) != numeric(6) || s.Cell(0, 1) != numeric(4) || s.Cell(0, 2) != (Cell{}) {
		t.Fatal("transpose did not paste a 3×2 region")
	}
	mustDo(t, w, PasteSpecial{Sheet: s.Name(), At: Ref{Row: 2, Col: 1}, Src: Clip{Cells: [][]Cell{{numeric(7)}}}, Mode: PasteMultiply})
	if s.Cell(2, 1) != numeric(42) {
		t.Fatal("multiplication did not use the destination value")
	}
}

func TestPasteModesAndTSV(t *testing.T) {
	data := "001\t\"one\ntwo\"\ttrue\nA\t\t\"=\"\"x\"\"\"\n"
	clip, err := ClipFromTSV(data)
	if err != nil {
		t.Fatal(err)
	}
	if roundtrip := ClipToTSV(clip); roundtrip != data {
		t.Errorf("TSV roundtrip = %q", roundtrip)
	}
	w := NewWorkbook()
	defer w.Close()
	s := w.ActiveSheet()
	mustDo(t, w, SetCells{Sheet: s.Name(), Cells: [][]Cell{{numeric(9), numeric(2)}}},
		PasteSpecial{Sheet: s.Name(), Mode: PasteValues | PasteSkipEmpty, Src: Clip{Cells: [][]Cell{{{}, {Value: Value{Kind: Number, Num: 7}, Formula: "A1"}}}}},
	)
	if s.Cell(0, 0) != numeric(9) || s.Cell(0, 1) != numeric(7) {
		t.Fatal("skip empty or paste values changed content incorrectly")
	}
}

func TestFillSeriesExcelDate(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	fmtCode := "yyyy-mm-dd"
	mustDo(t, w,
		SetCells{Sheet: "Sheet1", Cells: [][]Cell{{numeric(45322)}, {numeric(45351)}}},
		SetStyle{Sheet: "Sheet1", Rng: rectangle(0, 0, 1, 0), Patch: StylePatch{NumFmt: &fmtCode}},
	)
	s := w.ActiveSheet()
	got := w.FillSeries([][]Cell{{s.Cell(0, 0)}, {s.Cell(1, 0)}}, Down, 1)
	if len(got) != 1 || got[0][0].Value.Num != 45382 || got[0][0].StyleID != s.Cell(1, 0).StyleID {
		t.Errorf("Jan 31, Feb 29 should fill Mar 31 with the date format: %+v", got)
	}
}

func TestSaveUpdatesFilteredRowsAfterEdit(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	const name = "Sheet1"
	mustDo(t, w,
		SetCells{Sheet: name, Cells: [][]Cell{{literal("group")}, {literal("a")}, {literal("b")}}},
		SetFilter{Sheet: name, Rng: rectangle(0, 0, 2, 0), Col: 0, Allowed: []string{"a"}},
		SetCells{Sheet: name, At: Ref{Row: 2}, Cells: [][]Cell{{literal("a")}}},
	)
	path := filepath.Join(t.TempDir(), "filter.xlsx")
	if err := w.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	copy, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	if !copy.ActiveSheet().RowVisible(2) {
		t.Fatal("row stayed hidden after its value began matching the filter")
	}
}

func TestPasteVisibleAndUnmergeFillRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, SetAxisHidden{Sheet: name, Row: true, First: 1, Last: 1, Hidden: true},
		PasteSpecial{Sheet: name, Mode: PasteValues | PasteVisible, Src: Clip{Cells: [][]Cell{
			{{Value: Value{Kind: Number, Num: 1}}}, {{Value: Value{Kind: Number, Num: 2}}},
		}}})
	region := rectangle(3, 0, 3, 1)
	mustDo(t, w, SetCells{Sheet: name, At: region.Start, Cells: [][]Cell{{{Formula: "A1"}}}},
		Merge{Sheet: name, Rng: region})
	mustDo(t, w, Unmerge{Sheet: name, Rng: region}, FillUnmergedCells{Sheet: name, Region: region})
	copy := reopenAdvancedWorkbook(t, w)
	ws := copy.Sheet(name)
	if ws.Cell(1, 0).Value.Kind != Empty || ws.Cell(2, 0).Value.Num != 2 {
		t.Fatal("paste did not skip the hidden row")
	}
	if len(ws.Merges()) != 0 || ws.Cell(3, 1).Formula != "B1" {
		t.Fatal("unmerge did not fill the relative formula")
	}
}
