package docview

import (
	"testing"
	"time"
)

func TestTypingPreferences(t *testing.T) {
	now := time.Now()
	e := editor("")
	e.TypeWithOptions(`"你好"'世界'`, now, true, true)
	if got := e.Paragraph(at(0, 0)).Text(); got != "“你好”‘世界’" {
		t.Fatalf("quotes = %q", got)
	}
	for _, marker := range []string{"1.", "-"} {
		t.Run(marker, func(t *testing.T) {
			e := editor(marker)
			e.SetCaret(at(0, len(marker)), false)
			e.TypeWithOptions(" ", now, false, true)
			p := e.Paragraph(at(0, 0))
			if p.Text() != "" || p.Props.NumID == 0 {
				t.Fatalf("list text %q, numbering %d", p.Text(), p.Props.NumID)
			}
			if !e.Undo() || e.Paragraph(at(0, 0)).Text() != marker || e.Paragraph(at(0, 0)).Props.NumID != 0 {
				t.Fatal("undo should restore the typed marker")
			}
		})
	}
	e = editor("-")
	e.SetCaret(at(0, 1), false)
	e.TypeWithOptions(` "`, now, false, false)
	if got := e.Paragraph(at(0, 0)).Text(); got != `- "` {
		t.Fatalf("literal text = %q", got)
	}
}
