package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
)

func TestCapturePPTParity(t *testing.T) {
	dir := os.Getenv("ONEPAGE_M4_CAPTURE_DIR")
	if dir == "" {
		t.Skip("explicit offline evidence capture")
	}
	fixture := filepath.Join(dir, "新品发布会.pptx")
	for _, size := range [][2]int{{1400, 900}, {1280, 800}} {
		for _, scene := range []string{"rotated", "guides", "show", "presenter", "photo-context", "table-context"} {
			t.Run(fmt.Sprintf("%s-%dx%d", scene, size[0], size[1]), func(t *testing.T) {
				s := newTestShell(t, kind.PPT)
				p, err := pptx.Open(t.Context(), fixture)
				if err != nil {
					t.Fatal(err)
				}
				v := newPPTDocument(p)
				tab := s.ws.Active()
				tab.Payload = v
				draw := s.Draw
				fixed := time.Unix(1234, 0)
				switch scene {
				case "show", "presenter":
					now := fixed
					state := slideview.NewShow(p.Slides, 0, func() time.Time { return now })
					state.Next()
					now = now.Add(time.Second)
					show := &pptShowState{state: state, presenter: scene == "presenter"}
					draw = func(c *ui.Context) { s.drawPPTShow(c, v, show) }
				case "rotated":
					v.view().Selected = []int{3}
					f := v.view().Frame(3)
					f.Rotation = 30
					v.view().SetFrame(3, f)
				case "guides":
					v.view().Selected = []int{3}
					f := v.view().Frame(3)
					f.X = float64(p.SlideWEMU)/2 - f.W/2 - float64(p.SlideWEMU)*.005
					f.Y = float64(p.SlideHEMU)/2 - f.H/2 - float64(p.SlideHEMU)*.005
					v.view().SetFrame(3, f)
					v.pptPress(f.Center(), 1, false, 1)
					v.pptMove(f.Center().Add(slideview.Point{X: 36000, Y: 20500}), false, false, 1)
					if v.drag.guides.X == nil || v.drag.guides.Y == nil {
						t.Fatal("snap fixture missed slide guides")
					}
				case "photo-context":
					v.goTo(2, false)
					v.view().Selected = []int{4}
					tab.RibbonTab = "ribbon.tab.pictureTools"
				case "table-context":
					v.insertTable(3, 4)
					tab.RibbonTab = "ribbon.tab.tableTools"
				}
				driver := ui.NewDriver(draw, ui.DriverOptions{Width: float32(size[0]), Height: float32(size[1]), Accessibility: true})
				driver.Settle()
				target := filepath.Join(dir, "offscreen-"+t.Name()[len("TestCapturePPTParity/"):]+".png")
				if err := driver.SavePNG(target); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestMeasurePPT(t *testing.T) {
	if os.Getenv("ONEPAGE_M4_MEASURE") != "1" {
		t.Skip("explicit local performance measurement")
	}
	ctx := context.Background()
	name := filepath.Join(t.TempDir(), "50页.pptx")
	v := testPresentation(t)
	for len(v.p.Slides) < 50 {
		v.p.DuplicateSlide(len(v.p.Slides) % 2)
	}
	if err := v.p.Save(ctx, name); err != nil {
		t.Fatal(err)
	}
	var first, drag, animation []time.Duration
	for range 8 {
		before := time.Now()
		parsed, err := pptx.Open(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		w := newPPTDocument(parsed)
		_ = slidepaint.Thumbnail(w.current(), parsed, 800, 450, slidepaint.Opt{})
		first = append(first, time.Since(before))
	}
	area := geom.R(0, 0, 800, 450)
	w, h := slidepaint.SlideSize(v.p)
	scale := min(area.W/w, area.H/h)
	cpu := paint.NewCPU()
	size := geom.Size{W: 800, H: 450}
	var list paint.List
	v.view().Selected = []int{2}
	f := v.view().Frame(2)
	v.pptPress(f.Center(), 1, false, float64(scale))
	for i := range 45 {
		start := time.Now()
		v.pptMove(f.Center().Add(slideview.Point{X: float64(i+1) * 30000}), false, false, float64(scale))
		list.Reset()
		slidepaint.Paint(&list, v.current(), v.p, scale, slidepaint.Opt{Assets: v.images})
		drawPPTOverlays(&list, area, scale, v)
		if err := cpu.Render(&list, size, 1); err != nil {
			t.Fatal(err)
		}
		drag = append(drag, time.Since(start))
	}
	now := time.Unix(1234, 0)
	show := slideview.NewShow(v.p.Slides, 0, func() time.Time { return now })
	show.Next()
	for range 45 {
		before := time.Now()
		now = now.Add(10 * time.Millisecond)
		list.Reset()
		paintShowFrame(&list, v, show, area)
		if err := cpu.Render(&list, size, 1); err != nil {
			t.Fatal(err)
		}
		animation = append(animation, time.Since(before))
	}
	for _, sample := range []struct {
		name   string
		values []time.Duration
	}{{"50-page open and 800×450 first slide", first}, {"object drag and slide raster", drag}, {"play animation and slide raster", animation}} {
		slices.Sort(sample.values)
		n := len(sample.values)
		t.Logf("%s n=%d p50=%s p95=%s max=%s", sample.name, n, sample.values[n/2], sample.values[(95*n+99)/100-1], sample.values[n-1])
	}
}
