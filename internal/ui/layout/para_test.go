package layout

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
)

type fakeShaper struct{}

func (fakeShaper) Shape(text []rune, _ FontSpec, sizePt float64) []Glyph {
	glyphs := make([]Glyph, len(text))
	for i, r := range text {
		glyphs[i] = Glyph{Rune: r, Advance: sizePt, Cluster: i}
	}
	return glyphs
}

func testPara(text string) Para {
	return Para{Runs: []Run{{Text: text, SizePt: 10}}}
}

func lineTexts(box ParaBox) []string {
	text := []rune(box.Runs[0].Text)
	lines := make([]string, len(box.Lines))
	for i, line := range box.Lines {
		lines[i] = string(text[line.Start:line.End])
	}
	return lines
}

func assertLines(t *testing.T, text string, width float64, want ...string) {
	t.Helper()
	got := lineTexts(LayoutPara(testPara(text), width, fakeShaper{}))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
}

func TestGreedyBreak(t *testing.T) {
	assertLines(t, "abc def ghi", 70, "abc def", "ghi")
	assertLines(t, "abc de fghi", 70, "abc de", "fghi")
	assertLines(t, "abc\n\ndef\n", 140, "abc", "", "def", "")
	assertLines(t, "会员abc系统", 40, "会员", "abc系", "统")
}

func TestCJKKinsoku(t *testing.T) {
	assertLines(t, "甲乙丙，丁", 30, "甲乙", "丙，丁")
	assertLines(t, "甲乙（丙丁", 30, "甲乙", "（丙丁")
}

func TestJustifyDistributes(t *testing.T) {
	p := testPara("甲乙丙，丁")
	p.Props.Align = AlignJustify
	box := LayoutPara(p, 30, fakeShaper{})
	if first := box.Lines[0]; first.Width != 30 || box.CaretRect(1).X != 20 {
		t.Fatalf("justified text measures %v and caret at %v", first.Width, box.CaretRect(1).X)
	}
	if last := box.Lines[1]; last.Width != 30 {
		t.Fatalf("last line width = %v", last.Width)
	}
	p.Runs[0].Text = "甲乙（丙"
	box = LayoutPara(p, 30, fakeShaper{})
	if last := box.Lines[1]; last.Width != 20 || last.X != 0 {
		t.Fatalf("last line = %+v", last)
	}
}

func TestIndentsAndSpacing(t *testing.T) {
	p := testPara("甲乙丙丁戊")
	p.Props = ParaProps{
		LeftIndent: 20, RightIndent: 10, FirstIndent: -10, SpaceBefore: 5, SpaceAfter: 7,
		LineRule: LineExact, LineSpacing: 12,
	}
	box := LayoutPara(p, 50, fakeShaper{})
	if len(box.Lines) != 2 || box.Lines[0].X != 10 || box.Lines[1].X != 20 ||
		box.Lines[0].Y != 5 || box.Lines[1].Y != 17 || box.Height != 36 {
		t.Fatalf("paragraph = %+v", box)
	}
	for _, test := range []struct {
		align Align
		x     float64
	}{{AlignLeft, 10}, {AlignCenter, 20}, {AlignRight, 30}} {
		p.Runs[0].Text = "甲"
		p.Props.Align = test.align
		if x := LayoutPara(p, 50, fakeShaper{}).Lines[0].X; x != test.x {
			t.Errorf("%s alignment x = %v, want %v", test.align, x, test.x)
		}
	}
}

func TestLineSpacingModes(t *testing.T) {
	for _, test := range []struct {
		rule        LineRule
		value, want float64
	}{
		{LineMultiple, 1.5, 15}, {LineAtLeast, 5, 10},
		{LineAtLeast, 14, 14}, {LineExact, 6, 6},
	} {
		p := testPara("甲乙")
		p.Props.LineRule, p.Props.LineSpacing = test.rule, test.value
		got := LayoutPara(p, 10, fakeShaper{})
		if got.Height != 2*test.want || got.Lines[1].Y != test.want {
			t.Errorf("%s %v: height %v, next line y %v", test.rule, test.value, got.Height, got.Lines[1].Y)
		}
	}
}

func TestLongWordBreaks(t *testing.T) {
	url := "https://example.test/" + strings.Repeat("long", 90)
	box := LayoutPara(testPara(url), 70, fakeShaper{})
	for _, line := range box.Lines {
		if line.Width > 70 || line.Start == line.End {
			t.Fatalf("overflow or empty line: %+v", line)
		}
	}
	if end := box.Lines[len(box.Lines)-1].End; end != len(url) {
		t.Fatalf("laid out %d of %d runes", end, len(url))
	}
	assertLines(t, "abcde", 20, "ab", "cd", "e")
}

func TestHitTestCaretRoundTrip(t *testing.T) {
	p := testPara("甲乙丙\n丁\t戊")
	p.Props.TabStops = []float64{25}
	box := LayoutPara(p, 26, fakeShaper{})
	for i := 0; i <= len([]rune(p.Runs[0].Text)); i++ {
		r := box.CaretRect(i)
		if got := box.HitTest(r.X, r.Y+r.H/2); got != i {
			t.Errorf("offset %d via %+v hit %d", i, r, got)
		}
	}
}

func TestTabsAndBaseline(t *testing.T) {
	p := Para{
		Runs:  []Run{{Text: "a\t", SizePt: 10}, {Text: "²", SizePt: 10, Vertical: Superscript}, {Text: "x", SizePt: 10, Vertical: Subscript}},
		Props: ParaProps{TabStops: []float64{25}, DefaultTab: 30},
	}
	box := LayoutPara(p, 100, fakeShaper{})
	spans := box.Lines[0].Spans
	if box.CaretRect(2).X != 25 || len(spans) != 3 || spans[1].Rise <= 0 || spans[2].Rise >= 0 || spans[1].SizePt >= 10 {
		t.Fatalf("tab/caret = %+v, spans = %+v", box.CaretRect(2), spans)
	}
}

func TestListNumbering(t *testing.T) {
	n := &docx.Numbering{
		Instances: map[int]int{1: 0, 2: 0, 3: 0},
		Abstracts: map[int]map[int]docx.NumberLevel{0: {
			0: {Start: 1, Format: "decimal", Text: "%1."},
			1: {Start: 1, Format: "decimal", Text: "%1.%2"},
		}},
		Overrides: map[int]map[int]docx.NumberLevel{
			2: {0: {Start: 1, Format: "lowerLetter", Text: "%1)"}},
			3: {0: {Start: 1, Format: "chineseCounting", Text: "%1、"}},
		},
	}
	var list ListCounter
	for _, test := range []struct {
		id, depth int
		want      string
	}{{1, 0, "1."}, {1, 1, "1.1"}, {2, 0, "a)"}, {3, 0, "一、"}, {1, 0, "2."}, {1, 1, "2.1"}} {
		if got := list.Next(n, test.id, test.depth); got != test.want {
			t.Errorf("list %d level %d = %q, want %q", test.id, test.depth, got, test.want)
		}
	}
	p := testPara("正文")
	p.Props.LeftIndent, p.Props.FirstIndent, p.Props.ListLabel = 30, -20, "1."
	box := LayoutPara(p, 80, fakeShaper{})
	if box.Lines[0].Label == nil || box.CaretRect(0).X != 30 {
		t.Fatalf("missing label or hanging indent: %+v", box.Lines[0])
	}
}

func TestClusterCaret(t *testing.T) {
	sh := clusterShaper{}
	box := LayoutPara(testPara("office"), 100, sh)
	want := []float64{0, 10, 16, 22, 28, 38, 48}
	for i, x := range want {
		if got := box.CaretRect(i).X; math.Abs(got-x) > 0.001 {
			t.Errorf("caret %d = %v, want %v", i, got, x)
		}
	}
}

type clusterShaper struct{}

func (clusterShaper) Shape(_ []rune, _ FontSpec, _ float64) []Glyph {
	return []Glyph{{Rune: 'o', Advance: 10, Cluster: 0}, {Rune: 'f', Advance: 18, Cluster: 1},
		{Rune: 'c', Advance: 10, Cluster: 4}, {Rune: 'e', Advance: 10, Cluster: 5}}
}

func BenchmarkLayoutPara(b *testing.B) {
	p := testPara(strings.Repeat("文字与分行、pagination and layout. ", 20))
	for b.Loop() {
		LayoutPara(p, 440, fakeShaper{})
	}
}
