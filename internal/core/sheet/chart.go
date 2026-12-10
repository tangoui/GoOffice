package sheet

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/chart"
	"onepage-office/internal/core/ooxml/xmlx"
)

type WorksheetChart struct {
	ID               string
	Model            chart.Model
	Source           Range
	Anchor, End      Ref
	X, Y, EndX, EndY float64
	Width, Height    float64
	drawing, relID   string
}

type AddChart struct {
	Sheet  string
	Anchor Ref
	Source Range
	Kind   chart.Kind
}

type EditChart struct {
	Sheet, ID string
	Source    Range
	Kind      chart.Kind
}

type MoveChart struct {
	Sheet, ID string
	Anchor    Ref
}

func (op MoveChart) Apply(w *Workbook) (Op, error) {
	if !op.Anchor.Valid() {
		return nil, errors.New("图表位置无效")
	}
	item, ok := w.findChart(op.Sheet, op.ID)
	if !ok {
		return nil, errors.New("找不到图表")
	}
	root, err := xmlx.Parse(w.partBytes(item.drawing))
	if err != nil {
		return nil, err
	}
	ns := root.Namespace()
	for i := range root.Children {
		anchor := &root.Children[i]
		if drawingChartID(anchor, ns) == item.relID {
			for _, key := range []string{"from", "to"} {
				marker := anchor.Child(ns, key)
				if marker == nil {
					continue
				}
				ref, _, _ := chartMarker(marker, ns)
				col := min(MaxCols-1, ref.Col+op.Anchor.Col-item.Anchor.Col)
				row := min(MaxRows-1, ref.Row+op.Anchor.Row-item.Anchor.Row)
				marker.Child(ns, "col").SetText(strconv.Itoa(col))
				marker.Child(ns, "row").SetText(strconv.Itoa(row))
			}
			var data bytes.Buffer
			if err := root.Encode(&data); err != nil {
				return nil, err
			}
			return w.sheetLayout(op.Sheet, func(string) error {
				w.file.Drawings.Delete(item.drawing)
				w.file.Pkg.Store(item.drawing, data.Bytes())
				return nil
			})
		}
	}
	return nil, errors.New("找不到图表锚点")
}

var chartKinds = map[chart.Kind]excelize.ChartType{
	chart.Column: excelize.Col, chart.Bar: excelize.Bar, chart.Line: excelize.Line,
	chart.Pie: excelize.Pie, chart.Doughnut: excelize.Doughnut,
}

func (op AddChart) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if !op.Anchor.Valid() {
		return nil, errors.New("图表位置无效")
	}
	_, refs, err := workbookChartModel(ws, op.Source, op.Kind)
	if err != nil {
		return nil, err
	}
	opts := excelize.Chart{
		Type: chartKinds[op.Kind], Dimension: excelize.ChartDimension{Width: 400, Height: 245},
		Series: make([]excelize.ChartSeries, len(refs)),
	}
	for i, ref := range refs {
		opts.Series[i] = excelize.ChartSeries{Name: ref.Name, Categories: ref.Categories, Values: ref.Values}
	}
	return w.sheetLayout(op.Sheet, func(name string) error {
		return w.file.AddChart(name, FormatRef(op.Anchor), &opts)
	})
}

func (op EditChart) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if _, ok := w.findChart(op.Sheet, op.ID); !ok {
		return nil, errors.New("找不到图表")
	}
	model, refs, err := workbookChartModel(ws, op.Source, op.Kind)
	if err != nil {
		return nil, err
	}
	data, err := model.Referenced(refs)
	if err != nil {
		return nil, err
	}
	return w.sheetLayout(op.Sheet, func(string) error {
		w.file.Pkg.Store(op.ID, data)
		return nil
	})
}

func workbookChartModel(ws *Sheet, selected Range, kind chart.Kind) (chart.Model, []chart.Reference, error) {
	top, left, bottom, right := selected.Limits()
	if !selected.Start.Valid() || !selected.End.Valid() || bottom-top > 10000 || right-left > 150 {
		return chart.Model{}, nil, errors.New("请选择较小的图表数据区域")
	}
	if _, ok := chartKinds[kind]; !ok {
		return chart.Model{}, nil, chart.ErrUnsupported
	}
	row := top
	firstValue := left
	if right > left {
		firstValue++
	}
	for c := firstValue; c <= right && row == top; c++ {
		if ws.Cell(top, c).Value.Kind == String {
			row++
		}
	}
	if row > bottom {
		return chart.Model{}, nil, errors.New("所选区域没有数值")
	}
	result := chart.Model{Kind: kind}
	var refs []chart.Reference
	for col := firstValue; col <= right; col++ {
		series := chart.Series{}
		reference := chart.Reference{Values: worksheetFormula(ws.name, row, col, bottom)}
		if row != top {
			series.Name = displayChartCell(ws.Cell(top, col))
			reference.Name = worksheetFormula(ws.name, top, col, top)
		}
		if firstValue > left {
			reference.Categories = worksheetFormula(ws.name, row, left, bottom)
		}
		hasNumber := false
		for i := row; i <= bottom; i++ {
			if reference.Categories != "" {
				series.Categories = append(series.Categories, displayChartCell(ws.Cell(i, left)))
			}
			cell := ws.Cell(i, col)
			value := 0.0
			if cell.Value.Kind == Number {
				value, hasNumber = cell.Value.Num, true
			}
			series.Values = append(series.Values, value)
		}
		if hasNumber {
			result.Series = append(result.Series, series)
			refs = append(refs, reference)
			if kind == chart.Pie {
				break
			}
		}
	}
	return result, refs, result.Validate()
}

func worksheetFormula(name string, row, col, endRow int) string {
	column, _ := excelize.ColumnNumberToName(col + 1)
	quoted := "'" + strings.ReplaceAll(name, "'", "''") + "'"
	first := fmt.Sprintf("%s!$%s$%d", quoted, column, row+1)
	if row == endRow {
		return first
	}
	return fmt.Sprintf("%s:$%s$%d", first, column, endRow+1)
}

func displayChartCell(cell Cell) string {
	switch cell.Value.Kind {
	case Number:
		return strconv.FormatFloat(cell.Value.Num, 'g', -1, 64)
	case String, Error:
		return cell.Value.Str
	case Bool:
		return strings.ToUpper(strconv.FormatBool(cell.Value.Bool))
	default:
		return ""
	}
}

func (w *Workbook) resolveChartFormula(ref, fallbackSheet string) (*Sheet, Range, bool) {
	ref = strings.TrimPrefix(ref, "=")
	if i := strings.LastIndex(ref, "!"); i >= 0 {
		fallbackSheet, ref = ref[:i], ref[i+1:]
		fallbackSheet = strings.ReplaceAll(strings.Trim(fallbackSheet, "'"), "''", "'")
	}
	rng, err := ParseRange(ref)
	ws := w.Sheet(fallbackSheet)
	top, left, bottom, right := rng.Limits()
	valid := err == nil && ws != nil && (right == left || top == bottom)
	return ws, rng, valid && bottom-top <= 100000
}

func (w *Workbook) chartFormulaValues(ref, sheet string) ([]string, bool) {
	ws, rng, ok := w.resolveChartFormula(ref, sheet)
	if !ok {
		return nil, false
	}
	top, left, bottom, right := rng.Limits()
	values := make([]string, 0, (bottom-top+1)*(right-left+1))
	for r := top; r <= bottom; r++ {
		for c := left; c <= right; c++ {
			values = append(values, displayChartCell(ws.Cell(r, c)))
		}
	}
	return values, true
}

func (w *Workbook) Charts(sheet string) []WorksheetChart {
	ws := w.Sheet(sheet)
	if ws == nil {
		return nil
	}
	var result []WorksheetChart
	for _, drawing := range w.relatedDrawingParts(ws.part, "drawing") {
		root, err := xmlx.Parse(w.partBytes(drawing))
		if err != nil {
			continue
		}
		xdr := root.Namespace()
		links := w.relatedDrawingParts(drawing, "chart")
		for _, anchor := range root.Children {
			if anchor.Name.Local != "twoCellAnchor" && anchor.Name.Local != "oneCellAnchor" {
				continue
			}
			id := drawingChartID(&anchor, xdr)
			part := links[id]
			if part == "" {
				continue
			}
			src := w.partBytes(part)
			model, err := chart.ReadWithSource(src, func(formula string) ([]string, bool) {
				return w.chartFormulaValues(formula, sheet)
			})
			if err != nil {
				continue
			}
			from, to := anchor.Child(xdr, "from"), anchor.Child(xdr, "to")
			pos, x, y := chartMarker(from, xdr)
			end, ex, ey := chartMarker(to, xdr)
			ext := anchor.Child(xdr, "ext")
			result = append(result, WorksheetChart{ID: part, Anchor: pos, End: end, X: x, Y: y, EndX: ex, EndY: ey,
				Width: float64(ext.Int64("", "cx")) / 9525, Height: float64(ext.Int64("", "cy")) / 9525,
				Model: model, Source: w.chartSource(src, sheet), drawing: drawing, relID: id})
		}
	}
	return result
}

func (w *Workbook) findChart(sheet, id string) (WorksheetChart, bool) {
	for _, item := range w.Charts(sheet) {
		if item.ID == id {
			return item, true
		}
	}
	return WorksheetChart{}, false
}

func drawingChartID(anchor *xmlx.Node, xdr string) string {
	frame := anchor.Child(xdr, "graphicFrame")
	for _, ns := range []string{drawingNamespace, "http://purl.oclc.org/ooxml/drawingml/main"} {
		data := frame.Child(ns, "graphic").Child(ns, "graphicData")
		chart := data.Child(data.Get("", "uri"), "chart")
		if id := chart.Get(officeRelationships, "id"); id != "" {
			return id
		}
		if id := chart.Get(strictOfficeRelationships, "id"); id != "" {
			return id
		}
	}
	return ""
}

func chartMarker(marker *xmlx.Node, ns string) (position Ref, x, y float64) {
	num := func(key string) int {
		value, _ := strconv.Atoi(marker.Child(ns, key).Content())
		return value
	}
	return Ref{Row: num("row"), Col: num("col")}, float64(num("colOff")) / 9525, float64(num("rowOff")) / 9525
}

const (
	drawingNamespace          = "http://schemas.openxmlformats.org/drawingml/2006/main"
	officeRelationships       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	strictOfficeRelationships = "http://purl.oclc.org/ooxml/officeDocument/relationships"
)

func (w *Workbook) partBytes(name string) []byte {
	value, ok := w.file.Pkg.Load(name)
	if !ok {
		return nil
	}
	out, _ := value.([]byte)
	return out
}

func (w *Workbook) relatedDrawingParts(part, kind string) map[string]string {
	relPath := path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")
	root, err := xmlx.Parse(w.partBytes(relPath))
	if err != nil {
		return nil
	}
	result := map[string]string{}
	for _, item := range root.Elements(root.Namespace(), "Relationship") {
		rel := relationship{ID: item.Get("", "Id"), Type: item.Get("", "Type"), Target: item.Get("", "Target"), Mode: item.Get("", "TargetMode")}
		if rel.Mode != "External" && rel.kind() == kind {
			result[rel.ID] = rel.part(part)
		}
	}
	return result
}

func (w *Workbook) chartSource(data []byte, sheet string) Range {
	root, err := xmlx.Parse(data)
	if err != nil {
		return Range{}
	}
	ws := w.Sheet(sheet)
	ns := root.Namespace()
	var result Range
	found := false
	var walk func(*xmlx.Node)
	walk = func(n *xmlx.Node) {
		if n.Is(ns, "f") {
			source, rng, ok := w.resolveChartFormula(n.Content(), sheet)
			if ok && source == ws {
				if !found {
					result, found = rng, true
				} else {
					result.Start.Row = min(result.Start.Row, rng.Start.Row)
					result.Start.Col = min(result.Start.Col, rng.Start.Col)
					result.End.Row = max(result.End.Row, rng.End.Row)
					result.End.Col = max(result.End.Col, rng.End.Col)
				}
			}
			return
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(root)
	return result
}
