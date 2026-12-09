package sheet

import (
	"math"
	"testing"
)

func TestGoalSeek(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	ws := book.ActiveSheet()
	mustDo(t, book, SetCells{Sheet: ws.Name(), Cells: [][]Cell{{numeric(2), {Formula: "A1^2"}}}})
	answer, err := book.GoalSeek(t.Context(), ws.Name(), Ref{Col: 1}, Ref{}, 81)
	if err != nil || math.Abs(answer-9) > 1e-6 || ws.Cell(0, 0).Value.Num != 2 {
		t.Fatalf("answer %g, input %+v, error %v", answer, ws.Cell(0, 0), err)
	}
}

func TestDataTable2D(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	ws := book.ActiveSheet()
	mustDo(t, book,
		SetCells{Sheet: ws.Name(), Cells: [][]Cell{{numeric(2), numeric(3), {Formula: "A1*B1"}}}},
		SetCells{Sheet: ws.Name(), At: Ref{Row: 2}, Cells: [][]Cell{
			{{Formula: "C1"}, numeric(7), numeric(11)}, {numeric(3)}, {numeric(5)},
		}},
	)
	op, err := book.DataTable(t.Context(), ws.Name(), rectangle(2, 0, 4, 2), &Ref{}, &Ref{Col: 1})
	if err != nil {
		t.Fatal(err)
	}
	mustDo(t, book, op)
	for r, expected := range [][]float64{{21, 33}, {35, 55}} {
		for c, n := range expected {
			if value := ws.Cell(3+r, 1+c).Value.Num; value != n {
				t.Errorf("data table %d,%d = %g, want %g", r, c, value, n)
			}
		}
	}
	if !book.Undo() || ws.Cell(3, 1).Value.Kind != Empty {
		t.Fatal("data table is not one undo step")
	}
}

func TestSolverLinear(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	ws := book.ActiveSheet()
	mustDo(t, book, SetCells{Sheet: ws.Name(), Cells: [][]Cell{{
		numeric(0), numeric(0), {Formula: "3*A1+2*B1"}, {Formula: "A1+B1"}, {Formula: "A1"},
	}}})
	got, err := book.Solve(t.Context(), SolverOptions{
		Sheet: ws.Name(), Objective: Ref{Col: 2}, Variables: []Ref{{}, {Col: 1}},
		Maximize: true, Nonnegative: true, Linear: true,
		Constraints: []SolverConstraint{{Cell: Ref{Col: 3}, Relation: SolverLE, Limit: 4},
			{Cell: Ref{Col: 4}, Relation: SolverLE, Limit: 2}},
	})
	if err != nil || len(got) != 2 || math.Abs(got[0]-2) > 1e-6 || math.Abs(got[1]-2) > 1e-6 {
		t.Fatalf("linear solution %v, error %v", got, err)
	}
}

func TestSolverNonlinear(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	ws := book.ActiveSheet()
	mustDo(t, book, SetCells{Sheet: ws.Name(), Cells: [][]Cell{{
		numeric(1), numeric(1), {Formula: "(A1-4)^2+(B1-5)^2"}, {Formula: "A1+B1"},
	}}})
	got, err := book.Solve(t.Context(), SolverOptions{
		Sheet: ws.Name(), Objective: Ref{Col: 2}, Variables: []Ref{{}, {Col: 1}}, Nonnegative: true,
		Constraints: []SolverConstraint{{Cell: Ref{Col: 3}, Relation: SolverEQ, Limit: 7}},
	})
	if err != nil || len(got) != 2 || math.Abs(got[0]-3) > .002 || math.Abs(got[1]-4) > .002 {
		t.Fatalf("nonlinear solution %v, error %v", got, err)
	}
}
