package shell

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/templates"
)

func TestTemplatesOpenAndSaveAs(t *testing.T) {
	s := newTestShell(t, kind.Home)
	library := templates.All()
	if len(library) != 21 {
		t.Fatalf("template count = %d", len(library))
	}
	for _, tpl := range library {
		t.Run(tpl.Name, func(t *testing.T) {
			original, err := tpl.Read()
			if err != nil {
				t.Fatal(err)
			}
			if err := s.newFromTemplate(tpl); err != nil {
				t.Fatal(err)
			}
			tab := s.ws.Active()
			if tab.Kind != tpl.Kind || tab.Path != "" || tab.Payload == nil {
				t.Fatalf("template tab = %+v", tab)
			}
			path := filepath.Join(t.TempDir(), tpl.Name+tpl.Extension())
			pick := func(string) (string, error) { return path, nil }
			s.docSave.pick, s.pptSave.pick, s.xlsOutput = pick, pick, pick
			s.saveActiveDocument(true)
			if tab.Path != path {
				t.Fatalf("save as: path = %q", tab.Path)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
			s.finishClose(tab)
			s.OpenPaths([]string{path})
			if got := s.ws.Active(); got.Path != path || got.Payload == nil {
				t.Fatalf("reopened template = %+v", got)
			}
			s.finishClose(s.ws.Active())
			after, err := tpl.Read()
			if err != nil || !bytes.Equal(after, original) {
				t.Fatalf("template backing bytes changed: %v", err)
			}
		})
	}
	t.Run("filters", func(t *testing.T) {
		found := templates.Filter(kind.XLS, "财务", "预算")
		if got := fmt.Sprint(found); len(found) != 1 || found[0].Name != "年度预算表" {
			t.Fatalf("filter = %s", got)
		}
	})
}
