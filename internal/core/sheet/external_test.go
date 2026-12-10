package sheet

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestTextImportWizard(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		options    TextImportOptions
	}{
		{"delimited", "007;12.5;unused\n009;20;ignored", TextImportOptions{
			Encoding: "UTF-8", Delimiter: ';', Columns: []TextColumnFormat{TextColumnText, TextColumnNumber, TextColumnSkip},
		}},
		{"fixed width", "00712.5unused\n00920  ignored", TextImportOptions{
			Encoding: "UTF-8", Widths: []int{3, 4}, Columns: []TextColumnFormat{TextColumnText, TextColumnNumber, TextColumnSkip},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := ReadTextTable(t.Context(), strings.NewReader(tc.text), tc.options, 0)
			if err != nil || len(rows) != 2 || len(rows[0]) != 2 ||
				rows[0][0].Value != (Value{Kind: String, Str: "007"}) ||
				rows[0][1].Value != (Value{Kind: Number, Num: 12.5}) || rows[1][1].Value.Num != 20 {
				t.Fatalf("rows %+v, error %v", rows, err)
			}
		})
	}
}

func TestSqliteQueryRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.sqlite")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE sales (name TEXT, amount INTEGER); INSERT INTO sales VALUES ('North', 12), ('South', 90)"); err != nil {
		t.Fatal(err)
	}
	source := QueryConnection{Driver: QuerySQLite, Database: path, Statement: "SELECT * FROM sales ORDER BY name"}
	rows, err := source.Query(t.Context(), "")
	if err != nil || len(rows) != 3 || rows[2][1].Value.Num != 90 {
		t.Fatalf("first query: rows %+v, error %v", rows, err)
	}
	w := NewWorkbook()
	defer w.Close()
	binding := QueryBinding{ID: "profile001", At: Ref{Col: 1}}
	mustDo(t, w, WriteQuery{Sheet: "Sheet1", Binding: binding, Rows: rows})
	reopened := reopenAdvancedWorkbook(t, w)
	bindings := reopened.Queries("Sheet1")
	if len(bindings) != 1 || bindings[0].ID != binding.ID || bindings[0].Height != 3 {
		t.Fatalf("reopened bindings %+v", bindings)
	}
	if all := reopened.Queries(""); len(all) != 1 || all[0] != bindings[0] {
		t.Fatalf("workbook-level bindings %+v", all)
	}
	if _, err := db.Exec("DELETE FROM sales WHERE name = 'South'; UPDATE sales SET amount=15"); err != nil {
		t.Fatal(err)
	}
	rows, err = source.Query(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	mustDo(t, reopened, WriteQuery{Sheet: "Sheet1", Binding: bindings[0], Rows: rows})
	ws := reopened.ActiveSheet()
	if ws.Cell(1, 2).Value.Num != 15 || ws.Cell(2, 1).Value.Kind != Empty {
		t.Fatal("refresh did not replace the old result")
	}
	if !reopened.Undo() || ws.Cell(1, 2).Value.Num != 12 || ws.Cell(2, 2).Value.Num != 90 {
		t.Fatal("refresh is not one undo step")
	}
}
