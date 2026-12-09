package sheet

import "testing"

func TestParseFormatRef(t *testing.T) {
	for _, tc := range []struct {
		text string
		want Ref
	}{
		{"A1", Ref{}},
		{"$B$2", Ref{Row: 1, Col: 1, AbsRow: true, AbsCol: true}},
		{"XFD1048576", Ref{Row: 1048575, Col: 16383}},
		{"Sheet2!C3", Ref{Sheet: "Sheet2", Col: 2, Row: 2}},
		{"'表 1'!A1", Ref{Sheet: "表 1"}},
		{"'O''Brien'!A1", Ref{Sheet: "O'Brien"}},
	} {
		got, err := ParseRef(tc.text)
		if err != nil || got != tc.want {
			t.Errorf("ParseRef(%q) = %+v, %v", tc.text, got, err)
		}
		if formatted := FormatRef(got); formatted != tc.text {
			t.Errorf("FormatRef(%+v) = %q, want %q", got, formatted, tc.text)
		}
	}
	for _, invalid := range []string{"A0", "XFE1", "A1048577", "A1junk", "'x!A1", "foo bar!A1", "$$A1", "A01"} {
		if _, err := ParseRef(invalid); err == nil {
			t.Errorf("accepted invalid reference %q", invalid)
		}
	}
}

func TestParseRange(t *testing.T) {
	got, err := ParseRange("'表 1'!$A1:C$4")
	want := Range{Start: Ref{Sheet: "表 1", AbsCol: true}, End: Ref{Sheet: "表 1", Row: 3, Col: 2, AbsRow: true}}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
	if _, err := ParseRange("Sheet1!A1:Sheet2!A2"); err == nil {
		t.Fatal("accepted a rectangle spanning two sheets")
	}
}
