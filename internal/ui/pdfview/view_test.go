package pdfview

import (
	"math"
	"reflect"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

var a4 = [2]float64{595.2755905511812, 841.8897637795277}

func TestComputeSingle(t *testing.T) {
	layout := Compute([][2]float64{a4, {420, 297}}, []int{0, 90}, 100, false, 1000)
	first, second := layout.Pages[0], layout.Pages[1]
	if first.X != 200 || first.Y != 24 || first.W != 600 || first.Index != 0 {
		t.Fatalf("first page = %+v", first)
	}
	if second.X != (1000-second.W)/2 || second.Y != first.Y+first.H+18 || second.Rotation != 90 {
		t.Fatalf("second page = %+v", second)
	}
	if layout.Width != 1000 || layout.Height != second.Y+second.H+40 {
		t.Fatalf("layout bounds = %v x %v", layout.Width, layout.Height)
	}
}

func TestComputeDual(t *testing.T) {
	sizes := [][2]float64{a4, a4, a4}
	layout := Compute(sizes, nil, 100, true, 1000)
	first, second, third := layout.Pages[0], layout.Pages[1], layout.Pages[2]
	if first.W != 360 || first.X != 131 || first.Y != second.Y || second.X != first.X+first.W+18 {
		t.Fatalf("first row = %+v %+v", first, second)
	}
	if third.X != 320 || third.Y != first.Y+first.H+18 {
		t.Fatalf("last page = %+v", third)
	}
	layout = Compute(sizes, nil, 100, true, 700)
	if layout.Pages[1].Y <= layout.Pages[0].Y {
		t.Fatal("two pages did not wrap when the viewport was narrow")
	}
}

func TestVisible(t *testing.T) {
	layout := Compute([][2]float64{a4, a4, a4, a4, a4, a4}, nil, 100, false, 1000)
	if got := layout.Visible(layout.Pages[2].Y+100, 200, 1); !reflect.DeepEqual(got, []int{1, 2, 3}) {
		t.Fatalf("visible pages = %v", got)
	}
	if got := layout.Visible(0, 15, 1); len(got) != 0 {
		t.Fatalf("top padding includes pages %v", got)
	}
	dual := Compute([][2]float64{a4, {100, 100}, a4, a4}, nil, 100, true, 1000)
	if got := dual.Visible(dual.Pages[0].Y+200, 100, 0); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("short page should be outside viewport, got %v", got)
	}
}

func TestPageAtRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		rotation int
		x, y     float64
	}{{0, 100, 210}, {90, 210, 300}, {180, 300, 390}, {270, 390, 100}} {
		layout := Compute([][2]float64{{400, 600}}, []int{tc.rotation}, 100, false, 1000)
		box := layout.Pages[0]
		point := geom.Pt(box.X+box.W*.25, box.Y+box.H*.35)
		page, local, ok := layout.PageAt(point)
		if !ok || page != 0 || math.Abs(local.X-tc.x) > .01 || math.Abs(local.Y-tc.y) > .01 {
			t.Fatalf("rotation %d: PageAt = %d, %+v, %t", tc.rotation, page, local, ok)
		}
		got := ToView(box, local)
		if abs(got.X-point.X) > .5 || abs(got.Y-point.Y) > .5 {
			t.Fatalf("rotation %d: round trip %+v, want %+v", tc.rotation, got, point)
		}
	}
}

func TestFitWidth(t *testing.T) {
	if got := FitWidth(1000); got != 150 {
		t.Errorf("FitWidth = %d%%, want 150%%", got)
	}
	if got := FitPage(1000, 900); got != 90 {
		t.Errorf("FitPage = %d%%, want 90%%", got)
	}
}

func abs(v float32) float64 { return math.Abs(float64(v)) }
