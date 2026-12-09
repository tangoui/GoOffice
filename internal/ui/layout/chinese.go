package layout

// Typography holds the placed ink for a ruby annotation, enclosed character,
// or two-line run. The logical span always retains the original text offsets.
type Typography struct {
	Top, Bottom                 []Glyph
	Size, TopWidth, BottomWidth float64
	BaseWidth                   float64
	Enclosure, Brackets         string
}

func shapeTypography(text []rune, run Run, size float64, sh Shaper) ([]Glyph, float64, *Typography) {
	base := sh.Shape(text, run.Font, size)
	special := &Typography{Enclosure: run.Enclosure, Brackets: run.CombineBrackets, BaseWidth: glyphWidth(base)}
	width := special.BaseWidth
	switch {
	case run.Ruby != "":
		special.Size = size * .5
		special.Top = sh.Shape([]rune(run.Ruby), run.Font, special.Size)
		special.TopWidth = glyphWidth(special.Top)
		width = max(width, special.TopWidth)
	case run.Combine && len(text) > 1:
		special.Size = size * .5
		middle := (len(text) + 1) / 2
		special.Top = sh.Shape(text[:middle], run.Font, special.Size)
		special.Bottom = sh.Shape(text[middle:], run.Font, special.Size)
		special.TopWidth, special.BottomWidth = glyphWidth(special.Top), glyphWidth(special.Bottom)
		width = max(special.TopWidth, special.BottomWidth)
		if special.Brackets != "" && special.Brackets != "none" {
			width += size * .55
		}
	case run.Enclosure != "":
		width = max(width, size) + size*.35
	}
	return base, width, special
}

func glyphWidth(glyphs []Glyph) float64 {
	width := 0.0
	for _, g := range glyphs {
		width += g.Advance
	}
	return width
}
