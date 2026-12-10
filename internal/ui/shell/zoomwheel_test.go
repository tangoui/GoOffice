package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
)

func TestCtrlWheelZoomsDocuments(t *testing.T) {
	cases := []struct {
		name string
		path string
		k    kind.Kind
	}{
		{"pdf", filepath.Join("..", "..", "core", "pdf", "testdata", "simple.pdf"), kind.Home},
		{"sheet", filepath.Join("..", "..", "core", "sheet", "testdata", "basic.xlsx"), kind.Home},
		{"slides", "", kind.PPT},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestShell(t, tc.k)
			d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
			defer d.Runner().Close()
			if tc.path != "" {
				s.OpenPaths([]string{tc.path})
			}
			d.Settle()
			doc := s.ws.Active()
			at := geom.Pt(800, 500)
			d.Click(at) // focus the document
			d.Settle()
			start := doc.Zoom
			for _, mods := range []input.Modifiers{input.ModCtrl, input.ModMeta} {
				d.Inject(input.Scroll{Pos: at, DY: -60, Mods: mods}) // one notch up
				d.Settle()
			}
			if want := start + 2*workspace.ZoomStep; doc.Zoom != want {
				t.Fatalf("zoom after two notches in = %d, want %d", doc.Zoom, want)
			}
			for range 4 { // trackpad: small deltas add up to one step
				d.Inject(input.Scroll{Pos: at, DY: 10, Mods: input.ModCtrl})
			}
			d.Settle()
			if want := start + workspace.ZoomStep; doc.Zoom != want {
				t.Fatalf("zoom after a trackpad step out = %d, want %d", doc.Zoom, want)
			}
		})
	}
}

func TestPPTZoomAboveFitEnlargesAndScrolls(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	v := s.activePPT()
	stage, _ := d.A11yFind(a11y.RoleGroup, i18n.T("slides.stage.slideEditingArea"))
	r := geom.R(stage.Bounds.X, stage.Bounds.Y, stage.Bounds.W, stage.Bounds.H)
	fit, _ := v.stageRect(r, 100)
	big, _ := v.stageRect(r, 200)
	if big.W < fit.W*1.99 || big.W <= r.W {
		t.Fatalf("200%% slide %v vs fit %v in stage %v", big, fit, r)
	}
	s.ws.SetZoom(s.ws.Active().ID, 200)
	d.Settle()
	d.Scroll(geom.Pt(r.X+r.W/2, r.Y+r.H/2), 200)
	d.Inject(input.Scroll{Pos: geom.Pt(r.X+r.W/2, r.Y+r.H/2), DX: 200})
	d.Settle()
	if v.stageScroll <= 0 || v.stageScrollX <= 0 {
		t.Fatalf("enlarged slide did not scroll: %v, %v", v.stageScroll, v.stageScrollX)
	}
}
