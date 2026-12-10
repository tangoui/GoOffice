package shell

import (
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestPPTFitWidthSpansTheStageAndScrolls(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	// A wide, short window: fitting the window leaves wide side gaps.
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1600, Height: 720, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	v := s.activePPT()
	stage, ok := d.A11yFind(a11y.RoleGroup, i18n.T("slides.stage.slideEditingArea"))
	if !ok {
		t.Fatal("stage missing")
	}
	r := geom.R(stage.Bounds.X, stage.Bounds.Y, stage.Bounds.W, stage.Bounds.H)
	fit, _ := v.stageRect(r, 100)

	click(t, d, a11y.RoleButton, i18n.T("slides.fitWidth"))
	if !v.fitWidth {
		t.Fatal("fit width did not turn on")
	}
	wide, _ := v.stageRect(r, 100)
	if wide.W != r.W-44 || wide.W <= fit.W || wide.H <= r.H-44 {
		t.Fatalf("fit width slide %v in stage %v (fit window %v)", wide, r, fit)
	}

	d.Scroll(geom.Pt(r.X+r.W/2, r.Y+r.H/2), 120)
	scrolled, _ := v.stageRect(r, 100)
	if v.stageScroll <= 0 || scrolled.Y >= wide.Y {
		t.Fatalf("wheel did not scroll: scroll %v, y %v -> %v", v.stageScroll, wide.Y, scrolled.Y)
	}
	d.Scroll(geom.Pt(r.X+r.W/2, r.Y+r.H/2), 100000)
	bottom, _ := v.stageRect(r, 100)
	if bottom.Bottom() != r.Bottom()-22 {
		t.Fatalf("scroll did not stop at the slide's bottom: %v in %v", bottom, r)
	}

	if err := s.reg.Run("p:view:fit"); err != nil {
		t.Fatal(err)
	}
	if v.fitWidth || v.stageScroll != 0 {
		t.Fatal("fit window did not leave fit width")
	}
}
