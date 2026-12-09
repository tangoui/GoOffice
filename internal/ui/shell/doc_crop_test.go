package shell

import "testing"

func TestCropDragPreservesVisiblePixels(t *testing.T) {
	if got := wordCropDragValue(95, 15); got != "84" {
		t.Fatalf("clamped crop = %s", got)
	}
	if got := wordCropDragValue(-10, 15); got != "0" {
		t.Fatalf("clamped crop = %s", got)
	}
}
