package docx

// NewCoverPage builds an editable title page with a break before the body.
func NewCoverPage(title, subtitle, author string) []Block {
	var blocks []Block
	for _, field := range []struct {
		text                string
		size, before, after int
		bold                bool
	}{
		{title, 64, 2880, 320, true},
		{subtitle, 32, 0, 240, false},
		{author, 24, 120, 0, false},
	} {
		if field.text == "" {
			continue
		}
		blocks = append(blocks, &Paragraph{
			Props:   ParaProps{Align: "center", SpacingBeforeTwips: field.before, SpacingAfterTwips: field.after},
			Inlines: []Inline{&Run{Text: field.text, Props: RunProps{SizeHalfPt: field.size, Bold: field.bold}}},
		})
	}
	if len(blocks) > 0 {
		last := blocks[len(blocks)-1].(*Paragraph)
		last.Inlines = append(last.Inlines, &Run{Text: "\n", BreakTypes: map[int]string{0: "page"}})
	}
	return blocks
}
