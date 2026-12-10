package odf

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/xmlx"
	"onepage-office/internal/core/sheet"
)

func OpenSheet(ctx context.Context, name string) (*sheet.Workbook, error) {
	return open(ctx, name, func(a *archive) (*sheet.Workbook, error) { return a.workbook(ctx) })
}

func repeat(n *xmlx.Node, key string, maxCount int) int {
	i, err := strconv.ParseUint(n.Get(tableNS, key), 10, 32)
	if err != nil || i < 1 {
		return 1
	}
	return int(min(i, uint64(maxCount)))
}

func rows(root *xmlx.Node) []*xmlx.Node {
	var out []*xmlx.Node
	var visit func(*xmlx.Node, int)
	visit = func(n *xmlx.Node, depth int) {
		if depth > 32 {
			return
		}
		for i := range n.Children {
			c := &n.Children[i]
			switch {
			case c.Is(tableNS, "table-row"):
				out = append(out, c)
			case c.Is(tableNS, "table-rows"), c.Is(tableNS, "table-row-group"), c.Is(tableNS, "table-header-rows"):
				visit(c, depth+1)
			}
		}
	}
	visit(root, 0)
	return out
}

type positionedCell struct {
	col, count int
	cell       sheet.Cell
}

func (a *archive) workbook(ctx context.Context) (*sheet.Workbook, error) {
	body := a.body("spreadsheet")
	if body == nil {
		return nil, fmt.Errorf("文件不包含 OpenDocument 工作簿")
	}
	book := sheet.NewWorkbook()
	success := false
	defer func() {
		if !success {
			book.Close()
		}
	}()
	styles := map[string]int{}
	budget := 1_000_000
	importedPictures := false
	for index, table := range body.Elements(tableNS, "table") {
		name := table.Get(tableNS, "name")
		if name == "" {
			name = fmt.Sprintf("Sheet%d", index+1)
		}
		ws, err := book.ImportSheet(name, index == 0)
		if err != nil {
			return nil, err
		}
		for _, frame := range table.Child(tableNS, "shapes").Elements(draw, "frame") {
			importedPictures = true
			if err := a.importSheetPicture(book, ws, frame, sheet.Ref{}, false); err != nil {
				return nil, err
			}
		}
		row := 0
		for _, r := range rows(table) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			count := repeat(r, "number-rows-repeated", sheet.MaxRows)
			var entries []positionedCell
			col := 0
			for i := range r.Children {
				n := &r.Children[i]
				if !n.Is(tableNS, "table-cell") && !n.Is(tableNS, "covered-table-cell") {
					continue
				}
				ncols := repeat(n, "number-columns-repeated", sheet.MaxCols)
				if n.Is(tableNS, "table-cell") {
					for _, frame := range n.Elements(draw, "frame") {
						importedPictures = true
						if err := a.importSheetPicture(book, ws, frame, sheet.Ref{Row: row, Col: col}, true); err != nil {
							return nil, err
						}
					}
					cell, err := a.readCell(n, book, styles)
					if err != nil {
						return nil, err
					}
					if cell != (sheet.Cell{}) {
						entries = append(entries, positionedCell{col, ncols, cell})
					}
				}
				col += ncols
				if col >= sheet.MaxCols {
					break
				}
			}
			if len(entries) > 0 {
				if count > sheet.MaxRows-row {
					return nil, fmt.Errorf("工作表行数超过限制")
				}
				for offset := range count {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					for _, p := range entries {
						if p.count > sheet.MaxCols-p.col || p.count > budget {
							return nil, fmt.Errorf("工作表单元格超过限制")
						}
						budget -= p.count
						for dc := range p.count {
							cell := p.cell
							if cell.Formula != "" && (offset != 0 || dc != 0) {
								cell.Formula = translateRepeated(cell.Formula, offset, dc)
							}
							if err := book.ImportCell(ws, row+offset, p.col+dc, cell); err != nil {
								return nil, err
							}
						}
					}
				}
			}
			row = min(sheet.MaxRows, row+count)
		}
	}
	if importedPictures {
		if err := book.FinishDrawingImport(); err != nil {
			return nil, err
		}
	}
	success = true
	return book, nil
}

func (a *archive) readCell(n *xmlx.Node, book *sheet.Workbook, styles map[string]int) (sheet.Cell, error) {
	cell := sheet.Cell{Formula: readFormula(n.Get(tableNS, "formula"))}
	switch n.Get(office, "value-type") {
	case "float", "currency", "percentage":
		v, err := strconv.ParseFloat(n.Get(office, "value"), 64)
		if err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			cell.Value = sheet.Value{Kind: sheet.Number, Num: v}
		}
	case "boolean":
		cell.Value = sheet.Value{Kind: sheet.Bool, Bool: n.Get(office, "boolean-value") == "true"}
	case "date":
		v := n.Get(office, "date-value")
		if d, err := time.Parse(time.DateOnly, v); err == nil {
			cell.Value = sheet.Value{Kind: sheet.Number, Num: float64(d.Unix()/86400 + 25569)}
		} else {
			cell.Value = sheet.Value{Kind: sheet.String, Str: v}
		}
	case "time":
		cell.Value = sheet.Value{Kind: sheet.String, Str: n.Get(office, "time-value")}
	default:
		value := n.Get(office, "string-value")
		if value == "" {
			var parts []string
			budget := 1_000_000
			for _, p := range n.Elements(textNS, "p") {
				parts = append(parts, a.paragraph(nil, p, &budget).Text())
			}
			value = strings.Join(parts, "\n")
		}
		if value != "" || n.Get(office, "value-type") == "string" {
			cell.Value = sheet.Value{Kind: sheet.String, Str: value}
		}
	}
	styleName := n.Get(tableNS, "style-name")
	id, found := styles[styleName]
	if !found {
		var st sheet.Style
		font := a.runProps(docx.RunProps{}, "table-cell", styleName)
		st.Font = sheet.Font{Name: font.FontASCII, Size: float64(font.SizeHalfPt) / 2, Bold: font.Bold, Italic: font.Italic, Underline: font.Underline, Strike: font.Strike, Color: font.Color}
		a.properties("table-cell", styleName, "table-cell-properties", func(p *xmlx.Node) {
			if fill := p.Get(fo, "background-color"); strings.HasPrefix(fill, "#") {
				st.Fill = fill[1:]
			}
			st.Wrap = p.Get(fo, "wrap-option") == "wrap"
			st.VAlign = p.Get(style, "vertical-align")
			if st.VAlign == "middle" {
				st.VAlign = "center"
			}
		})
		a.properties("table-cell", styleName, "paragraph-properties", func(p *xmlx.Node) {
			st.HAlign = p.Get(fo, "text-align")
			switch st.HAlign {
			case "start":
				st.HAlign = "left"
			case "end":
				st.HAlign = "right"
			}
		})
		if st != (sheet.Style{}) {
			var err error
			id, err = book.ImportStyle(st)
			if err != nil {
				return cell, err
			}
		}
		styles[styleName] = id
	}
	cell.StyleID = id
	return cell, nil
}

func SaveSheet(ctx context.Context, name string, book *sheet.Workbook) error {
	o := new(output)
	styles := map[int]string{}
	for _, ws := range book.Sheets() {
		if err := ctx.Err(); err != nil {
			return err
		}
		o.body.WriteString("<table:table" + attr("table:name", ws.Name()) + ">")
		o.writeSheetPictures(book, ws)
		row, col := -1, 0
		all := sheet.Range{End: sheet.Ref{Row: sheet.MaxRows - 1, Col: sheet.MaxCols - 1}}
		ws.IterStyled(all, func(r, c int, cell sheet.Cell) bool {
			if ctx.Err() != nil {
				return false
			}
			if r != row {
				if row >= 0 {
					o.body.WriteString("</table:table-row>")
				}
				if r > row+1 {
					fmt.Fprintf(&o.body, `<table:table-row table:number-rows-repeated="%d"><table:table-cell/></table:table-row>`, r-row-1)
				}
				o.body.WriteString("<table:table-row>")
				row, col = r, 0
			}
			if c > col {
				fmt.Fprintf(&o.body, `<table:table-cell table:number-columns-repeated="%d"/>`, c-col)
			}
			col = c + 1
			if cell.StyleID != 0 && styles[cell.StyleID] == "" {
				styleName := fmt.Sprintf("C%d", len(styles)+1)
				styles[cell.StyleID] = styleName
				o.writeCellStyle(styleName, book.Style(cell.StyleID))
			}
			o.writeCell(cell, styles[cell.StyleID])
			return true
		})
		if row >= 0 {
			o.body.WriteString("</table:table-row>")
		} else {
			o.body.WriteString("<table:table-row><table:table-cell/></table:table-row>")
		}
		o.body.WriteString("</table:table>")
	}
	return o.save(ctx, name, "spreadsheet", "")
}

func (o *output) writeCellStyle(name string, st sheet.Style) {
	font := attr("fo:font-family", st.Font.Name)
	if st.Font.Size > 0 {
		font += attr("fo:font-size", pt(st.Font.Size))
	}
	if st.Font.Bold {
		font += attr("fo:font-weight", "bold")
	}
	if st.Font.Italic {
		font += attr("fo:font-style", "italic")
	}
	if st.Font.Strike {
		font += attr("style:text-line-through-style", "solid")
	}
	if st.Font.Underline != "" && st.Font.Underline != "none" {
		font += attr("style:text-underline-style", "solid")
	}
	if len(st.Font.Color) == 6 {
		font += attr("fo:color", "#"+st.Font.Color)
	}
	cell := ""
	if len(st.Fill) == 6 {
		cell += attr("fo:background-color", "#"+st.Fill)
	}
	if st.Wrap {
		cell += attr("fo:wrap-option", "wrap")
	}
	if st.VAlign == "center" {
		st.VAlign = "middle"
	}
	cell += attr("style:vertical-align", st.VAlign)
	fmt.Fprintf(&o.auto, `<style:style style:name="%s" style:family="table-cell"><style:table-cell-properties%s/><style:paragraph-properties%s/><style:text-properties%s/></style:style>`,
		name, cell, attr("fo:text-align", st.HAlign), font)
}

func (o *output) writeCell(cell sheet.Cell, styleName string) {
	props := attr("table:style-name", styleName)
	if cell.Formula != "" {
		props += attr("table:formula", writeFormula(cell.Formula))
	}
	var content string
	switch v := cell.Value; v.Kind {
	case sheet.Number:
		props += attr("office:value-type", "float") + attr("office:value", decimal(v.Num))
	case sheet.Bool:
		props += attr("office:value-type", "boolean") + attr("office:boolean-value", strconv.FormatBool(v.Bool))
	case sheet.String, sheet.Error:
		props += attr("office:value-type", "string")
		content = "<text:p>" + styledText(v.Str, "") + "</text:p>"
	}
	o.body.WriteString("<table:table-cell" + props + ">" + content + "</table:table-cell>")
}
