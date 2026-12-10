package shell

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func splitFixtureLines(label string, count, pitch int) string {
	return fmt.Sprintf(`<w:p><w:pPr><w:spacing w:line="%d" w:lineRule="exact"/></w:pPr><w:r><w:rPr><w:sz w:val="16"/></w:rPr><w:t>%s</w:t>%s</w:r></w:p>`,
		pitch, label, strings.Repeat(`<w:br/><w:t>`+label+`</w:t>`, count-1))
}

func TestDOCXFidelitySplitRowCellFlow(t *testing.T) {
	const references = `<w:headerReference w:type="default" r:id="header"/><w:footerReference w:type="default" r:id="footer"/>`
	for _, test := range []struct {
		name, properties string
		lines            int
		whole            bool
		zeroMargins      bool
		fixedHeight      float64
		minimumHeight    float64
	}{
		{name: "auto", lines: 9},
		{name: "zero source margins", lines: 9, zeroMargins: true},
		{name: "atLeast grows and splits", properties: `<w:trHeight w:val="1400" w:hRule="atLeast"/>`, lines: 9},
		{name: "oversized atLeast minimum splits", properties: `<w:trHeight w:val="3400" w:hRule="atLeast"/>`, lines: 9, minimumHeight: 170},
		{name: "cantSplit moves", properties: `<w:cantSplit/>`, lines: 8, whole: true},
		{name: "oversized cantSplit splits", properties: `<w:cantSplit/>`, lines: 14},
		{name: "exact moves and clips overflow", properties: `<w:trHeight w:val="1640" w:hRule="exact"/>`, lines: 12, whole: true, fixedHeight: 82},
		{name: "oversized exact splits", properties: `<w:trHeight w:val="3200" w:hRule="exact"/>`, lines: 10, fixedHeight: 160},
	} {
		t.Run(test.name, func(t *testing.T) {
			padding := 3.0
			margins := ""
			if test.zeroMargins {
				padding = 1
				margins = `<w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:bottom w:w="0" w:type="dxa"/></w:tblCellMar>`
			}
			body := splitFixtureLines("Lead", 3, 400) + `<w:tbl><w:tblPr><w:tblBorders>
				<w:top w:val="single"/><w:bottom w:val="single"/><w:insideH w:val="single"/>
				</w:tblBorders>` + margins + `</w:tblPr><w:tblGrid><w:gridCol w:w="1000"/><w:gridCol w:w="1100"/><w:gridCol w:w="1100"/></w:tblGrid>
				<w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc>` + splitFixtureLines("Head", 1, 240) + `</w:tc><w:tc/><w:tc/></w:tr>
				<w:tr><w:trPr>` + test.properties + `</w:trPr>
				<w:tc><w:tcPr><w:vAlign w:val="center"/></w:tcPr>` + splitFixtureLines("Left", 1, 240) + `</w:tc>
				<w:tc>` + splitFixtureLines("Mid", test.lines, 240) + `</w:tc>
				<w:tc><w:tcPr><w:vAlign w:val="bottom"/></w:tcPr>` + splitFixtureLines("Right", 3, 360) + `</w:tc></w:tr></w:tbl>`
			path := wordFidelityFixture(t, body, "", references, splitFixtureLines("Header", 1, 500), splitFixtureLines("Footer", 1, 500))
			doc, err := docx.Open(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}
			pages := layout.LayoutDoc(doc, docShaper{}, layout.Options{}).Pages
			counts := [3]int{}
			lastEnd := [3]int{}
			var rowPieces int
			var rowHeight float64
			for i, page := range pages {
				for _, block := range page.Body {
					table, ok := block.(layout.TableBox)
					if !ok {
						continue
					}
					if table.Frame.Y < 40 || table.Frame.Y+table.Frame.H > 160+.001 {
						t.Errorf("page %d table outside the header/footer bands: %+v", i+1, table.Frame)
					}
					if len(table.Rows) != 2 || !table.Rows[0].Header || table.Rows[0].Repeat != (rowPieces > 0) {
						t.Fatalf("page %d header/body rows: %+v", i+1, table.Rows)
					}
					bottomBorder := false
					for _, edge := range table.Edges {
						if edge.Y1 < -.001 || edge.Y2 > table.Frame.H+.001 {
							t.Errorf("page %d border outside table fragment: %+v", i+1, edge)
						}
						bottomBorder = bottomBorder || !edge.Guide && edge.Y1 == edge.Y2 && math.Abs(edge.Y1-table.Frame.H) < .001
					}
					if !bottomBorder {
						t.Errorf("page %d has no bottom border on the table fragment", i+1)
					}
					rowPieces++
					rowHeight += table.Rows[1].Height
					for _, cell := range table.Cells {
						if cell.OriginRow != 1 {
							continue
						}
						for _, box := range cell.Content {
							para := box.(layout.ParaBox)
							for _, line := range para.Lines {
								y := para.Y + line.Y
								if test.fixedHeight == 0 && (y < padding-.001 || y+line.Height > cell.Bounds.H-padding+.001) {
									t.Errorf("page %d column %d line [%g, %g] crosses cell padding (height %g)", i+1, cell.Column, y, y+line.Height, cell.Bounds.H)
								}
								if cell.Column == 1 && math.Abs(line.Height-12) > .001 {
									t.Errorf("line height = %g, want 12", line.Height)
								}
								if line.Start < lastEnd[cell.Column] {
									t.Errorf("page %d column %d repeats or reorders text at offset %d", i+1, cell.Column, line.Start)
								}
								lastEnd[cell.Column] = line.End
								counts[cell.Column]++
							}
							if test.fixedHeight == 0 && cell.Column == 0 && math.Abs(para.Y-(cell.Bounds.H-para.Height)/2) > .001 {
								t.Errorf("centered title at %g in a %g-point fragment", para.Y, cell.Bounds.H)
							}
							if test.fixedHeight == 0 && cell.Column == 2 && math.Abs(para.Y+para.Height-(cell.Bounds.H-padding)) > .001 {
								t.Errorf("bottom-aligned description ends at %g in a %g-point fragment", para.Y+para.Height, cell.Bounds.H)
							}
						}
					}
				}
			}
			if test.whole && (rowPieces != 1 || len(pages[0].Body) != 1) || !test.whole && (rowPieces < 2 || len(pages[0].Body) != 2) {
				t.Errorf("row pieces = %d, page 1 boxes = %d (whole = %v)", rowPieces, len(pages[0].Body), test.whole)
			}
			if test.fixedHeight == 0 && counts != [3]int{1, test.lines, 3} {
				t.Errorf("line counts = %v, want [1 %d 3]", counts, test.lines)
			}
			if test.fixedHeight > 0 && math.Abs(rowHeight-test.fixedHeight) > .001 {
				t.Errorf("row height = %g, want %g", rowHeight, test.fixedHeight)
			}
			if rowHeight < test.minimumHeight-.001 {
				t.Errorf("row height = %g, want at least %g", rowHeight, test.minimumHeight)
			}
		})
	}
}
