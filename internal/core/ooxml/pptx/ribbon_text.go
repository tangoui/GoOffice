package pptx

import (
	"strings"

	"onepage-office/internal/core/chinesetype"
	"onepage-office/internal/core/ooxml/dml"
)

func (p *Presentation) editSlideText(edit func(*dml.TextBody) int) int {
	total := 0
	for _, slide := range p.Slides {
		changed := 0
		walkShapes(slide.Shapes, func(shape Shape) {
			switch shape := shape.(type) {
			case *SpShape:
				if shape.Text != nil {
					changed += edit(shape.Text)
				}
			case *GraphicFrame:
				if shape.Table != nil {
					for _, row := range shape.Table.Rows {
						for _, cell := range row.Cells {
							if cell.Text != nil {
								changed += edit(cell.Text)
							}
						}
					}
				}
			}
		})
		if changed > 0 {
			slide.Touch()
			total += changed
		}
	}
	return total
}

// ReplaceSlideText replaces literal, case-sensitive occurrences within each
// paragraph, including matches spanning multiple formatted runs.
func (p *Presentation) ReplaceSlideText(query, replacement string) int {
	if query == "" || query == replacement {
		return 0
	}
	return p.editSlideText(func(body *dml.TextBody) int {
		count := 0
		for _, para := range body.Paras {
			start := 0
			for i, run := range para.Runs {
				if run.Kind == "br" || run.Kind == "fld" {
					count += replaceRunSequence(para.Runs[start:i], query, replacement)
					start = i + 1
				}
			}
			count += replaceRunSequence(para.Runs[start:], query, replacement)
		}
		return count
	})
}

func replaceRunSequence(runs []dml.Run, query, replacement string) int {
	var text strings.Builder
	starts := make([]int, len(runs)+1)
	for i, run := range runs {
		starts[i] = text.Len()
		text.WriteString(run.Text)
	}
	starts[len(runs)] = text.Len()
	value := text.String()
	count := strings.Count(value, query)
	if count == 0 {
		return 0
	}
	offsets := make([]int, 0, count)
	for from := 0; ; {
		i := strings.Index(value[from:], query)
		if i < 0 {
			break
		}
		offsets = append(offsets, from+i)
		from += i + len(query)
	}
	last := len(runs) - 1
	for i := len(offsets) - 1; i >= 0; i-- {
		first, start := last, offsets[i]
		for starts[first] > start {
			first--
		}
		end := start + len(query)
		for starts[last] >= end {
			last--
		}
		suffix := runs[last].Text[end-starts[last]:]
		if first == last {
			runs[first].Text = runs[first].Text[:start-starts[first]] + replacement + suffix
		} else {
			runs[first].Text = runs[first].Text[:start-starts[first]] + replacement
			for j := first + 1; j < last; j++ {
				runs[j].Text = ""
			}
			runs[last].Text = suffix
		}
		last = first
	}
	return count
}

func (p *Presentation) SetSlideFonts(font string) int {
	font = strings.TrimSpace(font)
	if font == "" {
		return 0
	}
	return p.editRuns(func(run *dml.Run) bool {
		if run.Font == font && run.EastAsiaFont == font {
			return false
		}
		run.Font, run.EastAsiaFont = font, font
		return true
	})
}

func (p *Presentation) ConvertSlideChinese(mode string) (int, error) {
	if _, err := chinesetype.Convert(mode, ""); err != nil {
		return 0, err
	}
	return p.editRuns(func(run *dml.Run) bool {
		next, _ := chinesetype.Convert(mode, run.Text)
		if next == run.Text {
			return false
		}
		run.Text = next
		return true
	}), nil
}

func (p *Presentation) editRuns(edit func(*dml.Run) bool) int {
	return p.editSlideText(func(body *dml.TextBody) int {
		n := 0
		for _, para := range body.Paras {
			for i := range para.Runs {
				run := &para.Runs[i]
				if run.Kind != "br" && run.Kind != "fld" && edit(run) {
					n++
				}
			}
		}
		return n
	})
}

// SetProofingLanguage writes the language of existing text runs.
func (p *Presentation) SetProofingLanguage(language string) int {
	if language == "" {
		return 0
	}
	return p.editRuns(func(run *dml.Run) bool {
		if run.Language == language {
			return false
		}
		run.Language = language
		return true
	})
}

// ShapeText returns visible text in shape order, including groups and tables.
func ShapeText(shapes []Shape) []string {
	var text []string
	push := func(body *dml.TextBody) {
		if value := strings.TrimSpace(body.PlainText()); value != "" {
			text = append(text, value)
		}
	}
	walkShapes(shapes, func(shape Shape) {
		switch shape := shape.(type) {
		case *SpShape:
			push(shape.Text)
		case *GraphicFrame:
			if shape.Table != nil {
				for _, row := range shape.Table.Rows {
					for _, cell := range row.Cells {
						push(cell.Text)
					}
				}
			}
		}
	})
	return text
}

func (p *Presentation) ReplaceSlideFont(from, to string) int {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" || to == "" || strings.EqualFold(from, to) {
		return 0
	}
	return p.editRuns(func(run *dml.Run) bool {
		latin, east := strings.EqualFold(run.Font, from), strings.EqualFold(run.EastAsiaFont, from)
		if latin {
			run.Font = to
		}
		if east {
			run.EastAsiaFont = to
		}
		return latin || east
	})
}
