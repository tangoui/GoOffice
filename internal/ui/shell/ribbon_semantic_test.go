package shell

import (
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
)

// ribbonSemanticModel exposes the same read API before and after reopening.
type ribbonSemanticModel struct {
	word *docx.Document
	book *sheet.Workbook
	deck *pptx.Presentation
}

type ribbonSemanticCase struct {
	tab, button string
	path        []string
	occurrence  int
	setup       func(*testing.T, *Shell)
	clipboard   func(*Shell) string
	fill        func(*testing.T, *ui.Driver)
	confirm     string
	cancel      string
	submit      func(*testing.T, *ui.Driver, bool)
	check       func(*testing.T, ribbonSemanticModel)
	checkUI     func(*testing.T, *Shell, *ui.Driver)
	checkCancel func(*testing.T, *Shell)
}

func semanticCase(tab, button string, path ...string) ribbonSemanticCase {
	return ribbonSemanticCase{tab: "ribbon.tab." + tab, button: button, path: path}
}

func runRibbonSemantic(t *testing.T, k kind.Kind, cases []ribbonSemanticCase) {
	t.Helper()
	locale := i18n.Locale()
	i18n.SetLocale("zh-CN")
	t.Cleanup(func() { i18n.SetLocale(locale) })
	names := make(map[string]bool)
	for _, tc := range cases {
		if tc.check == nil && tc.checkUI == nil {
			t.Fatalf("semantic assertion missing for %q", tc.button)
		}
		group := "B"
		if tc.fill != nil {
			group = "A"
		}
		components := append([]string{i18n.T(tc.tab), tc.button}, tc.path...)
		name := group + "/" + strings.Join(components, "/")
		if tc.occurrence > 0 {
			name += fmt.Sprintf(" [%d]", tc.occurrence+1)
		}
		if names[name] {
			t.Fatalf("duplicate semantic case %q", name)
		}
		names[name] = true
		t.Run(name, func(t *testing.T) {
			if tc.fill != nil {
				t.Run("cancel", func(t *testing.T) { exerciseRibbonSemantic(t, k, tc, false) })
			}
			t.Run("save-reopen", func(t *testing.T) { exerciseRibbonSemantic(t, k, tc, true) })
		})
	}
}

func exerciseRibbonSemantic(t *testing.T, k kind.Kind, tc ribbonSemanticCase, apply bool) {
	t.Helper()
	a := &ribbonAudit{t: t, kind: k, dir: t.TempDir()}
	a.preparePicture()
	s := a.fixture(tc.tab)
	defer s.closeRibbonAuditFixture()
	var steps []ribbonAuditStep
	for _, label := range tc.path {
		steps = append(steps, ribbonAuditStep{label: label})
	}
	control := ribbonAuditControl{label: tc.button, occurrence: tc.occurrence}
	for _, tab := range s.wordTabs(s.ws.Active()) {
		if tab.Name != tc.tab {
			continue
		}
		for _, it := range ribbonAuditControls(k, tab.Items) {
			if it.label == tc.button && it.occurrence == tc.occurrence {
				control = it
				break
			}
		}
	}
	a.prepareContext(s, tc.tab, control, steps)
	if tc.setup != nil {
		tc.setup(t, s)
	}
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1920, Height: 1000, Scale: .25, Accessibility: true})
	defer d.Runner().Close()
	clipboard := "Audit clipboard"
	if tc.clipboard != nil {
		clipboard = tc.clipboard(s)
	}
	d.SetClipboard(clipboard)
	d.Settle()
	tab, ok := d.A11yFind(a11y.RoleTab, i18n.T(tc.tab))
	if !ok {
		t.Fatalf("tab %q unavailable", i18n.T(tc.tab))
	}
	d.Click(center(tab.Bounds))
	trigger := ribbonAuditButton(d, control, tab.Bounds.Y+tab.Bounds.H)
	if trigger == nil || trigger.States.Has(a11y.Disabled) {
		t.Fatalf("ribbon button %q unavailable", tc.button)
	}
	var before map[string]uint32
	var err error
	if !apply || tc.check == nil {
		before, err = a.snapshot(s)
		if err != nil {
			t.Fatal(err)
		}
	}
	semanticMenuPath(t, d, trigger, tc.path)

	if tc.fill != nil {
		tc.fill(t, d)
		if tc.submit != nil {
			tc.submit(t, d, apply)
		} else {
			label := tc.confirm
			if label == "" {
				label = i18n.T("sheet.advanced.ok")
			}
			if !apply {
				label = tc.cancel
				if label == "" {
					label = i18n.T("pdf.print.cancel")
				}
			}
			semanticDialogButton(t, d, label)
		}
		d.Frame()
		if !apply {
			if tc.checkCancel != nil {
				tc.checkCancel(t, s)
			}
			after, err := a.snapshot(s)
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(before, after) {
				t.Fatal("cancel changed saved document")
			}
			return
		}
	}

	if tc.checkUI != nil {
		tc.checkUI(t, s, d)
	}
	if tc.check == nil {
		after, err := a.snapshot(s)
		if err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(before, after) {
			t.Fatal("view command changed the saved document")
		}
		return
	}

	var live ribbonSemanticModel
	switch k {
	case kind.DOC:
		live.word = s.activeDocument().editor.Document
	case kind.XLS:
		live.book = s.activeXLS().book
	case kind.PPT:
		live.deck = s.activePPT().p
	}
	tc.check(t, live)
	if t.Failed() {
		return
	}

	var reopened ribbonSemanticModel
	switch k {
	case kind.DOC:
		path := filepath.Join(a.dir, "result.docx")
		if err := live.word.Save(t.Context(), path); err != nil {
			t.Fatal(err)
		}
		reopened.word, err = docx.Open(t.Context(), path)
	case kind.XLS:
		path := filepath.Join(a.dir, "result.xlsx")
		if err := live.book.Save(t.Context(), path); err != nil {
			t.Fatal(err)
		}
		reopened.book, err = sheet.Open(t.Context(), path)
		if reopened.book != nil {
			defer reopened.book.Close()
		}
	case kind.PPT:
		path := filepath.Join(a.dir, "result.pptx")
		if err := live.deck.Save(t.Context(), path); err != nil {
			t.Fatal(err)
		}
		reopened.deck, err = pptx.Open(t.Context(), path)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Run("reopened-model", func(t *testing.T) { tc.check(t, reopened) })
}

func semanticMenuPath(t *testing.T, d *ui.Driver, trigger *a11y.Node, path []string) {
	t.Helper()
	before := ribbonAuditNodes(d)
	d.Click(center(trigger.Bounds))
	if len(path) == 0 {
		return
	}
	nodes := ribbonAuditOptions(d, before, 0)
	for index, label := range path {
		var target *a11y.Node
		var labels []string
		var pattern *regexp.Regexp
		if strings.HasPrefix(label, "pattern:") {
			pattern = regexp.MustCompile(strings.TrimPrefix(label, "pattern:"))
		}
		for _, node := range nodes {
			labels = append(labels, node.Name)
			if target == nil && (node.Name == label || pattern != nil && pattern.MatchString(node.Name)) {
				target = node
			}
		}
		if target == nil || target.States.Has(a11y.Disabled) {
			t.Fatalf("menu item %q unavailable in %v", label, labels)
		}
		if index == len(path)-1 {
			d.Click(center(target.Bounds))
			return
		}
		if target.States.Has(a11y.HasPopup) {
			d.Move(center(target.Bounds))
			d.Settle()
			node := d.AccessibilityTree().Node(target.ID)
			if node == nil || node.Controls == 0 {
				t.Fatalf("submenu %q did not open", label)
			}
			nodes = ribbonAuditOptions(d, nil, node.Controls)
		} else {
			before = ribbonAuditNodes(d)
			d.Click(center(target.Bounds))
			nodes = ribbonAuditOptions(d, before, 0)
		}
	}
}

func semanticDialogButton(t *testing.T, d *ui.Driver, label string) {
	t.Helper()
	for _, n := range d.A11yFindAll(a11y.RoleButton, label) {
		if !n.States.Has(a11y.Disabled) && d.AccessibilityTree().Ancestor(n.ID, a11y.RoleDialog) != nil {
			d.Click(center(n.Bounds))
			return
		}
	}
	click(t, d, a11y.RoleButton, label)
}

func semanticType(t *testing.T, d *ui.Driver, label, value string) {
	t.Helper()
	click(t, d, a11y.RoleTextbox, label)
	mod := input.ModCtrl
	if runtime.GOOS == "darwin" {
		mod = input.ModMeta
	}
	d.Key(input.KeyA, mod)
	d.Type(value)
	d.Settle()
}

func semanticEqual[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func semanticNear(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > 1e-8 {
		t.Errorf("%s = %g, want %g", name, got, want)
	}
}
