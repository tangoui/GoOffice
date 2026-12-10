package slideview

import (
	"strings"

	"github.com/go-text/typesetting/segmenter"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

// TextRange is a half-open range of paragraphs or logical runes.
type TextRange struct {
	ByParagraph bool
	Start, End  int
}

func animatedText(shapes []pptx.Shape, id int) *dml.TextBody {
	for _, shape := range shapes {
		switch shape := shape.(type) {
		case *pptx.SpShape:
			if shape.ID == id {
				return shape.Text
			}
		case *pptx.Group:
			if body := animatedText(shape.Shapes, id); body != nil {
				return body
			}
		}
	}
	return nil
}

func textUnits(body *dml.TextBody, kind pptx.TextBuild) []int {
	if body == nil || len(body.Paras) == 0 {
		return nil
	}
	if kind == pptx.TextByParagraph {
		units := make([]int, len(body.Paras)+1)
		for i := range units {
			units[i] = i
		}
		return units
	}
	if kind != pptx.TextByWord && kind != pptx.TextByLetter {
		return nil
	}
	units := []int{0}
	var boundaries segmenter.Segmenter
	boundaries.Init([]rune(body.PlainText()))
	if kind == pptx.TextByWord {
		for words := boundaries.WordIterator(); words.Next(); {
			word := words.Word()
			end := word.Offset + len(word.Text)
			if strings.TrimSpace(string(word.Text)) == "" && len(units) > 1 {
				units[len(units)-1] = end
			} else {
				units = append(units, end)
			}
		}
	} else {
		for letters := boundaries.GraphemeIterator(); letters.Next(); {
			letter := letters.Grapheme()
			units = append(units, letter.Offset+len(letter.Text))
		}
	}
	if len(units) < 2 {
		return nil
	}
	return units
}

func (m motion) textRange(progress float64) *TextRange {
	if len(m.text) == 0 {
		return nil
	}
	count := len(m.text) - 1
	revealed := min(count, 1+int(progress*float64(count)))
	if m.paragraph > 0 {
		revealed = m.paragraph
	}
	out := &TextRange{ByParagraph: m.paragraph > 0, End: m.text[revealed]}
	if m.effect.Kind == "exit" {
		out.Start, out.End = out.End, m.text[count]
	}
	return out
}
