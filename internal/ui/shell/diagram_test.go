package shell

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/diagram"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
)

func TestMindCanvasKeyboard(t *testing.T) {
	s := newTestShell(t, kind.Home)
	tab := s.newDiagram(kind.Mind)
	v := s.activeDiagram()
	d := driverFor(s)
	click(t, d, a11y.RoleGroup, i18n.T("addons.diagramCanvas"))
	d.Key(input.KeyEnter, input.ModShift)
	d.Key(input.KeyEnter, 0)
	if len(v.model.Nodes) != 3 || v.model.Nodes[1].Parent != v.model.Nodes[2].Parent {
		t.Fatalf("keyboard did not add two siblings: %+v", v.model.Nodes)
	}
	click(t, d, a11y.RoleButton, v.model.Nodes[0].Label)
	if v.selected != v.model.Nodes[0].ID {
		t.Fatalf("node list did not select root: selected=%d\n%s", v.selected, d.AccessibilityTree().Dump())
	}
	click(t, d, a11y.RoleButton, i18n.T("addons.collapseExpand"))
	if len(v.layout().Nodes) != 1 || !tab.Dirty {
		t.Fatalf("the root did not collapse: selected=%d, nodes=%v\n%s", v.selected, v.model.Nodes, d.AccessibilityTree().Dump())
	}
}

func TestDiagramDocumentLifecycle(t *testing.T) {
	s := newTestShell(t, kind.Home)
	for _, k := range []kind.Kind{kind.Flow, kind.Mind} {
		tab := s.newDiagram(k)
		v := tab.Payload.(*diagramDocument)
		v.add(tab, diagram.Process, false)
		path := filepath.Join(t.TempDir(), "sample"+diagramExtension(k))
		s.diagramOutput = func(_, _, _ string) (string, error) { return path, nil }
		if !s.canSaveDocument() || !s.saveDiagram(tab, v, false) || tab.Dirty {
			t.Fatalf("diagram did not save: %+v", tab)
		}
		s.close(tab.ID)
		s.OpenPaths([]string{path, path})
		opened := s.ws.Active()
		if opened.Kind != k || len(s.ws.Docs()) != 2 || len(s.st.Recents(k)) != 1 {
			t.Fatalf("diagram open or recent failed: %+v", opened)
		}
		pdf := path + ".pdf"
		if _, err := s.writeOfficePDFDocument(context.Background(), opened, pdf); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(pdf)
		if err != nil || len(raw) < 5 || string(raw[:5]) != "%PDF-" {
			t.Fatalf("invalid PDF: %v", err)
		}
		var target *workspace.Doc
		if k == kind.Flow {
			target = s.ws.New(kind.DOC)
			target.Payload = newWordDocument()
		} else {
			target = s.ws.New(kind.PPT)
			target.Payload = newPPTDocument(pptx.New())
		}
		s.ws.Activate(opened.ID)
		if !s.insertDiagram(opened.Payload.(*diagramDocument), target) || !target.Dirty {
			t.Fatalf("diagram did not insert into %s", target.Kind.Label())
		}
		s.ws.ForceClose(target.ID)
		s.close(opened.ID)
	}
}

func TestDiagramPNG(t *testing.T) {
	s := newTestShell(t, kind.Home)
	tab := s.newDiagram(kind.Flow)
	v := tab.Payload.(*diagramDocument)
	v.add(tab, diagram.Decision, false)
	path := filepath.Join(t.TempDir(), "diagram.png")
	s.diagramOutput = func(_, _, _ string) (string, error) { return path, nil }
	s.exportDiagram(tab, v, ".png")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	im, err := png.Decode(file)
	if err != nil || im.Bounds().Dx() < 560 {
		t.Fatalf("invalid PNG: %v", err)
	}
}
