package shell

import (
	"testing"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/icons"
)

// Every command the palette can list gets a real icon, never a placeholder.
func TestPaletteCommandsHaveIcons(t *testing.T) {
	for _, k := range []kind.Kind{kind.DOC, kind.XLS, kind.PPT, kind.PDF} {
		s := newTestShell(t, k)
		for _, cmd := range s.reg.Search("") {
			if cmd.Label == "" {
				continue
			}
			name := paletteCommandIcon(cmd.ID)
			if name == "" || !icons.Has(name) {
				t.Errorf("%v: command %q (%s) has icon %q", k, cmd.ID, cmd.Label, name)
			}
		}
	}
	for _, tool := range homeTools() {
		if !icons.Has(tool.icon) {
			t.Errorf("home tool %q has icon %q", tool.title, tool.icon)
		}
	}
}
