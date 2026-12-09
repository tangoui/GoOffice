package formula

import "testing"

func TestRefsTokens(t *testing.T) {
	input := `=SUM(A1:B2)+'表 1'!C3*"A1"`
	refs := Refs(input)
	if len(refs) != 2 {
		t.Fatalf("references: %+v", refs)
	}
	for i, want := range []string{"A1:B2", "'表 1'!C3"} {
		ref := refs[i]
		if ref.Text != want || input[ref.Start:ref.End] != want {
			t.Errorf("token %d = %+v, want %q", i, ref, want)
		}
	}
	if refs[0].Ref.End.Row != 1 || refs[0].Ref.End.Col != 1 || refs[1].Ref.Start.Sheet != "表 1" {
		t.Fatalf("parsed refs: %+v", refs)
	}
	if got := Refs(`LOG10(A1)+1E10+My_A1+"a""A1"+T1[Col]+SUM(A:A,1:2)`); len(got) != 3 || got[0].Text != "A1" || got[1].Text != "A:A" || got[2].Text != "1:2" {
		t.Errorf("lexical ambiguities: %+v", got)
	}
}

func TestShift(t *testing.T) {
	for _, tc := range []struct {
		formula, want string
		at, n         int
	}{
		{"A3+$A$1+Sheet2!A3", "A4+$A$1+Sheet2!A3", 1, 1},
		{"A3+SUM(A1:A5)", "#REF!+SUM(A1:A4)", 2, -1},
		{"SUM(A3:A7)", "SUM(A3:A5)", 2, -2},
		{"SUM(A1:A2)", "SUM(#REF!)", 0, -2},
		{"SUM($2:$3)+SUM(A:A)", "SUM($3:$4)+SUM(A:A)", 1, 1},
	} {
		if got := Shift(tc.formula, "Sheet1", RowAxis, tc.at, tc.n); got != tc.want {
			t.Errorf("Shift(%q) = %q, want %q", tc.formula, got, tc.want)
		}
	}
}
