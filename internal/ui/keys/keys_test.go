package keys

import "testing"

func TestKeyLabel(t *testing.T) {
	for _, tt := range []struct {
		spec string
		host Platform
		want string
	}{
		{"⌘⇧S", Win, "Ctrl+Shift+S"},
		{"⌘⌥M", Win, "Ctrl+Alt+M"},
		{"⌘K", Mac, "⌘K"},
	} {
		if got := Label(tt.spec, tt.host); got != tt.want {
			t.Errorf("Label(%q, %v) = %q, want %q", tt.spec, tt.host, got, tt.want)
		}
	}
}
