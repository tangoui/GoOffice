package sheet

import (
	"strings"
	"testing"
)

func TestWorkbookThemeRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	theme := SetWorkbookTheme{Palette: [6]string{"386A41", "4F6354", "A56B28", "A54752", "467395", "655190"}, MajorFont: "Georgia", MinorFont: "Arial"}
	mustDo(t, w, theme)
	copy := reopenAdvancedWorkbook(t, w)
	color, font := copy.file.Theme.ThemeElements.ClrScheme.Accent1.SrgbClr.Val, copy.file.Theme.ThemeElements.FontScheme.MajorFont.Latin.Typeface
	if color == nil || !strings.EqualFold(*color, "386A41") || font != "Georgia" {
		t.Fatalf("saved theme color = %v, font = %q", color, font)
	}
}
