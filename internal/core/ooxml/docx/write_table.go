package docx

import (
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Document) writeTable(parent *xmlx.Node, table *Table) xmlx.Node {
	n := originalOr(table.state.source, d.node(parent, "tbl"))
	ns := d.words.word
	if table.state.source == nil || table.state.dirty {
		props := d.node(&n, "tblPr")
		if table.Props.StyleID != "" {
			props.Children = append(props.Children, d.val(&props, "tblStyle", table.Props.StyleID))
		}
		for _, width := range []struct {
			tag, kind string
			value     int
		}{
			{"tblW", table.Props.WidthType, table.Props.Width}, {"tblInd", "dxa", table.Props.IndentTwips},
		} {
			if width.kind != "" && (width.tag != "tblInd" || width.value != 0) {
				item := d.node(&props, width.tag)
				d.attr(&item, "w", strconv.Itoa(width.value))
				d.attr(&item, "type", width.kind)
				props.Children = append(props.Children, item)
			}
		}
		if table.Props.Align != "" {
			props.Children = append(props.Children, d.val(&props, "jc", string(table.Props.Align)))
		}
		if len(table.Props.Borders) != 0 {
			props.Children = append(props.Children, d.writeBorders(&props, "tblBorders", table.Props.Borders))
		}
		d.patchTableProperties(&n, "tblPr", props, []string{"tblStyle", "tblW", "jc", "tblInd", "tblBorders"})
		grid := d.node(&n, "tblGrid")
		for _, width := range table.Grid {
			col := d.node(&grid, "gridCol")
			d.attr(&col, "w", strconv.Itoa(width))
			grid.Children = append(grid.Children, col)
		}
		replaceChild(&n, n.Child(ns, "tblGrid"), grid)
	}
	rows := make([]xmlx.Node, 0, len(table.Rows))
	for _, row := range table.Rows {
		tr := originalOr(row.state.source, d.node(&n, "tr"))
		if row.state.source == nil || table.state.dirty {
			props := d.node(&tr, "trPr")
			if row.CantSplit {
				props.Children = append(props.Children, d.node(&props, "cantSplit"))
			}
			if row.HeightRule != "" || row.HeightTwips != 0 {
				height := d.val(&props, "trHeight", strconv.Itoa(row.HeightTwips))
				if row.HeightRule != "" {
					d.attr(&height, "hRule", row.HeightRule)
				}
				props.Children = append(props.Children, height)
			}
			if row.Header {
				props.Children = append(props.Children, d.node(&props, "tblHeader"))
			}
			d.patchTableProperties(&tr, "trPr", props, []string{"cantSplit", "trHeight", "tblHeader"})
		}
		cells := make([]xmlx.Node, 0, len(row.Cells))
		for _, cell := range row.Cells {
			tc := originalOr(cell.state.source, d.node(&tr, "tc"))
			if cell.state.source == nil || table.state.dirty {
				props := d.node(&tc, "tcPr")
				if cell.GridSpan > 1 {
					props.Children = append(props.Children, d.val(&props, "gridSpan", strconv.Itoa(cell.GridSpan)))
				}
				if cell.VMerge != "" {
					props.Children = append(props.Children, d.val(&props, "vMerge", cell.VMerge))
				}
				if len(cell.Borders) != 0 {
					props.Children = append(props.Children, d.writeBorders(&props, "tcBorders", cell.Borders))
				}
				if cell.Shading != "" {
					shd := d.node(&props, "shd")
					d.attr(&shd, "val", "clear")
					d.attr(&shd, "fill", cell.Shading)
					props.Children = append(props.Children, shd)
				}
				if cell.VAlign != "" {
					props.Children = append(props.Children, d.val(&props, "vAlign", cell.VAlign))
				}
				d.patchTableProperties(&tc, "tcPr", props, []string{"gridSpan", "vMerge", "tcBorders", "shd", "vAlign"})
				if len(cell.Blocks) == 0 {
					cell.Blocks = []Block{&Paragraph{}}
				}
			}
			cells = append(cells, d.writeBlocks(&tc, cell.Blocks, "tcPr"))
		}
		rows = append(rows, replaceSequence(&tr, func(node *xmlx.Node) bool { return node.Is(ns, "tc") }, cells, ""))
	}
	return replaceSequence(&n, func(node *xmlx.Node) bool { return node.Is(ns, "tr") }, rows, "")
}

func (d *Document) patchTableProperties(parent *xmlx.Node, tag string, props xmlx.Node, modeled []string) {
	old := parent.Child(d.words.word, tag)
	if old == nil {
		if len(props.Children) > 0 {
			parent.Children = append([]xmlx.Node{props}, parent.Children...)
		}
		return
	}
	next := replaceSequence(old, func(n *xmlx.Node) bool {
		return n.Namespace() == d.words.word && slices.Contains(modeled, n.Name.Local)
	}, props.Children, "")
	replaceChild(parent, old, next)
}

func (d *Document) writeBorders(parent *xmlx.Node, name string, borders map[string]Border) xmlx.Node {
	n := d.node(parent, name)
	keys := make([]string, 0, len(borders))
	for edge := range borders {
		keys = append(keys, edge)
	}
	slices.Sort(keys)
	for _, edge := range keys {
		b := borders[edge]
		item := d.node(&n, edge)
		d.attr(&item, "val", b.Style)
		if b.Color != "" {
			d.attr(&item, "color", b.Color)
		}
		if b.SizeEighthPt > 0 {
			d.attr(&item, "sz", strconv.Itoa(b.SizeEighthPt))
		}
		if b.SpacePt > 0 {
			d.attr(&item, "space", strconv.Itoa(b.SpacePt))
		}
		n.Children = append(n.Children, item)
	}
	return n
}
