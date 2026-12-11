package sheet

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"onepage-office/internal/core/pdf/perftrace"
)

type relationship struct {
	ID     string `xml:"Id,attr"`
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
	Mode   string `xml:"TargetMode,attr"`
}

func (r relationship) kind() string { return path.Base(r.Type) }

func (r relationship) part(from string) string {
	if strings.HasPrefix(r.Target, "/") {
		return path.Clean(strings.TrimPrefix(r.Target, "/"))
	}
	return path.Join(path.Dir(from), r.Target)
}

func (w *Workbook) readPackage(ctx context.Context, z *zip.Reader, useInflated bool) error {
	var root struct {
		Rels []relationship `xml:"Relationship"`
	}
	if err := decodePart(ctx, z, "_rels/.rels", &root); err != nil {
		return err
	}
	var bookPart string
	for _, rel := range root.Rels {
		if rel.kind() == "officeDocument" && rel.Mode != "External" {
			bookPart = rel.part("")
			break
		}
	}
	if bookPart == "" {
		return fmt.Errorf("XLSX package has no workbook relationship")
	}

	var book struct {
		Protection struct {
			LockStructure bool `xml:"lockStructure,attr"`
		} `xml:"workbookProtection"`
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
		Names []struct {
			Name    string `xml:"name,attr"`
			Sheet   *int   `xml:"localSheetId,attr"`
			Formula string `xml:",chardata"`
		} `xml:"definedNames>definedName"`
	}
	if err := decodePart(ctx, z, bookPart, &book); err != nil {
		return err
	}
	w.structureLocked = book.Protection.LockStructure
	var bookRels struct {
		Rels []relationship `xml:"Relationship"`
	}
	if err := decodePart(ctx, z, path.Join(path.Dir(bookPart), "_rels", path.Base(bookPart)+".rels"), &bookRels); err != nil {
		return err
	}
	relationships := make(map[string]relationship, len(bookRels.Rels))
	var shared []string
	for _, rel := range bookRels.Rels {
		if rel.Mode == "External" {
			continue
		}
		relationships[rel.ID] = rel
		if rel.kind() == "sharedStrings" {
			var err error
			shared, err = readSharedStrings(ctx, z, rel.part(bookPart))
			if err != nil {
				return err
			}
		}
	}
	printAreas := make(map[int][]string)
	printTitles := make(map[int][]string)
	for _, name := range book.Names {
		if name.Sheet == nil {
			continue
		}
		if strings.EqualFold(name.Name, "_xlnm.Print_Area") {
			printAreas[*name.Sheet] = append(printAreas[*name.Sheet], name.Formula)
		} else if strings.EqualFold(name.Name, "_xlnm.Print_Titles") {
			printTitles[*name.Sheet] = append(printTitles[*name.Sheet], name.Formula)
		}
	}
	active := w.file.GetActiveSheetIndex()
	for i, entry := range book.Sheets {
		rel, ok := relationships[entry.ID]
		if !ok {
			return fmt.Errorf("worksheet %q has no relationship", entry.Name)
		}
		if rel.kind() != "worksheet" {
			continue
		}
		s := newSheet(entry.Name)
		s.part = rel.part(bookPart)
		if err := w.readSheet(ctx, z, s, shared, useInflated); err != nil {
			return fmt.Errorf("read worksheet %q: %w", entry.Name, err)
		}
		for _, formula := range printAreas[i] {
			s.addPrintAreas(formula)
		}
		for _, formula := range printTitles[i] {
			s.addPrintTitles(formula)
		}
		if i == active {
			w.active = len(w.sheets)
		}
		w.sheets = append(w.sheets, s)
	}
	if len(w.sheets) == 0 {
		return fmt.Errorf("XLSX package has no worksheets")
	}
	return nil
}

func decodePart(ctx context.Context, z *zip.Reader, name string, target any) error {
	f, err := z.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return xml.NewDecoder(contextReader{ctx, f}).Decode(target)
}

type stringXML struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (s stringXML) text() string {
	if len(s.Runs) == 0 {
		return s.Text
	}
	var text strings.Builder
	for _, run := range s.Runs {
		text.WriteString(run.Text)
	}
	return text.String()
}

func readSharedStrings(ctx context.Context, z *zip.Reader, name string) ([]string, error) {
	f, err := z.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d := xml.NewDecoder(contextReader{ctx, f})
	var values []string
	for {
		token, err := d.Token()
		if err == io.EOF {
			return values, nil
		}
		if err != nil {
			return nil, err
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "si" {
			var value stringXML
			if err := d.DecodeElement(&value, &start); err != nil {
				return nil, err
			}
			values = append(values, value.text())
		}
	}
}

type cellXML struct {
	Address string    `xml:"r,attr"`
	Kind    string    `xml:"t,attr"`
	Style   int       `xml:"s,attr"`
	Value   string    `xml:"v"`
	Inline  stringXML `xml:"is"`
	Formula *struct {
		Kind string `xml:"t,attr"`
		Ref  string `xml:"ref,attr"`
		Text string `xml:",chardata"`
	} `xml:"f"`
}

type rowXML struct {
	Row     int       `xml:"r,attr"`
	Height  *float64  `xml:"ht,attr"`
	Hidden  bool      `xml:"hidden,attr"`
	Cells   []cellXML `xml:"c"`
	Outline outlineTrack
}

func (r *rowXML) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	r.Outline = outlineAttributes(start.Attr)
	for _, attr := range start.Attr {
		value := strings.TrimSpace(attr.Value)
		var err error
		switch attr.Name.Local {
		case "r":
			if value != "" {
				r.Row, err = strconv.Atoi(value)
			}
		case "hidden":
			if value != "" {
				r.Hidden, err = strconv.ParseBool(value)
			}
		case "ht":
			height := 0.0
			if value != "" {
				height, err = strconv.ParseFloat(value, 64)
			}
			r.Height = &height
		}
		if err != nil {
			return err
		}
	}
	return readXMLChildren(d, func(child xml.StartElement) error {
		if child.Name.Local != "c" {
			return d.Skip()
		}
		var cell cellXML
		if err := cell.readXML(d, child); err != nil {
			return err
		}
		r.Cells = append(r.Cells, cell)
		return nil
	})
}

func (c *cellXML) readXML(d *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		switch attr.Name.Local {
		case "r":
			c.Address = attr.Value
		case "t":
			c.Kind = attr.Value
		case "s":
			if value := strings.TrimSpace(attr.Value); value != "" {
				style, err := strconv.Atoi(value)
				if err != nil {
					return err
				}
				c.Style = style
			}
		}
	}
	return readXMLChildren(d, func(child xml.StartElement) error {
		switch child.Name.Local {
		case "v":
			var err error
			c.Value, err = readXMLText(d)
			return err
		case "is":
			return d.DecodeElement(&c.Inline, &child)
		case "f":
			return d.DecodeElement(&c.Formula, &child)
		default:
			return d.Skip()
		}
	})
}

func readXMLText(d *xml.Decoder) (string, error) {
	var text string
	for {
		token, err := d.Token()
		if err != nil {
			return "", err
		}
		switch node := token.(type) {
		case xml.CharData:
			text += string(node)
		case xml.StartElement:
			if err := d.Skip(); err != nil {
				return "", err
			}
		case xml.EndElement:
			return text, nil
		}
	}
}

func readXMLChildren(d *xml.Decoder, handle func(xml.StartElement) error) error {
	for {
		token, err := d.Token()
		if err != nil {
			return err
		}
		switch node := token.(type) {
		case xml.StartElement:
			if err := handle(node); err != nil {
				return err
			}
		case xml.EndElement:
			return nil
		}
	}
}

func (w *Workbook) readSheet(ctx context.Context, z *zip.Reader, s *Sheet, shared []string, useInflated bool) error {
	var reader io.Reader
	var contents []byte
	var inflated *bytes.Reader
	if useInflated {
		if data, ok := w.file.Pkg.Load(s.part); ok {
			if payload, ok := data.([]byte); ok {
				contents = payload
				inflated = bytes.NewReader(contents)
				reader = inflated
			}
		}
	}
	if reader == nil {
		f, err := z.Open(s.part)
		if err != nil {
			return err
		}
		defer f.Close()
		reader = contextReader{ctx, f}
	}
	d := xml.NewDecoder(reader)
	observe := perftrace.Reporter(ctx)
	var modelWall time.Duration
	if observe != nil {
		defer func() { observe("xlsx_cell_model", modelWall) }()
	}
	row := 0
	var data rowXML
	var filter *filterXML
	var conditions [][]string
	var printXML sheetPrintXML
	var backgroundID string
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		token, err := d.Token()
		if err == io.EOF {
			s.readSheetBackground(ctx, z, backgroundID)
			printXML.finish()
			s.print = printXML.settings
			if filter != nil {
				if err := s.readFilter(*filter); err != nil {
					return err
				}
			}
			if err := w.loadSpillCache(s); err != nil {
				return err
			}
			return w.readConditions(s, conditions)
		}
		if err != nil {
			return err
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "sheetData":
			if inflated != nil && len(contents) >= 1<<20 {
				stop := perftrace.Start(ctx, "xlsx_row_index")
				row, err = s.indexPlainRows(ctx, contents, inflated, row)
				stop()
				if err != nil {
					return err
				}
			}
		case "sparklineGroup":
			if start.Name.Space == spreadsheetX14 {
				if err := s.readSparklines(d, start); err != nil {
					return err
				}
			}
		case "pageMargins", "pageSetup", "pageSetUpPr", "printOptions", "headerFooter":
			var destination any
			switch start.Name.Local {
			case "pageMargins":
				destination = &printXML.margins
			case "pageSetup":
				destination = &printXML.setup
			case "pageSetUpPr":
				destination = &printXML.properties
			case "printOptions":
				destination = &printXML.options
			case "headerFooter":
				destination = &printXML.headerFooter
			}
			// Optional printer metadata must not prevent the workbook opening.
			if err := d.DecodeElement(destination, &start); err != nil {
				continue
			}
		case "rowBreaks", "colBreaks":
			var breaks pageBreakXML
			if err := d.DecodeElement(&breaks, &start); err != nil {
				continue
			}
			if start.Name.Local == "rowBreaks" {
				printXML.settings.RowBreaks = breaks.manual()
			} else {
				printXML.settings.ColumnBreaks = breaks.manual()
			}
		case "picture":
			backgroundID = attribute(start.Attr, "id")
		case "tablePart":
			s.hasTableParts = true
		case "tabColor":
			s.tabColor = attribute(start.Attr, "rgb")
		case "outlinePr":
			if below, err := strconv.ParseBool(attribute(start.Attr, "summaryBelow")); err == nil {
				s.rowOutline.before = !below
			}
			if right, err := strconv.ParseBool(attribute(start.Attr, "summaryRight")); err == nil {
				s.colOutline.before = !right
			}
		case "sheetProtection":
			s.protected, _ = strconv.ParseBool(attribute(start.Attr, "sheet"))
		case "row":
			clear(data.Cells)
			data = rowXML{Cells: data.Cells[:0]}
			if err := d.DecodeElement(&data, &start); err != nil {
				return err
			}
			if data.Row != 0 {
				row = data.Row - 1
			}
			if row < 0 || row >= MaxRows {
				return fmt.Errorf("invalid row %d", row+1)
			}
			var start time.Time
			if observe != nil {
				start = time.Now()
			}
			err := w.readSheetRow(s, row, data, shared)
			if observe != nil {
				modelWall += time.Since(start)
			}
			if err != nil {
				return err
			}
			row++
		case "col":
			s.readColumn(start.Attr)
		case "sheetFormatPr":
			s.defaultRowHeight, _ = strconv.ParseFloat(attribute(start.Attr, "defaultRowHeight"), 64)
			s.defaultColWidth, _ = strconv.ParseFloat(attribute(start.Attr, "defaultColWidth"), 64)
			// Excelize writes its built-in height even for a new sheet
			// without a custom default. Treat it like the implicit default.
			customHeight, _ := strconv.ParseBool(attribute(start.Attr, "customHeight"))
			if !customHeight && s.defaultRowHeight == 15 {
				s.defaultRowHeight = 0
			}
		case "autoFilter":
			var data filterXML
			if err := d.DecodeElement(&data, &start); err != nil {
				return err
			}
			filter = &data
		case "conditionalFormatting":
			ranges := strings.Fields(attribute(start.Attr, "sqref"))
			if len(ranges) != 0 {
				conditions = append(conditions, ranges)
			}

		case "mergeCell":
			rng, err := ParseRange(attribute(start.Attr, "ref"))
			if err != nil {
				return err
			}
			s.merges = append(s.merges, rng)
		case "pane":
			state := attribute(start.Attr, "state")
			if state == "frozen" || state == "frozenSplit" {
				s.frozenRows, _ = strconv.Atoi(attribute(start.Attr, "ySplit"))
				s.frozenCols, _ = strconv.Atoi(attribute(start.Attr, "xSplit"))
			}
		}
	}
}

func (s *Sheet) readColumn(attrs []xml.Attr) {
	first, _ := strconv.Atoi(attribute(attrs, "min"))
	last, _ := strconv.Atoi(attribute(attrs, "max"))
	width, widthErr := strconv.ParseFloat(attribute(attrs, "width"), 64)
	hidden, hiddenErr := strconv.ParseBool(attribute(attrs, "hidden"))
	outline := outlineAttributes(attrs)
	for i := max(1, first) - 1; i < min(last, MaxCols); i++ {
		if widthErr == nil {
			setIndex(&s.colWidths, i, width)
		}
		if hiddenErr == nil {
			setIndex(&s.hiddenCols, i, hidden)
		}
		if outline.level != 0 {
			setIndex(&s.colOutline.level, i, outline.level)
		}
		if outline.collapsed {
			setIndex(&s.colOutline.collapsed, i, true)
		}
	}
}

func attribute(attrs []xml.Attr, key string) string {
	for _, attr := range attrs {
		if attr.Name.Local == key {
			return attr.Value
		}
	}
	return ""
}

func (w *Workbook) readSheetRow(s *Sheet, row int, data rowXML, shared []string) error {
	if data.Outline.level != 0 {
		setIndex(&s.rowOutline.level, row, data.Outline.level)
	}
	if data.Outline.collapsed {
		setIndex(&s.rowOutline.collapsed, row, true)
	}
	if data.Height != nil {
		setIndex(&s.rowHeights, row, *data.Height)
	}
	if data.Hidden {
		setIndex(&s.hiddenRows, row, true)
	}
	col := 0
	cells := s.cells[row]
	for _, item := range data.Cells {
		if item.Address != "" {
			ref, err := ParseRef(item.Address)
			if err != nil {
				return err
			}
			col = ref.Col
		}
		if col >= MaxCols {
			return fmt.Errorf("row %d exceeds column limit", row+1)
		}
		value, err := item.typedValue(shared)
		if err != nil {
			return err
		}
		cell := Cell{Value: value, StyleID: item.Style}
		if item.Formula != nil {
			cell.Formula = strings.TrimPrefix(item.Formula.Text, "=")
			if item.Formula.Kind == "array" && hasDynamicFormula(cell.Formula) {
				at := Ref{Row: row, Col: col}
				if region, err := ParseRange(item.Formula.Ref); err == nil && region.Start == at &&
					region.End.Row >= row && region.End.Col >= col &&
					region.End.Col-col+1 <= maxArrayCells/(region.End.Row-row+1) {
					setIndex(&s.spillAreas, at, region)
				}
			}
			if cell.Formula == "" && item.Formula.Kind == "shared" {
				cell.Formula, err = w.file.GetCellFormula(s.name, FormatRef(Ref{Row: row, Col: col}))
				if err != nil {
					return err
				}
			}
		}
		if cell != (Cell{}) {
			if cells.empty() {
				cells = newCellRow(len(data.Cells))
			}
			cells.put(col, cell)
			s.extendBounds(row, col)
		}
		col++
	}
	if !cells.empty() {
		s.cells[row] = cells
	}
	return nil
}

func (c cellXML) typedValue(shared []string) (Value, error) {
	v := c.Value
	switch c.Kind {
	case "s":
		if v == "" {
			return Value{}, nil
		}
		i, err := strconv.Atoi(v)
		if err != nil || i < 0 || i >= len(shared) {
			return Value{}, fmt.Errorf("invalid shared string ID %q", v)
		}
		return Value{Kind: String, Str: shared[i]}, nil
	case "inlineStr":
		return Value{Kind: String, Str: c.Inline.text()}, nil
	case "str", "d":
		if c.Formula != nil && v == "" {
			return Value{}, nil
		}
		return Value{Kind: String, Str: v}, nil
	case "b":
		return Value{Kind: Bool, Bool: v == "1" || v == "true"}, nil
	case "e":
		return Value{Kind: Error, Str: v}, nil
	default:
		if v == "" {
			return Value{}, nil
		}
		if n, ok := numberValue(v); ok {
			return n, nil
		}
		if strings.HasPrefix(v, "#") {
			return Value{Kind: Error, Str: v}, nil
		}
		return Value{Kind: String, Str: v}, nil
	}
}
