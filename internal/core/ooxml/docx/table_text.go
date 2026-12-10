package docx

import "strings"

// TableFromText splits lines into rows and separated values into cells.
func TableFromText(text, separator string) *Table {
	rows := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	values := make([][]string, len(rows))
	cols := 1
	for i, row := range rows {
		values[i] = strings.Split(row, separator)
		cols = max(cols, len(values[i]))
	}
	table := &Table{Rows: make([]Row, len(rows)), Grid: make([]int, cols)}
	for i := range table.Grid {
		table.Grid[i] = 1440
	}
	for i, values := range values {
		cells := make([]TableCell, cols)
		for j := range cells {
			p := &Paragraph{}
			if j < len(values) && values[j] != "" {
				p.Inlines = []Inline{&Run{Text: values[j]}}
			}
			cells[j] = TableCell{GridSpan: 1, Blocks: []Block{p}}
		}
		table.Rows[i].Cells = cells
	}
	return table
}

func TableText(table *Table, separator string) []Block {
	lines := make([]Block, 0, len(table.Rows))
	for _, row := range table.Rows {
		values := make([]string, 0, len(row.Cells))
		for _, cell := range row.Cells {
			var pieces []string
			walkBlockParagraphs(cell.Blocks, func(p *Paragraph) { pieces = append(pieces, p.Text()) })
			values = append(values, strings.Join(pieces, "\n"))
		}
		lines = append(lines, &Paragraph{Inlines: []Inline{&Run{Text: strings.Join(values, separator)}}})
	}
	return lines
}
