package docx

import (
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
)

func flag(s string) bool { return s == "1" || s == "true" || s == "on" }

func on(n *xmlx.Node, ns string) bool {
	return n != nil && (n.Get(ns, "val") == "" || flag(n.Get(ns, "val")))
}

func textInt(n *xmlx.Node) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(n.Content()), 10, 64)
	return v
}

func (d *Document) readParaProps(n *xmlx.Node) ParaProps {
	p := ParaProps{OutlineLevel: -1}
	if n == nil {
		return p
	}
	ns := d.words.word
	p.Raw = slices.Clone(n.Attr)
	p.StyleID = n.Child(ns, "pStyle").Get(ns, "val")
	p.Align = Align(n.Child(ns, "jc").Get(ns, "val"))
	p.Shading = n.Child(ns, "shd").Get(ns, "fill")
	p.Borders = d.readBorders(n.Child(ns, "pBdr"))
	if ind := n.Child(ns, "ind"); ind != nil {
		p.IndentLeftTwips = ind.Int(ns, "left")
		p.IndentRightTwips = ind.Int(ns, "right")
		if ind.Get(ns, "start") != "" {
			p.IndentLeftTwips = ind.Int(ns, "start")
		}
		if ind.Get(ns, "end") != "" {
			p.IndentRightTwips = ind.Int(ns, "end")
		}
		p.IndentFirstTwips = ind.Int(ns, "firstLine") - ind.Int(ns, "hanging")
	}
	spacing := n.Child(ns, "spacing")
	p.SpacingBeforeTwips = spacing.Int(ns, "before")
	p.SpacingBeforeSet = spacing.Get(ns, "before") != ""
	p.SpacingAfterTwips = spacing.Int(ns, "after")
	p.SpacingAfterSet = spacing.Get(ns, "after") != ""
	p.LineRule = LineRule(spacing.Get(ns, "lineRule"))
	p.Line = spacing.Int(ns, "line")
	num := n.Child(ns, "numPr")
	p.NumID = num.Child(ns, "numId").Int(ns, "val")
	p.NumLevel = num.Child(ns, "ilvl").Int(ns, "val")
	p.KeepNext = on(n.Child(ns, "keepNext"), ns)
	p.SuppressLineNumbers = on(n.Child(ns, "suppressLineNumbers"), ns)
	if frame := n.Child(ns, "framePr"); frame != nil {
		p.DropCap, p.DropCapLines = frame.Get(ns, "dropCap"), frame.Int(ns, "lines")
	}
	p.PageBreakBefore = on(n.Child(ns, "pageBreakBefore"), ns)
	if widow := n.Child(ns, "widowControl"); widow != nil {
		v := on(widow, ns)
		p.WidowControl = &v
	}
	if snap := n.Child(ns, "snapToGrid"); snap != nil {
		v := on(snap, ns)
		p.SnapToGrid = &v
	}
	for _, tab := range n.Child(ns, "tabs").Elements(ns, "tab") {
		if tab.Get(ns, "val") != "clear" {
			p.TabStopsTwips = append(p.TabStopsTwips, tab.Int(ns, "pos"))
		}
	}
	if outline := n.Child(ns, "outlineLvl"); outline != nil {
		p.OutlineLevel = outline.Int(ns, "val")
		p.OutlineSet = true
	}
	return p
}

func (d *Document) readRunProps(n *xmlx.Node) RunProps {
	ns := d.words.word
	fonts := n.Child(ns, "rFonts")
	off := func(name string) bool {
		node := n.Child(ns, name)
		return node != nil && !on(node, ns)
	}
	return RunProps{
		Combine:         flag(n.Child(ns, "eastAsianLayout").Get(ns, "combine")),
		CombineBrackets: n.Child(ns, "eastAsianLayout").Get(ns, "combineBrackets"),
		StyleID:         n.Child(ns, "rStyle").Get(ns, "val"), FontASCII: fonts.Get(ns, "ascii"), FontEastAsia: fonts.Get(ns, "eastAsia"),
		FontASCIITheme: fonts.Get(ns, "asciiTheme"), FontEastAsiaTheme: fonts.Get(ns, "eastAsiaTheme"),
		Language:   n.Child(ns, "lang").Get(ns, "val"),
		ColorTheme: n.Child(ns, "color").Get(ns, "themeColor"),
		SizeHalfPt: n.Child(ns, "sz").Int(ns, "val"), Bold: on(n.Child(ns, "b"), ns), Italic: on(n.Child(ns, "i"), ns),
		SpacingTwips: n.Child(ns, "spacing").Int(ns, "val"),
		BoldOff:      off("b"), ItalicOff: off("i"), StrikeOff: off("strike"),
		SmallCaps: on(n.Child(ns, "smallCaps"), ns), SmallCapsOff: off("smallCaps"),
		Hidden: on(n.Child(ns, "vanish"), ns), HiddenOff: off("vanish"),
		Emphasis: n.Child(ns, "em").Get(ns, "val"),
		Strike:   on(n.Child(ns, "strike"), ns), Underline: n.Child(ns, "u").Get(ns, "val"), Color: n.Child(ns, "color").Get(ns, "val"),
		Highlight: n.Child(ns, "highlight").Get(ns, "val"), VertAlign: n.Child(ns, "vertAlign").Get(ns, "val"),
	}
}

func (d *Document) readStyles(root *xmlx.Node) *Styles {
	out := &Styles{ByID: map[string]Style{}}
	ns := d.words.word
	defaults := root.Child(ns, "docDefaults")
	out.Paragraph = d.readParaProps(defaults.Child(ns, "pPrDefault").Child(ns, "pPr"))
	out.Run = d.readRunProps(defaults.Child(ns, "rPrDefault").Child(ns, "rPr"))
	for _, n := range root.Elements(ns, "style") {
		id := n.Get(ns, "styleId")
		kind := n.Get(ns, "type")
		if flag(n.Get(ns, "default")) {
			switch kind {
			case "paragraph":
				out.DefaultParagraph = id
			case "table":
				out.DefaultTable = id
			}
		}
		tbl := n.Child(ns, "tblPr")
		out.ByID[id] = Style{ID: id, Name: n.Child(ns, "name").Get(ns, "val"), Kind: kind,
			BasedOn: n.Child(ns, "basedOn").Get(ns, "val"), Next: n.Child(ns, "next").Get(ns, "val"),
			Paragraph: d.readParaProps(n.Child(ns, "pPr")), Run: d.readRunProps(n.Child(ns, "rPr")),
			TableBorders: d.readBorders(tbl.Child(ns, "tblBorders")), CellMargins: d.readCellMargins(tbl.Child(ns, "tblCellMar"))}
	}
	return out
}

func (d *Document) readNumbering(root *xmlx.Node) *Numbering {
	out := &Numbering{Instances: map[int]int{}, Abstracts: map[int]map[int]NumberLevel{}, Overrides: map[int]map[int]NumberLevel{}}
	ns := d.words.word
	level := func(n *xmlx.Node) NumberLevel {
		return NumberLevel{Start: n.Child(ns, "start").Int(ns, "val"), Format: n.Child(ns, "numFmt").Get(ns, "val"),
			Text: n.Child(ns, "lvlText").Get(ns, "val"), Paragraph: d.readParaProps(n.Child(ns, "pPr"))}
	}
	for _, n := range root.Elements(ns, "abstractNum") {
		levels := map[int]NumberLevel{}
		for _, item := range n.Elements(ns, "lvl") {
			levels[item.Int(ns, "ilvl")] = level(item)
		}
		out.Abstracts[n.Int(ns, "abstractNumId")] = levels
	}
	for _, n := range root.Elements(ns, "num") {
		id := n.Int(ns, "numId")
		abstract := n.Child(ns, "abstractNumId").Int(ns, "val")
		out.Instances[id] = abstract
		for _, item := range n.Elements(ns, "lvlOverride") {
			i := item.Int(ns, "ilvl")
			value := out.Abstracts[abstract][i]
			if override := item.Child(ns, "lvl"); override != nil {
				value = level(override)
			}
			if start := item.Child(ns, "startOverride"); start != nil {
				value.Start = start.Int(ns, "val")
			}
			if out.Overrides[id] == nil {
				out.Overrides[id] = map[int]NumberLevel{}
			}
			out.Overrides[id][i] = value
		}
	}
	return out
}

func (d *Document) readSection(n *xmlx.Node) Section {
	ns := d.words.word
	size, mar := n.Child(ns, "pgSz"), n.Child(ns, "pgMar")
	s := Section{PageWTwips: size.Int(ns, "w"), PageHTwips: size.Int(ns, "h"), Landscape: size.Get(ns, "orient") == "landscape",
		Margins:    [4]int{mar.Int(ns, "top"), mar.Int(ns, "right"), mar.Int(ns, "bottom"), mar.Int(ns, "left")},
		HeaderRefs: map[string]string{}, FooterRefs: map[string]string{}, Cols: max(1, n.Child(ns, "cols").Int(ns, "num")),
		TitlePg: on(n.Child(ns, "titlePg"), ns), BreakType: n.Child(ns, "type").Get(ns, "val"),
		ColumnGapTwips: n.Child(ns, "cols").Int(ns, "space"),
		HeaderTwips:    mar.Int(ns, "header"), FooterTwips: mar.Int(ns, "footer")}
	s.PageBorder = d.readBorders(n.Child(ns, "pgBorders"))["top"]
	s.LineNumbering = d.readLineNumbering(n.Child(ns, "lnNumType"))
	s.TextDirection = n.Child(ns, "textDirection").Get(ns, "val")
	grid := n.Child(ns, "docGrid")
	s.Grid = ManuscriptGrid{Type: grid.Get(ns, "type"), LinePitch: grid.Int(ns, "linePitch"), CharSpace: grid.Int(ns, "charSpace")}
	for _, r := range n.Elements(ns, "headerReference") {
		s.HeaderRefs[r.Get(ns, "type")] = r.Get(d.words.rel, "id")
	}
	for _, r := range n.Elements(ns, "footerReference") {
		s.FooterRefs[r.Get(ns, "type")] = r.Get(d.words.rel, "id")
	}
	return s
}

func (d *Document) readTable(n *xmlx.Node, part *partState) *Table {
	ns := d.words.word
	props := n.Child(ns, "tblPr")
	w := props.Child(ns, "tblW")
	t := &Table{state: nodeState{source: n, part: part}, Props: TableProps{
		Align:   Align(props.Child(ns, "jc").Get(ns, "val")),
		StyleID: props.Child(ns, "tblStyle").Get(ns, "val"), Width: w.Int(ns, "w"), WidthType: w.Get(ns, "type"),
		IndentTwips: props.Child(ns, "tblInd").Int(ns, "w"), Borders: d.readBorders(props.Child(ns, "tblBorders")),
		CellMargins: d.readCellMargins(props.Child(ns, "tblCellMar"))}}
	for _, col := range n.Child(ns, "tblGrid").Elements(ns, "gridCol") {
		t.Grid = append(t.Grid, col.Int(ns, "w"))
	}
	for _, rowNode := range n.Elements(ns, "tr") {
		props := rowNode.Child(ns, "trPr")
		height := props.Child(ns, "trHeight")
		row := Row{state: nodeState{source: rowNode, part: part},
			Header: on(props.Child(ns, "tblHeader"), ns), CantSplit: on(props.Child(ns, "cantSplit"), ns),
			HeightTwips: height.Int(ns, "val"), HeightRule: height.Get(ns, "hRule")}
		for _, cell := range rowNode.Elements(ns, "tc") {
			p := cell.Child(ns, "tcPr")
			c := TableCell{state: nodeState{source: cell, part: part}, GridSpan: max(1, p.Child(ns, "gridSpan").Int(ns, "val")),
				Shading: p.Child(ns, "shd").Get(ns, "fill"), VAlign: p.Child(ns, "vAlign").Get(ns, "val"),
				Borders: d.readBorders(p.Child(ns, "tcBorders")),
				Margins: d.readCellMargins(p.Child(ns, "tcMar")), Blocks: d.readBlocks(cell, part, "tcPr")}
			if m := p.Child(ns, "vMerge"); m != nil {
				c.VMerge = m.Get(ns, "val")
				if c.VMerge == "" {
					c.VMerge = "continue"
				}
			}
			row.Cells = append(row.Cells, c)
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func (d *Document) readCellMargins(n *xmlx.Node) map[string]int {
	if n == nil {
		return nil
	}
	ns := d.words.word
	out := map[string]int{}
	for _, edge := range n.Children {
		if edge.Kind == xmlx.Element && edge.Namespace() == ns && edge.Get(ns, "type") == "dxa" {
			out[edge.Name.Local] = edge.Int(ns, "w")
		}
	}
	return out
}

func (d *Document) readBorders(n *xmlx.Node) map[string]Border {
	if n == nil {
		return nil
	}
	ns := d.words.word
	out := map[string]Border{}
	for _, edge := range n.Children {
		if edge.Kind == xmlx.Element && edge.Namespace() == ns {
			out[edge.Name.Local] = Border{Style: edge.Get(ns, "val"), Color: edge.Get(ns, "color"),
				SizeEighthPt: edge.Int(ns, "sz"), SpacePt: edge.Int(ns, "space")}
		}
	}
	return out
}
