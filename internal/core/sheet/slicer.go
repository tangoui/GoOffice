package sheet

import (
	"bytes"
	"encoding/xml"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/xmlx"
)

type SlicerTarget struct {
	Sheet, Name string
	Fields      []string
}

type Slicer struct {
	Sheet, Name, Caption, TargetSheet, Target, Field string
	At                                               Ref
	Choices, Selected                                []Value
	cache                                            string
}

type InsertTable struct {
	Sheet string
	Range Range
}

func (op InsertTable) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	region, err := localRange(op.Range, ws)
	if err != nil || region.Start.Row == region.End.Row {
		return nil, i18n.Error("sheet.m6.invalidRange")
	}
	if ws.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	return w.reshape(Change{Sheet: ws.name, Rng: region, Structural: true}, [2]string{}, func() error {
		return w.file.AddTable(ws.name, &excelize.Table{Range: advancedRangeText(region), StyleName: "TableStyleMedium4"})
	})
}

type slicerSource struct {
	ws        *Sheet
	region    Range
	fields    []string
	pivot     *excelize.PivotTableOptions
	table     bool
	totalsRow bool
}

func (w *Workbook) slicerTables(s *Sheet) []excelize.Table {
	// Excelize otherwise loads all worksheet cells just to look up table parts.
	if !s.hasTableParts {
		return nil
	}
	tables, _ := w.file.GetTables(s.name)
	return tables
}

func (w *Workbook) slicerSources(name string) map[string]slicerSource {
	sources := make(map[string]slicerSource)
	ws := w.Sheet(name)
	if ws == nil {
		return sources
	}
	for _, table := range w.slicerTables(ws) {
		region, err := ParseRange(table.Range)
		if err != nil {
			continue
		}
		if fields, err := w.PivotHeaders(name, region); err == nil {
			_, node := w.findSlicerPart("xl/tables/", "table", table.Name)
			sources[table.Name] = slicerSource{ws: ws, region: region, fields: fields, table: true,
				totalsRow: node != nil && (node.Int("", "totalsRowCount") > 0 || xmlTrue(node.Get("", "totalsRowShown")))}
		}
	}
	pivots, _ := w.file.GetPivotTables(name)
	for _, pivot := range pivots {
		region, err := ParseRange(pivot.DataRange)
		if err != nil {
			for _, s := range w.sheets {
				for _, table := range w.slicerTables(s) {
					if table.Name == pivot.DataRange {
						region, err = ParseRange(table.Range)
						region.Start.Sheet = s.name
					}
				}
			}
		}
		source := w.Sheet(region.Start.Sheet)
		if source == nil || err != nil {
			continue
		}
		if fields, err := w.PivotHeaders(source.name, region); err == nil {
			sources[pivot.Name] = slicerSource{ws: source, region: region, fields: fields, pivot: &pivot}
		}
	}
	return sources
}

func (w *Workbook) SlicerTargets() []SlicerTarget {
	var targets []SlicerTarget
	for _, s := range w.sheets {
		sources := w.slicerSources(s.name)
		names := make([]string, 0, len(sources))
		for name := range sources {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			targets = append(targets, SlicerTarget{s.name, name, sources[name].fields})
		}
	}
	return targets
}

type InsertSlicer struct {
	Sheet, TargetSheet, Target, Field string
	At                                Ref
}

func (op InsertSlicer) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	source := w.slicerSources(op.TargetSheet)[op.Target]
	if !op.At.Valid() || source.ws == nil || !slices.Contains(source.fields, op.Field) {
		return nil, i18n.Error("sheet.m6.slicerSource")
	}
	if ws.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	return w.reshape(Change{Sheet: ws.name, Structural: true}, [2]string{}, func() error {
		if err := w.file.AddSlicer(ws.name, &excelize.SlicerOptions{
			Name: op.Field, Caption: op.Field, Cell: FormatRef(Ref{Row: op.At.Row, Col: op.At.Col}),
			TableSheet: op.TargetSheet, TableName: op.Target, Width: 180, Height: 160,
		}); err != nil {
			return err
		}
		if source.pivot == nil {
			return nil
		}
		if _, err := w.file.WriteToBuffer(); err != nil {
			return err
		}
		for _, slicer := range w.Slicers(ws.name) {
			if slicer.Target == op.Target && slicer.Field == op.Field && slicer.At.Row == op.At.Row && slicer.At.Col == op.At.Col {
				return w.updateSlicerCache(slicer, source, valuesSet(slicer.Selected))
			}
		}
		return nil
	})
}

type slicerXML struct {
	Slicers []struct {
		Name  string `xml:"name,attr"`
		Cache string `xml:"cache,attr"`
	} `xml:"slicer"`
}

func (w *Workbook) Slicers(name string) []Slicer {
	options, _ := w.file.GetSlicers(name)
	if len(options) == 0 {
		return nil
	}
	cacheNames := make(map[string]string)
	w.file.Pkg.Range(func(k, v any) bool {
		if strings.HasPrefix(k.(string), "xl/slicers/") {
			var part slicerXML
			if xml.Unmarshal(v.([]byte), &part) == nil {
				for _, s := range part.Slicers {
					cacheNames[s.Name] = s.Cache
				}
			}
		}
		return true
	})
	sources := make(map[string]map[string]slicerSource)
	out := make([]Slicer, 0, len(options))
	for _, option := range options {
		cache := cacheNames[option.Name]
		_, root := w.findSlicerPart("xl/slicerCaches/", "slicerCacheDefinition", cache)
		if root == nil {
			continue
		}
		field := root.Get("", "sourceName")
		if sources[option.TableSheet] == nil {
			sources[option.TableSheet] = w.slicerSources(option.TableSheet)
		}
		source := sources[option.TableSheet][option.TableName]
		index := slices.Index(source.fields, field)
		at, err := ParseRef(option.Cell)
		if source.ws == nil || index < 0 || err != nil {
			continue
		}
		s := Slicer{Sheet: name, Name: option.Name, Caption: option.Caption, TargetSheet: option.TableSheet,
			Target: option.TableName, Field: field, At: at, cache: cache, Choices: source.choices(index)}
		s.Selected = w.slicerSelection(s, source, root, index)
		out = append(out, s)
	}
	return out
}

func (s slicerSource) choices(index int) []Value {
	values := pivotLabels{keys: make(map[Value]int)}
	for row := s.region.Start.Row + 1; row <= s.lastRow(); row++ {
		values.index(s.ws.Cell(row, s.region.Start.Col+index).Value)
	}
	return values.values
}

func (s slicerSource) lastRow() int {
	if s.totalsRow {
		return s.region.End.Row - 1
	}
	return s.region.End.Row
}

func (w *Workbook) findSlicerPart(prefix, tag, name string) (string, *xmlx.Node) {
	var filename string
	var root *xmlx.Node
	w.file.Pkg.Range(func(k, v any) bool {
		key := k.(string)
		if !strings.HasPrefix(key, prefix) || !strings.HasSuffix(key, ".xml") {
			return true
		}
		part, err := xmlx.Parse(v.([]byte))
		if err == nil && part.Name.Local == tag && part.Get("", "name") == name {
			filename, root = key, part
			return false
		}
		return true
	})
	return filename, root
}

func storeSlicerPart(w *Workbook, filename string, root *xmlx.Node) error {
	var out bytes.Buffer
	if err := root.Encode(&out); err != nil {
		return err
	}
	w.file.Pkg.Store(filename, out.Bytes())
	return nil
}

func valuesSet(values []Value) map[Value]bool {
	out := make(map[Value]bool, len(values))
	for _, v := range values {
		out[comparisonKey(v)] = true
	}
	return out
}

func (w *Workbook) slicerSelection(s Slicer, source slicerSource, root *xmlx.Node, index int) []Value {
	if source.table {
		_, table := w.findSlicerPart("xl/tables/", "table", s.Target)
		if table != nil {
			if filters := tableFilterColumn(table, index).Child(table.Namespace(), "filters"); filters != nil {
				var selected []Value
				labels := make(map[string]bool)
				for _, filter := range filters.Elements(table.Namespace(), "filter") {
					labels[strings.ToLower(filter.Get("", "val"))] = true
				}
				for _, choice := range s.Choices {
					if choice.Kind == Empty && xmlTrue(filters.Get("", "blank")) || labels[strings.ToLower(valueText(choice))] {
						selected = append(selected, choice)
					}
				}
				return selected
			}
		}
		return nil
	}
	_, _, shared := w.pivotSlicerShared(s, index)
	values := sharedValues(shared)
	if len(values) == 0 {
		return nil
	}
	items := root.Child(spreadsheetX14, "data").Child(spreadsheetX14, "tabular").Child(spreadsheetX14, "items")
	var selected []Value
	for _, item := range items.Elements(spreadsheetX14, "i") {
		i, err := strconv.Atoi(item.Get("", "x"))
		if err == nil && i >= 0 && i < len(values) && xmlTrue(item.Get("", "s")) {
			selected = append(selected, values[i])
		}
	}
	if len(selected) >= len(s.Choices) {
		return nil
	}
	return selected
}

func xmlTrue(v string) bool { return v == "1" || v == "true" }

func (w *Workbook) pivotSlicerShared(s Slicer, index int) (string, *xmlx.Node, *xmlx.Node) {
	pivotFile, _ := w.findSlicerPart("xl/pivotTables/", "pivotTableDefinition", s.Target)
	relFile := path.Join(path.Dir(pivotFile), "_rels", path.Base(pivotFile)+".rels")
	data, ok := w.file.Pkg.Load(relFile)
	if !ok {
		return "", nil, nil
	}
	var rels struct {
		Relationships []relationship `xml:"Relationship"`
	}
	if xml.Unmarshal(data.([]byte), &rels) != nil {
		return "", nil, nil
	}
	for _, rel := range rels.Relationships {
		if rel.kind() != "pivotCacheDefinition" {
			continue
		}
		filename := rel.part(pivotFile)
		data, ok := w.file.Pkg.Load(filename)
		if !ok {
			continue
		}
		root, err := xmlx.Parse(data.([]byte))
		if err != nil {
			continue
		}
		ns := root.Namespace()
		fields := root.Child(ns, "cacheFields").Elements(ns, "cacheField")
		if index >= 0 && index < len(fields) {
			field := fields[index]
			shared := field.Child(ns, "sharedItems")
			if shared == nil {
				field.Children = append(field.Children, xmlx.NewElement(field, ns, "", "sharedItems"))
				shared = &field.Children[len(field.Children)-1]
			}
			return filename, root, shared
		}
	}
	return "", nil, nil
}

func sharedValues(shared *xmlx.Node) []Value {
	var values []Value
	if shared == nil {
		return values
	}
	for _, item := range shared.Children {
		if item.Kind != xmlx.Element {
			continue
		}
		text := item.Get("", "v")
		switch item.Name.Local {
		case "s", "d":
			values = append(values, Value{Kind: String, Str: text})
		case "e":
			values = append(values, Value{Kind: Error, Str: text})
		case "n":
			number, _ := strconv.ParseFloat(text, 64)
			values = append(values, Value{Kind: Number, Num: number})
		case "b":
			values = append(values, Value{Kind: Bool, Bool: xmlTrue(text)})
		default:
			values = append(values, Value{})
		}
	}
	return values
}

func (w *Workbook) updateSlicerCache(s Slicer, source slicerSource, selected map[Value]bool) error {
	filename, root := w.findSlicerPart("xl/slicerCaches/", "slicerCacheDefinition", s.cache)
	col := slices.Index(source.fields, s.Field)
	items := root.Child(spreadsheetX14, "data").Child(spreadsheetX14, "tabular").Child(spreadsheetX14, "items")
	cacheFile, cache, shared := w.pivotSlicerShared(s, col)
	if items == nil || shared == nil {
		return i18n.Error("sheet.m6.slicerSource")
	}
	values := sharedValues(shared)
	indexes := make(map[Value]int, len(values))
	for i, v := range values {
		indexes[comparisonKey(v)] = i
	}
	items.Children = nil
	for _, v := range s.Choices {
		key := comparisonKey(v)
		i, found := indexes[key]
		if !found {
			i = len(values)
			values = append(values, v)
			tag := [...]string{"m", "n", "s", "b", "e"}[v.Kind]
			entry := xmlx.NewElement(shared, shared.Namespace(), "", tag)
			if v.Kind != Empty {
				text := valueText(v)
				if v.Kind == Bool {
					text = strconv.FormatBool(v.Bool)
				}
				entry.SetAttr("", "", "v", text)
			}
			shared.Children = append(shared.Children, entry)
		}
		item := xmlx.NewElement(items, spreadsheetX14, "x14", "i")
		item.SetAttr("", "", "x", strconv.Itoa(i))
		if len(selected) == 0 || selected[key] {
			item.SetAttr("", "", "s", "1")
		}
		items.Children = append(items.Children, item)
	}
	items.SetAttr("", "", "count", strconv.Itoa(len(items.Children)))
	shared.SetAttr("", "", "count", strconv.Itoa(len(values)))
	if err := storeSlicerPart(w, cacheFile, cache); err != nil {
		return err
	}
	return storeSlicerPart(w, filename, root)
}

type FilterSlicer struct {
	Slicer Slicer
	Values []Value
}

func (op FilterSlicer) Apply(w *Workbook) (Op, error) {
	for _, slicer := range w.Slicers(op.Slicer.Sheet) {
		if slicer.Name != op.Slicer.Name {
			continue
		}
		source := w.slicerSources(slicer.TargetSheet)[slicer.Target]
		target := w.Sheet(slicer.TargetSheet)
		if target.Protected() {
			return nil, i18n.Error("sheet.m6.protected")
		}
		selected := valuesSet(op.Values)
		choices := valuesSet(slicer.Choices)
		for key := range selected {
			if !choices[key] {
				return nil, i18n.Error("sheet.m6.slicerSource")
			}
		}
		return w.reshape(Change{Sheet: target.name, Structural: true}, [2]string{}, func() error {
			if source.table {
				return w.filterTableSlicer(slicer, source, selected)
			}
			if err := w.updateSlicerCache(slicer, source, selected); err != nil {
				return err
			}
			return w.filterPivotSlicer(slicer, source)
		})
	}
	return nil, i18n.Error("sheet.m6.slicerSource")
}

func tableFilterColumn(root *xmlx.Node, col int) *xmlx.Node {
	ns := root.Namespace()
	for _, entry := range root.Child(ns, "autoFilter").Elements(ns, "filterColumn") {
		if entry.Get("", "colId") == strconv.Itoa(col) {
			return entry
		}
	}
	return nil
}

func (w *Workbook) filterTableSlicer(s Slicer, source slicerSource, selected map[Value]bool) error {
	filename, root := w.findSlicerPart("xl/tables/", "table", s.Target)
	if root == nil {
		return i18n.Error("sheet.m6.slicerSource")
	}
	ns := root.Namespace()
	index := slices.Index(source.fields, s.Field)
	autofilter := root.Child(ns, "autoFilter")
	if autofilter == nil {
		filter := xmlx.NewElement(root, ns, "", "autoFilter")
		region := source.region
		region.End.Row = source.lastRow()
		filter.SetAttr("", "", "ref", advancedRangeText(region))
		root.Children = append([]xmlx.Node{filter}, root.Children...)
		autofilter = &root.Children[0]
	}
	colID := strconv.Itoa(index)
	autofilter.Children = slices.DeleteFunc(autofilter.Children, func(n xmlx.Node) bool {
		return n.Is(ns, "filterColumn") && n.Get("", "colId") == colID
	})
	if len(selected) != 0 {
		col := xmlx.NewElement(autofilter, ns, "", "filterColumn")
		col.SetAttr("", "", "colId", colID)
		filters := xmlx.NewElement(&col, ns, "", "filters")
		for _, choice := range s.Choices {
			if !selected[comparisonKey(choice)] {
				continue
			}
			if choice.Kind == Empty {
				filters.SetAttr("", "", "blank", "1")
				continue
			}
			filter := xmlx.NewElement(&filters, ns, "", "filter")
			filter.SetAttr("", "", "val", valueText(choice))
			filters.Children = append(filters.Children, filter)
		}
		col.Children = append(col.Children, filters)
		autofilter.Children = append(autofilter.Children, col)
	}
	previous := valuesSet(s.Selected)
	other := w.slicerMatches(s, source)
	for row := source.region.Start.Row + 1; row <= source.lastRow(); row++ {
		key := comparisonKey(source.ws.Cell(row, source.region.Start.Col+index).Value)
		pass := (len(selected) == 0 || selected[key]) && other(row)
		if pass && (len(previous) == 0 || previous[key]) {
			continue
		}
		if err := w.file.SetRowVisible(source.ws.name, row+1, pass); err != nil {
			return err
		}
	}
	return storeSlicerPart(w, filename, root)
}

func (w *Workbook) slicerMatches(s Slicer, source slicerSource) func(int) bool {
	type selection struct {
		column int
		values map[Value]bool
	}
	var active []selection
	for _, ws := range w.sheets {
		for _, candidate := range w.Slicers(ws.name) {
			if candidate.Target != s.Target || candidate.TargetSheet != s.TargetSheet || len(candidate.Selected) == 0 ||
				source.table && candidate.Field == s.Field {
				continue
			}
			col := source.region.Start.Col + slices.Index(source.fields, candidate.Field)
			active = append(active, selection{col, valuesSet(candidate.Selected)})
		}
	}
	return func(row int) bool {
		for _, filter := range active {
			if !filter.values[comparisonKey(source.ws.Cell(row, filter.column).Value)] {
				return false
			}
		}
		return true
	}
}

func (w *Workbook) filterPivotSlicer(s Slicer, source slicerSource) error {
	pivot := source.pivot
	if len(pivot.Data) != 1 || len(pivot.Rows) > 1 || len(pivot.Columns) > 1 || len(pivot.Filter) > 1 {
		return i18n.Error("sheet.m6.slicerPivotLayout")
	}
	body, err := ParseRange(pivot.PivotTableRange)
	if err != nil {
		return err
	}
	field := func(fields []excelize.PivotTableField) (string, int) {
		if len(fields) > 0 {
			name := fields[0].Data
			if index := slices.Index(source.fields, name); index >= 0 {
				return name, source.region.Start.Col + index
			}
		}
		return "", -1
	}
	row, rowCol := field(pivot.Rows)
	column, colCol := field(pivot.Columns)
	filter, filterCol := field(pivot.Filter)
	value, valueCol := field(pivot.Data)
	if valueCol < 0 {
		return i18n.Error("sheet.m6.slicerPivotLayout")
	}
	op := InsertPivotTable{Row: row, Column: column, Value: value, Filter: filter,
		Aggregate: PivotAggregate(strings.ToLower(pivot.Data[0].Subtotal))}
	target := w.Sheet(s.TargetSheet)
	top, left, bottom, right := body.Limits()
	if filterCol >= 0 && top >= 2 {
		top -= 2
		caption := target.Cell(top, left+1).Value.Str
		for _, option := range source.choices(filterCol - source.region.Start.Col) {
			if pivotLabel(option) == caption {
				op.FilterValue = &option
				break
			}
		}
	}
	fields := pivotFields{rowCol, colCol, valueCol, filterCol}
	rows, err := op.summarizeMatching(source.ws, source.region, fields, w.slicerMatches(s, source))
	if err != nil {
		return err
	}
	for row := top; row <= bottom; row++ {
		for col := left; col <= right; col++ {
			var value any
			if row-top < len(rows) && col-left < len(rows[row-top]) {
				value = rows[row-top][col-left]
			}
			if err := w.file.SetCellValue(target.name, FormatRef(Ref{Row: row, Col: col}), value); err != nil {
				return err
			}
		}
	}
	return nil
}
