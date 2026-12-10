package macro

import (
	"path/filepath"
	"slices"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
)

func TestMacroLibrarySavedWithWorkbook(t *testing.T) {
	scripts := []Script{{Name: "Totals", Source: "Range(\"B2\").Formula = \"=SUM(A1:A2)\";"}}
	data, err := EncodeScripts(scripts)
	if err != nil {
		t.Fatal(err)
	}
	book := sheet.NewWorkbook()
	t.Cleanup(func() { _ = book.Close() })
	if err := book.Do(sheet.SetMacroData{Data: data}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "with-macro.xlsx")
	if err := book.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	opened, err := sheet.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	got, err := DecodeScripts(opened.MacroData())
	if err != nil || !slices.Equal(got, scripts) {
		t.Fatalf("%+v, %v", got, err)
	}
	if !book.Undo() || len(book.MacroData()) != 0 {
		t.Fatal("failed to undo library update")
	}
}

func TestMacroLibraryWithWordAndSlides(t *testing.T) {
	for _, ext := range []string{".docx", ".pptx"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "sample"+ext)
			want := []Script{{Name: "Example", Source: "// < & >"}}
			data, err := EncodeScripts(want)
			if err != nil {
				t.Fatal(err)
			}
			var got []byte
			if ext == ".docx" {
				d := docx.New()
				d.SetMacroData(data)
				if err := d.Save(t.Context(), path); err != nil {
					t.Fatal(err)
				}
				d, err = docx.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				got = d.MacroData()
			} else {
				d := pptx.New()
				d.SetMacroData(data)
				if err := d.Save(t.Context(), path); err != nil {
					t.Fatal(err)
				}
				d, err = pptx.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				got = d.MacroData()
			}
			scripts, err := DecodeScripts(got)
			if err != nil || !slices.Equal(scripts, want) {
				t.Fatalf("%+v, %v", scripts, err)
			}
		})
	}
}
