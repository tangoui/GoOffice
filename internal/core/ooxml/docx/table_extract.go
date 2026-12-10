package docx

import "strings"

// TableValues returns the body tables in document order. Horizontally spanned
// cells leave the covered columns empty. Nested tables contribute cell text.
func (d *Document) TableValues() [][][]string {
	var tables [][][]string
	for _, block := range d.Body {
		table, ok := block.(*Table)
		if !ok {
			continue
		}
		rows := make([][]string, len(table.Rows))
		for row, cells := range table.Rows {
			for _, cell := range cells.Cells {
				var paragraphs []string
				walkBlockParagraphs(cell.Blocks, func(p *Paragraph) {
					paragraphs = append(paragraphs, p.Text())
				})
				rows[row] = append(rows[row], strings.Join(paragraphs, "\n"))
				for range min(max(0, cell.GridSpan-1), 16383) {
					rows[row] = append(rows[row], "")
				}
			}
		}
		tables = append(tables, rows)
	}
	return tables
}
