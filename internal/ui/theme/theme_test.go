package theme

import (
	"image/color"
	"testing"

	"onepage-office/internal/core/kind"
)

func TestPaletteValues(t *testing.T) {
	for _, tt := range []struct {
		name string
		got  color.NRGBA
		want color.NRGBA
	}{
		{"Light accent", Light().Accent, color.NRGBA{R: 0x5d, G: 0x87, B: 0xff, A: 0xff}},
		{"Dark PDF", Dark().PDF, color.NRGBA{R: 0xff, G: 0x6b, B: 0x70, A: 0xff}},
		{"Light XLS soft", Light().KindSoft(kind.XLS), color.NRGBA{R: 228, G: 243, B: 235, A: 0xff}},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}
