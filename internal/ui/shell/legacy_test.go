package shell

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"gooffice/internal/core/kind"
	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/sheet"
)

func TestWpsCfbAndZipVariants(t *testing.T) {
	for _, test := range []struct {
		ext, fixture string
		kind         kind.Kind
	}{
		{".wps", "legacydoc/testdata/simple.doc", kind.DOC},
		{".et", "sheet/testdata/biff/SimpleWithFormula.xls", kind.XLS},
		{".dps", "legacyppt/testdata/basic_test_ppt_file.ppt", kind.PPT},
	} {
		t.Run(test.ext, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "core", test.fixture))
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			cfbPath := filepath.Join(root, "binary"+test.ext)
			if err := os.WriteFile(cfbPath, data, 0600); err != nil {
				t.Fatal(err)
			}
			zipPath := filepath.Join(root, "package"+test.ext)
			switch test.kind {
			case kind.DOC:
				err = docx.New().Save(context.Background(), zipPath)
			case kind.XLS:
				book := sheet.NewWorkbook()
				defer book.Close()
				err = book.Save(context.Background(), zipPath)
			case kind.PPT:
				err = pptx.New().Save(context.Background(), zipPath)
			}
			if err != nil {
				t.Fatal(err)
			}
			s := newTestShell(t, kind.Home)
			for _, path := range []string{cfbPath, zipPath} {
				s.OpenPaths([]string{path})
				doc := s.ws.Active()
				if doc.Path != path || doc.Kind != test.kind || doc.Payload == nil || !doc.ConvertOnSave {
					t.Fatalf("opening %s gave %+v", path, doc)
				}
				s.OpenPaths([]string{path})
				if s.ws.Active() != doc {
					t.Fatal("opening again made a duplicate")
				}
			}
			for _, doc := range s.ws.Docs() {
				s.releaseXLS(doc)
			}
		})
	}
}

func TestSaveLegacyPromptsOOXML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Word 97.doc")
	source, err := os.ReadFile(filepath.Join("..", "..", "core", "legacydoc", "testdata", "simple.doc"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, source, 0600); err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{path})
	var suggested string
	s.docSave.pick = func(name string) (string, error) {
		suggested = name
		return filepath.Join(filepath.Dir(path), name), nil
	}
	s.saveActiveDocument(false)
	if suggested != "Word 97.docx" {
		t.Fatalf("default name = %q", suggested)
	}
	tab := s.ws.Active()
	if tab.ConvertOnSave || filepath.Ext(tab.Path) != ".docx" {
		t.Fatalf("saved tab = %+v", tab)
	}
	if still, err := os.ReadFile(path); err != nil || !bytes.Equal(still, source) {
		t.Fatalf("original changed: %v", err)
	}
	if _, err := docx.Open(context.Background(), tab.Path); err != nil {
		t.Fatal(err)
	}
}
