package shell

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTHomeOutlineDropdownRoundTrip(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	at := v.index + 1
	count := len(v.p.Slides)
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.newSlide"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.home.outline"))
	click(t, d, a11y.RoleTextbox, i18n.T("slides.dropdown.home.outline"))

	d.Type("First topic\n- Example\nSecond topic")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if len(v.p.Slides) != count+2 {
		t.Fatalf("outline produced %d slides", len(v.p.Slides))
	}
	path := filepath.Join(t.TempDir(), "outline.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	deck, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if got := pptx.ShapeText(deck.Slides[at].Shapes); !slices.Equal(got, []string{"First topic", "Example"}) {
		t.Fatalf("first slide text = %v", got)
	}
	if got := pptx.ShapeText(deck.Slides[at+1].Shapes); !slices.Equal(got, []string{"Second topic"}) {
		t.Fatalf("second slide text = %v", got)
	}
}
