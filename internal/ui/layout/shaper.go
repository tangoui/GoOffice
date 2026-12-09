// Package layout places document content in coordinates measured in points.
// It is independent of the renderer and of the platform font system.
package layout

type FontSpec struct {
	Family, EastAsia string
	Bold, Italic     bool
}

type Glyph struct {
	Rune    rune
	Advance float64
	Cluster int
	// Ink is relative to the glyph baseline in points.
	InkAscent, InkDescent float64
}

type inkShaper interface {
	ShapeInk(text []rune, font FontSpec, sizePt float64) []Glyph
}

// Shaper measures a run of text. Clusters use logical rune offsets into text.
// Glyphs in the same cluster contribute to its total advance.
type Shaper interface {
	Shape(text []rune, font FontSpec, sizePt float64) []Glyph
}

// FontMetrics is optional. It reports the natural ascent and descent in points.
type FontMetrics interface {
	Metrics(font FontSpec, sizePt float64) (ascent, descent float64)
}

// textFontMetrics includes the metrics of any font used for fallback glyphs.
type textFontMetrics interface {
	MetricsForText(value string, font FontSpec, sizePt float64) (ascent, descent float64)
}

type Rect struct{ X, Y, W, H float64 }
