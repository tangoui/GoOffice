package kind

import "testing"

func TestFromPath(t *testing.T) {
	for _, tt := range []struct {
		path string
		kind Kind
		ok   bool
	}{
		{"a.PDF", PDF, true}, {"b.xlsx", XLS, true}, {"b.xlsm", XLS, true}, {"b.csv", XLS, true},
		{"c.docx", DOC, true}, {"d.pptx", PPT, true}, {"e.txt", Home, false}, {"noext", Home, false},
	} {
		t.Run(tt.path, func(t *testing.T) {
			if got, ok := FromPath(tt.path); got != tt.kind || ok != tt.ok {
				t.Errorf("FromPath(%q) = (%v, %v), want (%v, %v)", tt.path, got, ok, tt.kind, tt.ok)
			}
		})
	}
}
