package shell

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
)

func TestPPTRibbonTextAnimation(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	v.current().Timing = nil
	shape := &pptx.SpShape{Name: "Build text", Xfrm: v.fraction(.35, .32, .45, .35),
		Text: &dml.TextBody{Paras: []dml.Para{
			{Runs: []dml.Run{{Text: "First paragraph", SizeHundredthPt: 2400}}},
			{Runs: []dml.Run{{Text: "Second paragraph", SizeHundredthPt: 2400}}},
		}}}
	v.view().Add(shape)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.animations"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.appear"))
	for _, option := range []struct {
		key   string
		build pptx.TextBuild
	}{{"byWord", pptx.TextByWord}, {"byLetter", pptx.TextByLetter}, {"byParagraph", pptx.TextByParagraph}} {
		click(t, d, a11y.RoleButton, i18n.T("slides.parity.textAnimation"))
		click(t, d, a11y.RoleMenuItem, i18n.T("slides.parity."+option.key))
		if got := v.animation()[0].TextBuild; got != option.build {
			t.Fatalf("text build = %q, want %q", got, option.build)
		}
		for _, effect := range v.animation() {
			if effect.Shape != shape.ID {
				t.Fatalf("animation targets shape %d", effect.Shape)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "text.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	deck, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1234, 0)
	show := slideview.NewShow(deck.Slides, 0, func() time.Time { return now })
	slide := deck.Slides[0]
	var painted []string
	draw := func(c *ui.Context) {
		ui.Div(c, layout.Grow(1)).Paint(func(list *paint.List, _ geom.Rect) {
			slidepaint.Paint(list, slide, deck, 1, slidepaint.Opt{
				Object: func(id int) slidepaint.ObjectFrame { return slidepaint.ObjectFrame{Text: show.Object(id).Text} },
				DrawText: func(target slidepaint.PaintTarget, span slidepaint.TextSpan) {
					painted = append(painted, span.Text)
					slidepaint.DrawText(target, span)
				},
			})
		})
	}
	presentation := ui.NewDriver(draw, ui.DriverOptions{Width: 1000, Height: 650})
	render := func(first, second bool) {
		t.Helper()
		painted = nil
		presentation.Settle()
		if slices.Contains(painted, "First paragraph") != first || slices.Contains(painted, "Second paragraph") != second {
			t.Fatalf("display list text = %q, want first=%v second=%v", painted, first, second)
		}
	}
	render(false, false)
	show.Next()
	render(true, false)
	if dir := os.Getenv("ONEPAGE_PPT_WPS_CAPTURE_DIR"); dir != "" {
		if err := presentation.SavePNG(filepath.Join(dir, "text-animation.png")); err != nil {
			t.Fatal(err)
		}
	}
	show.Next()
	render(true, true)
}
