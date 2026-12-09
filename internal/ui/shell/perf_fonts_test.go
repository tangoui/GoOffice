package shell

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
)

var perfFonts = flag.Bool("perf-fonts", false, "report selected faces and cold shaping heap")

func TestPerfFontFaces(t *testing.T) {
	if !*perfFonts {
		t.Skip("set -perf-fonts")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range []string{"Microsoft YaHei", "Segoe UI", "Segoe UI Emoji", NewTangoTheme(false, nil).FontFamily} {
		cmd := exec.CommandContext(t.Context(), binary, "-test.run=^TestPerfFontFaceChild$", "-test.v")
		cmd.Env = append(os.Environ(), "GOOFFICE_PERF_FONT_FACE="+family)
		data, err := cmd.CombinedOutput()
		t.Logf("%s\n%s", family, data)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestPerfFontFaceChild(t *testing.T) {
	family := os.Getenv("GOOFFICE_PERF_FONT_FACE")
	if family == "" {
		t.Skip("font measurement child")
	}
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for _, weight := range []text.Weight{text.Regular, text.Semibold, text.Bold} {
		faces := make(map[*text.Face]bool)
		var values []string
		for _, size := range []float32{12, 13, 16, 20} {
			for _, sample := range []string{"GoOffice", "中文表格样式", "✓ → ©"} {
				shaped := text.Shape(sample, text.Style{FontFamily: family, Weight: weight, Size: size}, text.Options{NoWrap: true})
				addFontFaces(faces, shaped.Glyphs)
				if size == 12 {
					current := make(map[*text.Face]bool)
					addFontFaces(current, shaped.Glyphs)
					values = append(values, fmt.Sprintf("%q %s", sample, formatFontFaces(current)))
				}
			}
		}
		var after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&after)
		t.Logf("weight=%d sizes=4 faces=%s heap_delta=%.2f MiB glyph_mapping=%s", weight,
			formatFontFaces(faces), float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/(1<<20), strings.Join(values, " | "))
	}
}

func addFontFaces(dst map[*text.Face]bool, glyphs []paint.Glyph) {
	for _, g := range glyphs {
		if face, ok := g.Src.(*text.Face); ok {
			dst[face] = true
		}
	}
}

func formatFontFaces(faces map[*text.Face]bool) string {
	count := make(map[string]int)
	for f := range faces {
		count[fmt.Sprintf("%s/%d/italic=%t", f.Family, f.Weight, f.Italic)]++
	}
	names := make([]string, 0, len(count))
	for name, n := range count {
		names = append(names, fmt.Sprintf("%s x%d", name, n))
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}
