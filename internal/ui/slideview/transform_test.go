package slideview

import (
	"math"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestHitTestRotated(t *testing.T) {
	f := Frame{X: 10, Y: 20, W: 80, H: 30, Rotation: 45}
	if !f.Contains(f.World(Point{70, 18})) || f.Contains(f.World(Point{85, 18})) {
		t.Fatal("rotated hit test used the axis-aligned bounds")
	}
}

func TestResizeRotatedObject(t *testing.T) {
	f := Frame{X: 125, Y: 75, W: 100, H: 50, Rotation: 30}
	anchor := f.World(Point{})
	want := f.World(Point{140, 90})
	out := Resize(f, Handle{1, 1}, want, false, Point{2, 2})
	if distance(out.World(Point{}), anchor) > 1e-8 || distance(out.World(Point{out.W, out.H}), want) > 1e-8 {
		t.Fatalf("resize did not preserve the anchor or reach the target: %+v", out)
	}
	got := Resize(f, Handle{1, 1}, want, true, Point{2, 2})
	if distance(got.World(Point{}), anchor) > 1e-8 || math.Abs(got.W/got.H-2) > 1e-8 {
		t.Fatalf("proportional resize moved its anchor: %+v", got)
	}
}

func TestRotateSnap(t *testing.T) {
	f := Frame{W: 100, H: 100}
	if got := Rotate(f, Point{80, 10}, true); got != 30 {
		t.Fatalf("rotation %v, want 30", got)
	}
}

func TestSmartGuidesSnap(t *testing.T) {
	g := Snap(Frame{X: 97, Y: 98, W: 100, H: 100}, []Frame{{X: 200, Y: 100, W: 100, H: 100}}, 1000, 1000)
	if g.DX != 3 || g.DY != 2 {
		t.Fatalf("snap %+v", g)
	}
	g = Snap(Frame{X: 379, Y: 700, W: 83, H: 100}, []Frame{{X: 100, Y: 700, W: 100, H: 100}, {X: 240, Y: 700, W: 100, H: 100}}, 1000, 1000)
	if g.DX != 1 || g.X == nil || !g.X.Spacing {
		t.Fatalf("equal spacing %+v", g)
	}
}

func TestAlignDistribute(t *testing.T) {
	v := testView(10, 90, 210)
	v.Selected = []int{2, 3, 4}
	v.Align("distH")
	if got := v.Frame(3).X; got != 110 {
		t.Fatalf("middle x=%v", got)
	}
	v.Align("right")
	for _, id := range v.Selected {
		if v.Frame(id).X != 210 {
			t.Fatalf("shape %v not aligned", id)
		}
	}
}

func TestGroupMoveAndEnter(t *testing.T) {
	v := testView(10, 90)
	v.Selected = []int{2, 3}
	if !v.Group() {
		t.Fatal("unable to group")
	}
	id := v.Selected[0]
	v.Move(Point{15, 20})
	if !v.EnterGroup(id) || v.Hit(Point{30, 27}) != 2 || v.Hit(Point{110, 27}) != 3 {
		t.Fatal("group positions did not travel with the group")
	}
	v.Selected = []int{2}
	v.Move(Point{5, 0})
	v.ExitGroup()
	if !v.Ungroup() || v.Frame(2).X != 30 || v.Frame(3).X != 105 {
		t.Fatalf("ungroup did not retain offsets: %+v", v.Slide.Shapes)
	}
}

func TestUndoTransforms(t *testing.T) {
	v := testView(20)
	v.Selected = []int{2}
	v.Move(Point{3, 8})
	if !v.Undo() || v.Frame(2).X != 20 || !v.Redo() || v.Frame(2).X != 23 {
		t.Fatal("cannot restore shape transformation")
	}
}

func testView(xs ...int64) *View {
	s := &pptx.Slide{}
	for i, x := range xs {
		s.AddShape(&pptx.SpShape{ID: i + 2, Xfrm: dml.Xfrm{OffX: x, ExtCX: 30, ExtCY: 20}, Geom: "rect"})
	}
	return New(s, 1000, 1000)
}

func distance(a, b Point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }
