package shell

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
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

func TestLegacyPasswordUsesOfficeQueue(t *testing.T) {
	ctx := context.Background()
	s := newTestShell(t, kind.Home)
	path, err := filepath.Abs(filepath.Join("..", "..", "core", "legacydoc", "testdata", "password_tika_binaryrc4.doc"))
	if err != nil {
		t.Fatal(err)
	}
	s.OpenPaths([]string{path, path})
	if len(s.lockedOffice.paths) != 1 || !s.lockedOffice.open {
		t.Fatalf("legacy password queue = %+v", s.lockedOffice)
	}
	s.startLegacyOpen(path, "wrong", true)
	if !s.lockedOffice.open || s.lockedOffice.message == "" || s.ws.Active().Kind != kind.Home {
		t.Fatal("incorrect password should keep the shared dialog open")
	}
	s.startLegacyOpen(path, "tika", true)
	if s.lockedOffice.open || s.activeDocument() == nil {
		t.Fatal("correct password should open the original document")
	}
	output := filepath.Join(t.TempDir(), "secured.docx")
	s.docSave.pick = func(string) (string, error) { return output, nil }
	s.saveActiveDocument(false)
	if _, err := docx.Open(ctx, output); err == nil {
		t.Fatal("converted document lost its opening password")
	}
	if _, err := docx.OpenWithPassword(ctx, output, "tika"); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyExportPDF(t *testing.T) {
	for _, fixture := range []string{
		"legacydoc/testdata/simple.doc",
		"sheet/testdata/biff/SimpleWithFormula.xls",
		"legacyppt/testdata/basic_test_ppt_file.ppt",
	} {
		t.Run(filepath.Ext(fixture), func(t *testing.T) {
			s := newTestShell(t, kind.Home)
			path := filepath.Join("..", "..", "core", fixture)
			s.OpenPaths([]string{path})
			tab := s.ws.Active()
			t.Cleanup(func() { s.releaseXLS(tab) })
			destination := filepath.Join(t.TempDir(), "legacy.pdf")
			s.pdf.output = func(_, _ string, _ bool) (string, error) { return destination, nil }
			menu := s.fileMenuItems()[6].Sub()
			for _, item := range menu {
				if item.Label == "导出为 PDF" && item.Run != nil {
					item.Run()
				}
			}
			data, err := os.ReadFile(destination)
			if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
				t.Fatalf("could not export %s to PDF: %v", path, err)
			}
		})
	}
}

func TestWpsUnknownRecordKeepsKnownCells(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "core", "sheet", "testdata", "biff", "SimpleWithFormula.xls"))
	if err != nil {
		t.Fatal(err)
	}
	container, err := cfb.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	stream, err := container.Stream("Workbook")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(stream)
	if err != nil {
		t.Fatal(err)
	}
	order := binary.LittleEndian
	replaced := false
	for offset := 0; offset+4 <= len(raw); {
		id := order.Uint16(raw[offset:])
		if id == 0x42 {
			order.PutUint16(raw[offset:], 0x7f00)
			replaced = true
			break
		}
		offset += 4 + int(order.Uint16(raw[offset+2:]))
	}
	if !replaced {
		t.Fatal("missing fixture CODEPAGE record")
	}
	var out bytes.Buffer
	if err := cfb.Write(&out, 512, map[string][]byte{"Workbook": raw}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "custom.et")
	if err := os.WriteFile(path, out.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{path})
	tab := s.ws.Active()
	t.Cleanup(func() { s.releaseXLS(tab) })
	if tab.Kind != kind.XLS || !tab.PartialContent || s.activeXLS() == nil {
		t.Fatalf("opening workbook with an unknown record gave %+v", tab)
	}
}

func TestSaveWordAsLegacy(t *testing.T) {
	s := newTestShell(t, kind.Home)
	source, err := filepath.Abs(filepath.Join("..", "..", "core", "legacydoc", "testdata", "simple.doc"))
	if err != nil {
		t.Fatal(err)
	}
	s.OpenPaths([]string{source})
	tab := s.ws.Active()
	view := s.activeDocument()
	output := filepath.Join(t.TempDir(), "output.doc")
	s.docSave.pick = func(string) (string, error) { return output, nil }
	if view == nil || !s.saveWord(tab, view, true, false, false) {
		t.Fatal("Word save-as did not save the .doc")
	}
	if tab.Path != output || tab.Dirty {
		t.Fatalf("tab after save = %+v", tab)
	}
	preview, err := loadVersionPreview(context.Background(), kind.DOC, output, "")
	if err != nil || preview.count == 0 {
		t.Fatalf("preview saved .doc: %v", err)
	}
	s.finishClose(tab)
	s.OpenPaths([]string{output})
	if s.activeDocument() == nil || s.ws.Active().Path != output {
		t.Fatal("GoOffice did not reopen its .doc")
	}
}
