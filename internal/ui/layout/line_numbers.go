package layout

import (
	"slices"

	"onepage-office/internal/core/ooxml/docx"
)

type LineNumber struct {
	Number      int
	X, Baseline float64
}

func (l *DocLayout) numberBodyLines() {
	sections := l.doc.Sections
	if !slices.ContainsFunc(sections, func(section docx.Section) bool { return section.LineNumbering.CountBy > 0 }) {
		for i := range l.Pages {
			l.Pages[i].LineNumbers = nil
		}
		return
	}
	counter, section, lastSection, lastPage := 0, 0, -1, -1
	for i := range l.Pages {
		page := &l.Pages[i]
		page.LineNumbers = page.LineNumbers[:0]
		for _, shape := range page.Body {
			box, ok := shape.(ParaBox)
			if !ok || len(box.Path) == 0 {
				continue
			}
			for section < len(sections)-1 && sections[section].EndBlock != 0 && sections[section].EndBlock <= box.Path[0] {
				section++
			}
			options := sections[section].LineNumbering
			if options.CountBy < 1 {
				lastSection, lastPage = -1, -1
				continue
			}
			if lastSection < 0 || (options.Restart == "newSection" && lastSection != section) ||
				(options.Restart != "continuous" && options.Restart != "newSection" && lastPage != i) {
				counter = max(1, options.Start)
			}
			lastSection, lastPage = section, i
			if box.SuppressLineNumbers {
				continue
			}
			for _, line := range box.Lines {
				if counter%options.CountBy == 0 {
					distance := pt(options.DistanceTwips)
					if distance <= 0 {
						distance = 9
					}
					page.LineNumbers = append(page.LineNumbers, LineNumber{counter, box.X - distance, box.Y + line.Y + line.Ascent})
				}
				counter++
			}
		}
	}
}
