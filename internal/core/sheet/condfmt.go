package sheet

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
)

type CondKind uint8

const (
	CondGreater CondKind = iota
	CondLess
	CondBetween
	CondEqual
	CondTextContains
	CondDuplicate
	CondTop
	CondDataBar
	CondColorScale
	CondBottom
	CondAboveAverage
	CondBelowAverage
	CondIconSet
)

type IconSet string

const (
	IconArrows        IconSet = "3Arrows"
	IconTrafficLights IconSet = "3TrafficLights1"
	IconStars         IconSet = "3Stars"
)

type ConditionalIcon struct {
	Set   IconSet
	Level int // 0 low, 1 middle, 2 high.
	Only  bool
}

type CondRule struct {
	Kind                    CondKind
	First                   Value
	Second                  Value
	N                       int
	Percent                 bool
	Style                   StylePatch
	MinColor                string
	MidColor                string
	MaxColor                string
	IconSet                 IconSet
	ReverseIcons, IconsOnly bool
}

type Bar struct {
	Fraction float64
	Color    string
}

type AddCondFmt struct {
	Sheet string
	Rng   Range
	Rule  CondRule
}

type condition struct {
	ranges []Range
	rule   CondRule
	stats  *condStats
}

func (s *Sheet) ConditionalRanges() []Range {
	var ranges []Range
	for _, condition := range s.conditions {
		ranges = append(ranges, condition.ranges...)
	}
	return ranges
}

func (s *Sheet) HasConditions() bool { return len(s.conditions) != 0 }

type ClearCondFmt struct {
	Sheet string
	Rng   *Range
}

func (op ClearCondFmt) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	return w.reshape(Change{Sheet: s.name, Structural: true}, [2]string{}, func() error {
		regions, err := w.file.GetConditionalFormats(s.name)
		if err != nil {
			return err
		}
		for ref := range regions {
			remove := op.Rng == nil
			if !remove {
				t, l, b, r := op.Rng.Limits()
				for _, part := range strings.Fields(ref) {
					rng, err := ParseRange(part)
					if err != nil {
						continue
					}
					mt, ml, mb, mr := rng.Limits()
					remove = remove || mt <= b && mb >= t && ml <= r && mr >= l
				}
			}
			if remove {
				if err := w.file.UnsetConditionalFormat(s.name, ref); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

type condStats struct {
	counts  map[Value]int
	numbers []float64
	mean    float64
}

func (op AddCondFmt) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	rng, err := localRange(op.Rng, s)
	if err != nil {
		return nil, err
	}
	option, err := op.Rule.excelizeOption()
	if err != nil {
		return nil, err
	}
	return w.reshape(Change{Sheet: s.name, Rng: rng}, [2]string{}, func() error {
		if op.Rule.Kind != CondDataBar && op.Rule.Kind != CondColorScale && op.Rule.Kind != CondIconSet {
			style := &excelize.Style{}
			op.Rule.Style.apply(style)
			id, err := w.file.NewConditionalStyle(style)
			if err != nil {
				return err
			}
			option.Format = &id
		}
		ref := FormatRef(rng.Start) + ":" + FormatRef(rng.End)
		return w.file.SetConditionalFormat(s.name, ref, []excelize.ConditionalFormatOptions{option})
	})
}

func (r CondRule) excelizeOption() (excelize.ConditionalFormatOptions, error) {
	out := excelize.ConditionalFormatOptions{Type: "cell", Value: formatCondValue(r.First)}
	switch r.Kind {
	case CondGreater:
		out.Criteria = ">"
	case CondLess:
		out.Criteria = "<"
	case CondBetween:
		out.Criteria, out.MinValue, out.MaxValue = "between", formatCondValue(r.First), formatCondValue(r.Second)
	case CondEqual:
		out.Criteria = "="
	case CondTextContains:
		out.Type, out.Criteria, out.Value = "text", "containing", r.First.Str
	case CondDuplicate:
		out.Type, out.Criteria = "duplicate", "="
	case CondTop, CondBottom:
		if r.Percent && (r.N <= 0 || r.N > 100) {
			return out, i18n.Error("sheet.dropdown.percentRuleRange")
		}
		if r.N <= 0 || r.N > 1000 {
			return out, errors.New("请输入 1–1000 之间的项数")
		}
		out.Type, out.Criteria, out.Value = "top", "=", strconv.Itoa(r.N)
		out.Percent = r.Percent
		if r.Kind == CondBottom {
			out.Type = "bottom"
		}
	case CondAboveAverage, CondBelowAverage:
		out.Type, out.Criteria, out.AboveAverage = "average", "=", r.Kind == CondAboveAverage
	case CondIconSet:
		if !knownIconSet(r.IconSet) {
			return out, errors.New("请选择图标集")
		}
		out.Type, out.Criteria, out.IconStyle = "icon_set", "=", string(r.IconSet)
		out.ReverseIcons, out.IconsOnly = r.ReverseIcons, r.IconsOnly
	case CondDataBar:
		if _, ok := hexColor(r.MinColor); !ok {
			return out, errors.New("invalid data bar color")
		}
		out.Type, out.Criteria = "data_bar", "="
		out.MinType, out.MaxType, out.BarColor = "min", "max", r.MinColor
	case CondColorScale:
		for _, color := range []string{r.MinColor, r.MaxColor} {
			if _, ok := hexColor(color); !ok {
				return out, errors.New("invalid color scale boundary color")
			}
		}
		out.Type, out.Criteria = "2_color_scale", "="
		out.MinType, out.MaxType, out.MinColor, out.MaxColor = "min", "max", r.MinColor, r.MaxColor
		if r.MidColor != "" {
			if _, ok := hexColor(r.MidColor); !ok {
				return out, errors.New("invalid color scale midpoint color")
			}
			out.Type, out.MidType, out.MidValue, out.MidColor = "3_color_scale", "percentile", "50", r.MidColor
		}
	default:
		return out, errors.New("unknown conditional formatting rule")
	}
	return out, nil
}

func formatCondValue(v Value) string {
	if v.Kind == String {
		return "\"" + strings.ReplaceAll(v.Str, "\"", "\"\"") + "\""
	}
	return valueText(v)
}

func parseCondValue(s string) Value {
	if v, ok := numberValue(s); ok {
		return v
	}
	if s == "TRUE" || s == "FALSE" {
		return Value{Kind: Bool, Bool: s == "TRUE"}
	}
	if strings.HasPrefix(s, "\"") && strings.HasSuffix(s, "\"") && len(s) > 1 {
		s = strings.ReplaceAll(s[1:len(s)-1], "\"\"", "\"")
	}
	return Value{Kind: String, Str: s}
}

func (w *Workbook) readConditions(s *Sheet, locations [][]string) error {
	if len(locations) == 0 {
		// Extension-only rules do not have an sqref attribute on the
		// conditionalFormatting element. Keep the fast path for worksheets
		// without the extension when Excelize holds their XML in memory.
		if raw, ok := w.file.Pkg.Load(s.part); ok &&
			!bytes.Contains(raw.([]byte), []byte(excelize.ExtURIConditionalFormattings)) {
			return nil
		}
	}
	options, err := w.file.GetConditionalFormats(s.name)
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	duplicate := false
	for _, refs := range locations {
		key := strings.Join(refs, " ")
		duplicate = duplicate || seen[key]
		seen[key] = true
	}
	if duplicate {
		if raw, ok := w.file.Pkg.Load(s.part); ok {
			options, err = mergedConditionalFormats(raw.([]byte))
			if err != nil {
				return err
			}
		}
	}
	// Extension rules such as three stars can lack a core formatting element.
	for _, ref := range slices.Sorted(maps.Keys(options)) {
		if !seen[ref] {
			locations = append(locations, strings.Fields(ref))
		}
	}
	clear(seen)
	for _, refs := range locations {
		key := strings.Join(refs, " ")
		if seen[key] {
			continue
		}
		seen[key] = true
		var ranges []Range
		for _, ref := range refs {
			if r, err := ParseRange(ref); err == nil {
				ranges = append(ranges, r)
			}
		}
		for _, option := range options[key] {
			rule, ok := readCondRule(option)
			if !ok {
				continue
			}
			if option.Format != nil {
				style, err := w.file.GetConditionalStyle(*option.Format)
				if err != nil {
					return err
				}
				rule.Style = conditionalStylePatch(style)
			}
			s.conditions = append(s.conditions, condition{ranges: ranges, rule: rule})
		}
	}
	return nil
}

func readCondRule(opt excelize.ConditionalFormatOptions) (CondRule, bool) {
	rule := CondRule{First: parseCondValue(opt.Value)}
	switch opt.Type {
	case "cell":
		switch opt.Criteria {
		case "greater than":
			rule.Kind = CondGreater
		case "less than":
			rule.Kind = CondLess
		case "between":
			rule.Kind, rule.First, rule.Second = CondBetween, parseCondValue(opt.MinValue), parseCondValue(opt.MaxValue)
		case "equal to":
			rule.Kind = CondEqual
		default:
			return CondRule{}, false
		}
	case "text":
		if opt.Criteria != "containing" {
			return CondRule{}, false
		}
		rule.Kind, rule.First = CondTextContains, Value{Kind: String, Str: opt.Value}
	case "duplicate":
		rule.Kind = CondDuplicate
	case "top", "bottom":
		rule.Percent = opt.Percent
		rule.Kind = CondTop
		if opt.Type == "bottom" {
			rule.Kind = CondBottom
		}
		rule.N, _ = strconv.Atoi(opt.Value)
		if rule.N <= 0 {
			return CondRule{}, false
		}
	case "average":
		rule.Kind = CondBelowAverage
		if opt.AboveAverage {
			rule.Kind = CondAboveAverage
		}
	case "icon_set":
		rule.Kind, rule.IconSet = CondIconSet, IconSet(opt.IconStyle)
		rule.ReverseIcons, rule.IconsOnly = opt.ReverseIcons, opt.IconsOnly
		if !knownIconSet(rule.IconSet) {
			return CondRule{}, false
		}
	case "data_bar":
		rule.Kind, rule.MinColor = CondDataBar, strings.TrimPrefix(opt.BarColor, "#")
	case "2_color_scale", "3_color_scale":
		rule.Kind = CondColorScale
		rule.MinColor = strings.TrimPrefix(opt.MinColor, "#")
		rule.MidColor = strings.TrimPrefix(opt.MidColor, "#")
		rule.MaxColor = strings.TrimPrefix(opt.MaxColor, "#")
	default:
		return CondRule{}, false
	}
	return rule, true
}

func conditionalStylePatch(style *excelize.Style) StylePatch {
	var patch StylePatch
	if style == nil {
		return patch
	}
	if f := style.Font; f != nil {
		if f.Bold {
			patch.Bold = &f.Bold
		}
		if f.Italic {
			patch.Italic = &f.Italic
		}
		if f.Strike {
			patch.Strike = &f.Strike
		}
		if f.Underline != "" {
			patch.Underline = &f.Underline
		}
		if f.Family != "" {
			patch.FontName = &f.Family
		}
		if f.Size != 0 {
			patch.FontSize = &f.Size
		}
		if f.Color != "" {
			patch.FontColor = &f.Color
		}
	}
	if len(style.Fill.Color) > 0 {
		color := strings.TrimPrefix(style.Fill.Color[0], "#")
		patch.Fill = &color
	}
	if len(style.Border) > 0 {
		border := [4]BorderSide{}
		for _, b := range style.Border {
			if i := slices.Index(borderNames[:], b.Type); i >= 0 {
				border[i] = BorderSide{b.Style, b.Color}
			}
		}
		patch.Border = &border
	}
	return patch
}

// CondStyle returns the first matching rule's visual overlay.
func (s *Sheet) CondStyle(r, c int) (StylePatch, *Bar, bool) {
	s.guard.Lock()
	defer s.guard.Unlock()
	value := s.cells[r].get(c).Value
	for i := range s.conditions {
		cond := &s.conditions[i]
		if cond.rule.Kind == CondIconSet || !cond.contains(r, c) {
			continue
		}
		rule := cond.rule
		if rule.Kind >= CondDuplicate && value.Kind != Empty && cond.stats == nil {
			cond.stats = cond.collect(s.cells)
		}
		if patch, bar, ok := cond.match(value); ok {
			return patch, bar, true
		}
	}
	return StylePatch{}, nil, false
}

func knownIconSet(set IconSet) bool {
	return set == IconArrows || set == IconTrafficLights || set == IconStars
}

func (s *Sheet) ConditionalIconAt(row, col int) ConditionalIcon {
	s.guard.Lock()
	defer s.guard.Unlock()
	value := s.cells[row].get(col).Value
	if value.Kind != Number {
		return ConditionalIcon{}
	}
	for i := range s.conditions {
		cond := &s.conditions[i]
		rule := cond.rule
		if rule.Kind != CondIconSet || !cond.contains(row, col) {
			continue
		}
		if cond.stats == nil {
			cond.stats = cond.collect(s.cells)
		}
		nums := cond.stats.numbers
		fraction := intervalFraction(value.Num, nums[0], nums[len(nums)-1])
		level := 0
		if fraction >= .67 {
			level = 2
		} else if fraction >= .33 {
			level = 1
		}
		if rule.ReverseIcons {
			level = 2 - level
		}
		return ConditionalIcon{Set: rule.IconSet, Level: level, Only: rule.IconsOnly}
	}
	return ConditionalIcon{}
}

func (cond *condition) contains(r, c int) bool {
	for _, rng := range cond.ranges {
		top, left, bottom, right := rng.Limits()
		if r >= top && r <= bottom && c >= left && c <= right {
			return true
		}
	}
	return false
}

func (cond *condition) collect(cells map[int]cellRow) *condStats {
	stats := &condStats{}
	if cond.rule.Kind == CondDuplicate {
		stats.counts = make(map[Value]int)
	}
	for r, row := range cells {
		for c, cell := range row.each {
			value := cell.Value
			if value.Kind == Empty || !cond.contains(r, c) {
				continue
			}
			if stats.counts != nil {
				stats.counts[comparisonKey(value)]++
			} else if value.Kind == Number {
				stats.numbers = append(stats.numbers, value.Num)
			}
		}
	}
	if cond.rule.Kind == CondAboveAverage || cond.rule.Kind == CondBelowAverage {
		// Divide first to avoid overflow when summing large same-sign values.
		for _, n := range stats.numbers {
			stats.mean += n / float64(len(stats.numbers))
		}
	} else {
		slices.Sort(stats.numbers)
	}
	return stats
}

func comparisonKey(v Value) Value {
	if v.Kind == String {
		v.Str = strings.ToLower(v.Str)
	}
	return v
}

func (cond *condition) match(value Value) (StylePatch, *Bar, bool) {
	rule := cond.rule
	if value.Kind == Empty {
		return StylePatch{}, nil, false
	}
	apply := false
	switch rule.Kind {
	case CondGreater:
		apply = value.Kind == rule.First.Kind && compareValues(value, rule.First) > 0
	case CondLess:
		apply = value.Kind == rule.First.Kind && compareValues(value, rule.First) < 0
	case CondBetween:
		apply = value.Kind == rule.First.Kind && value.Kind == rule.Second.Kind && compareValues(value, rule.First) >= 0 && compareValues(value, rule.Second) <= 0
	case CondEqual:
		apply = compareValues(value, rule.First) == 0
	case CondTextContains:
		apply = strings.Contains(strings.ToLower(valueText(value)), strings.ToLower(rule.First.Str))
	case CondDuplicate:
		apply = cond.stats.counts[comparisonKey(value)] > 1
	case CondTop, CondBottom, CondAboveAverage, CondBelowAverage, CondDataBar, CondColorScale:
		if value.Kind != Number || len(cond.stats.numbers) == 0 {
			break
		}
		nums := cond.stats.numbers
		rank := rule.N
		if rule.Percent {
			rank = (len(nums)*rank + 99) / 100
		}
		switch rule.Kind {
		case CondTop:
			apply = value.Num >= nums[max(0, len(nums)-rank)]
		case CondBottom:
			apply = value.Num <= nums[min(len(nums), rank)-1]
		case CondAboveAverage:
			apply = value.Num > cond.stats.mean
		case CondBelowAverage:
			apply = value.Num < cond.stats.mean
		}
		if rule.Kind != CondDataBar && rule.Kind != CondColorScale {
			break
		}
		low, high := nums[0], nums[len(nums)-1]
		fraction := intervalFraction(value.Num, low, high)
		if rule.Kind == CondDataBar {
			return rule.Style, &Bar{Fraction: fraction, Color: rule.MinColor}, true
		}
		patch := rule.Style
		var color string
		if rule.MidColor == "" {
			color = blendColor(rule.MinColor, rule.MaxColor, fraction)
		} else {
			mid := (nums[(len(nums)-1)/2] + nums[len(nums)/2]) / 2
			if value.Num < mid {
				color = blendColor(rule.MinColor, rule.MidColor, intervalFraction(value.Num, low, mid))
			} else {
				color = blendColor(rule.MidColor, rule.MaxColor, intervalFraction(value.Num, mid, high))
			}
		}
		patch.Fill = &color
		return patch, nil, true
	}
	if apply {
		return rule.Style, nil, true
	}
	return StylePatch{}, nil, false
}

func intervalFraction(value, low, high float64) float64 {
	if low == high {
		return 1
	}
	return min(1, max(0, (value-low)/(high-low)))
}

func hexColor(color string) (uint64, bool) {
	color = strings.TrimPrefix(color, "#")
	n, err := strconv.ParseUint(color, 16, 24)
	return n, err == nil && len(color) == 6
}

func blendColor(a, b string, fraction float64) string {
	start, _ := hexColor(a)
	end, _ := hexColor(b)
	var color uint64
	for _, shift := range []uint{16, 8, 0} {
		from, to := float64(start>>shift&255), float64(end>>shift&255)
		color |= uint64(math.Round(from+(to-from)*fraction)) << shift
	}
	return fmt.Sprintf("%06X", color)
}
