package sheet

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/xmlx"
)

type DuplicateCount struct {
	Value Value
	Count int
}

// DuplicateCounts returns repeated values in first-occurrence order.
func (s *Sheet) DuplicateCounts(region Range) []DuplicateCount {
	var counts []DuplicateCount
	indices := make(map[Value]int)
	s.Iter(region, func(_, _ int, cell Cell) bool {
		if cell.Value.Kind == Empty || cell.Value.Kind == String && cell.Value.Str == "" {
			return true
		}
		key := comparisonKey(cell.Value)
		index, known := indices[key]
		if !known {
			index = len(counts)
			indices[key] = index
			counts = append(counts, DuplicateCount{Value: cell.Value})
		}
		counts[index].Count++
		return true
	})
	return slices.DeleteFunc(counts, func(entry DuplicateCount) bool { return entry.Count < 2 })
}

type ClearDuplicateHighlights struct {
	Sheet string
	Range Range
}

func (op ClearDuplicateHighlights) Apply(w *Workbook) (Op, error) {
	ws, region, err := w.dataSource(DataSource{op.Sheet, op.Range})
	if err != nil {
		return nil, err
	}
	if ws.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	return w.editDuplicateRules(ws, region, func(root *xmlx.Node) error {
		ns := root.Namespace()
		var additions []xmlx.Node
		for _, group := range root.Elements(ns, "conditionalFormatting") {
			hasDuplicates := slices.ContainsFunc(group.Children, func(rule xmlx.Node) bool {
				return rule.Is(ns, "cfRule") && rule.Get("", "type") == "duplicateValues"
			})
			if !hasDuplicates {
				continue
			}
			for _, ref := range strings.Fields(group.Get("", "sqref")) {
				target, err := ParseRange(ref)
				if err != nil || !pivotOverlaps(region, target) {
					continue
				}
				if !containsDuplicateRange(region, target) {
					return i18n.Error("sheet.dropdown.fullRuleRange")
				}
			}
			var retained []string
			for _, ref := range strings.Fields(group.Get("", "sqref")) {
				target, err := ParseRange(ref)
				if err != nil || !containsDuplicateRange(region, target) {
					retained = append(retained, ref)
				}
			}
			if len(retained) == len(strings.Fields(group.Get("", "sqref"))) {
				continue
			}
			if len(retained) != 0 {
				remaining := *group
				remaining.Children = slices.DeleteFunc(slices.Clone(remaining.Children), func(rule xmlx.Node) bool {
					return !rule.Is(ns, "cfRule") || rule.Get("", "type") != "duplicateValues"
				})
				remaining.SetAttr("", "", "sqref", strings.Join(retained, " "))
				additions = append(additions, remaining)
			}
			group.Children = slices.DeleteFunc(group.Children, func(rule xmlx.Node) bool {
				return rule.Is(ns, "cfRule") && rule.Get("", "type") == "duplicateValues"
			})
		}
		if len(additions) != 0 {
			at := slices.IndexFunc(root.Children, func(node xmlx.Node) bool { return node.Is(ns, "conditionalFormatting") })
			root.Children = slices.Insert(root.Children, at, additions...)
		}
		root.Children = slices.DeleteFunc(root.Children, func(group xmlx.Node) bool {
			return group.Is(ns, "conditionalFormatting") && len(group.Elements(ns, "cfRule")) == 0
		})
		return nil
	})
}

type SetDuplicateEntryRule struct {
	Sheet string
	Range Range
	Clear bool
}

func (op SetDuplicateEntryRule) Apply(w *Workbook) (Op, error) {
	ws, region, err := w.dataSource(DataSource{op.Sheet, op.Range})
	if err != nil {
		return nil, err
	}
	if ws.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	if op.Clear {
		return w.editDuplicateRules(ws, region, func(root *xmlx.Node) error {
			ns := root.Namespace()
			group := root.Child(ns, "dataValidations")
			if group == nil {
				return nil
			}
			var partial bool
			group.Children = slices.DeleteFunc(group.Children, func(rule xmlx.Node) bool {
				ref := rule.Get("", "sqref")
				formula := rule.Child(ns, "formula1")
				target, err := ParseRange(ref)
				if err != nil || formula == nil || rule.Get("", "type") != "custom" ||
					formula.Content() != duplicateEntryFormula(target) || !pivotOverlaps(region, target) {
					return false
				}
				if !containsDuplicateRange(region, target) {
					partial = true
					return false
				}
				return true
			})
			if partial {
				return i18n.Error("sheet.dropdown.fullRuleRange")
			}
			count := len(group.Elements(ns, "dataValidation"))
			group.SetAttr("", "", "count", strconv.Itoa(count))
			if count == 0 {
				root.Children = slices.DeleteFunc(root.Children, func(node xmlx.Node) bool { return node.Is(ns, "dataValidations") })
			}
			return nil
		})
	}
	rules, err := w.file.GetDataValidations(ws.name)
	if err != nil {
		return nil, err
	}
	for _, rule := range rules {
		for _, reference := range strings.Fields(rule.Sqref) {
			existing, err := ParseRange(reference)
			if err == nil && pivotOverlaps(region, existing) {
				if existing == region && rule.Type == "custom" && rule.Formula1 == duplicateEntryFormula(region) {
					return nil, nil
				}
				return nil, i18n.Error("sheet.dropdown.hasValidation")
			}
		}
	}
	return w.reshape(Change{Sheet: ws.name, Rng: region}, [2]string{}, func() error {
		dv := excelize.NewDataValidation(true)
		dv.SetError(excelize.DataValidationErrorStyleStop, i18n.T("sheet.dropdown.rejectDuplicates"), i18n.T("sheet.dropdown.duplicateEntry"))
		dv.Type, dv.Formula1, dv.Sqref = "custom", duplicateEntryFormula(region), advancedRangeText(region)
		return w.file.AddDataValidation(ws.name, dv)
	})
}

func duplicateEntryFormula(region Range) string {
	start, end := region.Start, region.End
	start.AbsCol, start.AbsRow, end.AbsCol, end.AbsRow = true, true, true, true
	return fmt.Sprintf("SUMPRODUCT(--(%s:%s=%s))=1", FormatRef(start), FormatRef(end), FormatRef(region.Start))
}

func containsDuplicateRange(area, target Range) bool {
	top, left, bottom, right := area.Limits()
	t, l, b, r := target.Limits()
	return top <= t && left <= l && bottom >= b && right >= r
}

func (w *Workbook) editDuplicateRules(ws *Sheet, region Range, edit func(*xmlx.Node) error) (Op, error) {
	return w.reshape(Change{Sheet: ws.name, Rng: region}, [2]string{}, func() error {
		if _, err := w.file.WriteToBuffer(); err != nil {
			return err
		}
		part, found := w.file.Pkg.Load(ws.part)
		if !found {
			return fmt.Errorf("missing worksheet part %q", ws.part)
		}
		root, err := xmlx.Parse(part.([]byte))
		if err != nil {
			return err
		}
		if err := edit(root); err != nil {
			return err
		}
		var data bytes.Buffer
		if err := root.Encode(&data); err != nil {
			return err
		}
		w.file.Pkg.Store(ws.part, data.Bytes())
		w.file.Sheet.Delete(ws.part)
		return nil
	})
}

func (w *Workbook) matchesDuplicateEntryRule(ws *Sheet, at Ref, value Value, found validationAt) bool {
	if value.Kind == Empty || value.Kind == String && value.Str == "" {
		return true
	}
	region, err := ParseRange(found.definition.Sqref)
	if err != nil || found.definition.Formula1 != duplicateEntryFormula(region) {
		return true
	}
	key := comparisonKey(value)
	matches := true
	ws.Iter(region, func(row, col int, cell Cell) bool {
		matches = row == at.Row && col == at.Col || comparisonKey(cell.Value) != key
		return matches
	})
	return matches
}
