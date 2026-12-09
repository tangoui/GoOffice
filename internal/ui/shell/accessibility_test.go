package shell

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"
	tangoTheme "github.com/tangoui/tango/ui/theme"

	"gooffice/internal/core/kind"
)

func TestAllControlsHaveAccessibleNames(t *testing.T) {
	cases := []struct {
		name string
		path string
	}{
		{"home", ""},
		{"PDF", "pdf/testdata/simple.pdf"},
		{"word", "ooxml/testdata/basic.docx"},
		{"sheet", "sheet/testdata/basic.xlsx"},
		{"slides", "ooxml/testdata/basic.pptx"},
	}
	for _, example := range cases {
		t.Run(example.name, func(t *testing.T) {
			s := newTestShell(t, kind.Home)
			if example.path != "" {
				s.OpenPaths([]string{filepath.Join("..", "..", "core", example.path)})
			}
			d := driverFor(s)
			for _, n := range d.AccessibilityTree().Nodes() {
				if n.Role.Interactive() && strings.TrimSpace(n.Name) == "" {
					t.Errorf("unnamed %s at %v", n.Role, n.Bounds)
				}
			}
		})
	}
}

func TestKeyboardReachesAllRibbonCommands(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{filepath.Join("..", "..", "core", "pdf", "testdata", "simple.pdf")})
	d := driverFor(s)
	d.Key(input.KeyAltLeft, input.ModAlt)
	var shortcuts = make(map[string]bool)
	for _, n := range d.AccessibilityTree().Nodes() {
		if n.Role != a11y.RoleButton || n.Bounds.Y < 76 || n.Bounds.Y >= 162 || !n.States.Has(a11y.Focusable) {
			continue
		}
		if len(n.Shortcut) != 2 || shortcuts[n.Shortcut] {
			t.Errorf("%s has missing or duplicate keyboard hint %q", n.Name, n.Shortcut)
		}
		shortcuts[n.Shortcut] = true
	}
	hand, ok := d.A11yFind(a11y.RoleButton, "抓手")
	if !ok || len(hand.Shortcut) != 2 {
		t.Fatal("hand tool has no keyboard hint")
	}
	keys := []input.Key{input.Key0, input.Key1, input.Key2, input.Key3, input.Key4, input.Key5, input.Key6, input.Key7, input.Key8, input.Key9}
	for _, digit := range hand.Shortcut {
		d.Key(keys[digit-'0'], 0)
	}
	if got := pdfTool(s.activePDF()); got != "hand" {
		t.Errorf("the typed hint selected tool %q, want hand", got)
	}
}

func TestHighContrastPalette(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.SetTheme("highContrast")
	p := s.palette()
	for _, pair := range []struct {
		name  string
		ratio float64
	}{
		{"secondary text", tangoTheme.ContrastRatio(p.Ink3, p.Panel)},
		{"selection text", tangoTheme.ContrastRatio(p.OnAccent, p.Accent)},
		{"document text", tangoTheme.ContrastRatio(p.PaperInk, p.Paper)},
	} {
		if pair.ratio < 7 {
			t.Errorf("%s contrast %0.2f, want at least 7:1", pair.name, pair.ratio)
		}
	}
}

func TestDocumentContentIsAccessible(t *testing.T) {
	for _, example := range []struct {
		file, content string
		role          a11y.Role
	}{
		{"pdf/testdata/simple.pdf", "GoOffice", a11y.RoleParagraph},
		{"ooxml/testdata/basic.docx", "Heading", a11y.RoleParagraph},
		{"sheet/testdata/basic.xlsx", "A1", a11y.RoleCell},
		{"ooxml/testdata/basic.pptx", "Quarterly update", a11y.RoleParagraph},
	} {
		t.Run(example.file, func(t *testing.T) {
			s := newTestShell(t, kind.Home)
			s.OpenPaths([]string{filepath.Join("..", "..", "core", example.file)})
			d := driverFor(s)
			for _, n := range d.AccessibilityTree().Nodes() {
				if n.Role == example.role && strings.Contains(strings.ToLower(n.Name+" "+n.Value), strings.ToLower(example.content)) {
					return
				}
			}
			t.Errorf("missing %s with %q", example.role, example.content)
		})
	}
}

func TestKeyboardPointerDrawsPDFRectangle(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{filepath.Join("..", "..", "core", "pdf", "testdata", "simple.pdf")})
	v := s.activePDF()
	s.setPDFTool(v, "rect")
	d := driverFor(s)
	s.BindRunner(d.Runner())
	d.Key(input.KeyF8, input.ModCtrl|input.ModShift)
	d.Key(input.KeySpace, 0)
	d.Key(input.KeyRight, 0)
	d.Key(input.KeyDown, 0)
	d.Key(input.KeySpace, 0)
	d.Key(input.KeyEscape, 0)
	if !v.Session.Dirty() {
		t.Fatal("keyboard pointer did not draw a document annotation")
	}
}

func TestSettingsKeyboardFocusStaysInDialog(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.openSettings(0)
	d := driverFor(s)
	for _, expected := range []string{"关闭", "常规", "外观"} {
		d.Key(input.KeyTab, 0)
		n := d.A11yFocused()
		if n == nil || n.Name != expected || d.AccessibilityTree().Ancestor(n.ID, a11y.RoleDialog) == nil {
			t.Fatalf("focus after Tab = %v, want %q inside the dialog", n, expected)
		}
	}
	d.Key(input.KeyEscape, 0)
	if s.settingsOpen {
		t.Error("Escape did not close Settings")
	}
}
