package sheet

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
)

type outlineAxis struct {
	level     map[int]uint8
	collapsed map[int]bool
	before    bool
}

type OutlineGroup struct {
	First, Last, Level, Summary int
	Collapsed                   bool
}

type OutlineSummary struct {
	Below, Right bool
}

func (s *Sheet) OutlineSummary() OutlineSummary {
	return OutlineSummary{Below: !s.rowOutline.before, Right: !s.colOutline.before}
}

type SetOutlineSummary struct {
	Sheet   string
	Summary OutlineSummary
}

func (op SetOutlineSummary) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	previous := s.OutlineSummary()
	if previous == op.Summary {
		return nil, nil
	}
	if s.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	return w.reshape(Change{Sheet: s.name, Structural: true}, [2]string{}, func() error {
		if err := w.file.SetSheetProps(s.name, &excelize.SheetPropsOptions{
			OutlineSummaryBelow: &op.Summary.Below, OutlineSummaryRight: &op.Summary.Right,
		}); err != nil {
			return err
		}
		for _, setting := range []struct {
			rows, before bool
			limit        int
		}{{true, !op.Summary.Below, MaxRows}, {false, !op.Summary.Right, MaxCols}} {
			source := s.outline(setting.rows)
			if source.before == setting.before {
				continue
			}
			dest := outlineAxis{level: source.level, before: setting.before, collapsed: make(map[int]bool)}
			groups := source.groups()
			updated := dest.groups()
			for index, group := range groups {
				marker := updated[index].Summary
				if group.Collapsed && marker >= 0 && marker < setting.limit && int(dest.level[marker]) == group.Level-1 {
					dest.collapsed[marker] = true
				}
			}
			if err := w.syncOutline(s, setting.rows, *source, dest); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Sheet) OutlineGroups(rows bool) []OutlineGroup {
	return s.outline(rows).groups()
}

func (s *Sheet) outline(rows bool) *outlineAxis {
	if rows {
		return &s.rowOutline
	}
	return &s.colOutline
}

func (axis outlineAxis) groups() []OutlineGroup {
	if len(axis.level) == 0 {
		return nil
	}
	keys := slices.Sorted(maps.Keys(axis.level))
	var result []OutlineGroup
	for level := 1; level <= 7; level++ {
		first, last := -1, -1
		finish := func() {
			if first < 0 {
				return
			}
			summary := last + 1
			if axis.before {
				summary = first - 1
			}
			result = append(result, OutlineGroup{
				First: first, Last: last, Level: level, Summary: summary,
				Collapsed: axis.collapsed[summary] && int(axis.level[summary]) == level-1,
			})
		}
		for _, index := range keys {
			if int(axis.level[index]) < level {
				continue
			}
			if first < 0 || index != last+1 {
				finish()
				first = index
			}
			last = index
		}
		finish()
	}
	return result
}

type ModifyOutline struct {
	Sheet       string
	Mode        string
	Rows        bool
	First, Last int
	Level       int // One-based visible level when Mode is "level".
}

func (op ModifyOutline) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if s.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	limit := MaxCols
	if op.Rows {
		limit = MaxRows
	}
	if op.First < 0 || op.Last < op.First || op.Last >= limit {
		return nil, i18n.Error("sheet.m6.invalidRange")
	}
	before := s.outline(op.Rows)
	after := outlineAxis{level: maps.Clone(before.level), collapsed: maps.Clone(before.collapsed), before: before.before}
	oldGroups := before.groups()
	switch op.Mode {
	case "group", "ungroup":
		if op.Last-op.First+1 > maxArrayCells {
			return nil, i18n.Error("sheet.parity.rangeTooLarge")
		}
		for i := op.First; i <= op.Last; i++ {
			level := after.level[i]
			if op.Mode == "group" {
				if level == 7 {
					return nil, i18n.Error("sheet.parity.outlineLimit")
				}
				setIndex(&after.level, i, level+1)
			} else if level > 1 {
				after.level[i]--
			} else {
				delete(after.level, i)
			}
		}
		markers := make(map[int]bool)
		for _, group := range after.groups() {
			if group.Collapsed {
				markers[group.Summary] = true
			}
		}
		after.collapsed = markers
	case "clear":
		after.level, after.collapsed = nil, nil
	case "expand", "collapse":
		index := -1
		for i, group := range oldGroups {
			overlap := group.First <= op.Last && group.Last >= op.First || group.Summary >= op.First && group.Summary <= op.Last
			if overlap && (op.Level == 0 || group.Level == op.Level) && group.Collapsed == (op.Mode == "expand") &&
				(index < 0 || group.Level > oldGroups[index].Level && group.First <= op.First && group.Last >= op.Last) {
				index = i
			}
		}
		if index < 0 {
			return nil, nil
		}
		group := oldGroups[index]
		if group.Summary < 0 || group.Summary >= limit || int(after.level[group.Summary]) != group.Level-1 {
			return nil, i18n.Error("sheet.m6.invalidRange")
		}
		if op.Mode == "collapse" {
			setIndex(&after.collapsed, group.Summary, true)
		} else {
			delete(after.collapsed, group.Summary)
		}
	case "level":
		if op.Level < 1 || op.Level > 8 {
			return nil, i18n.Error("sheet.m6.invalidRange")
		}
		after.collapsed = make(map[int]bool)
		for _, group := range oldGroups {
			if group.Level >= op.Level && group.Summary >= 0 && group.Summary < limit &&
				int(after.level[group.Summary]) == group.Level-1 {
				after.collapsed[group.Summary] = true
			}
		}
	default:
		return nil, i18n.Error("sheet.m6.invalidRange")
	}
	if maps.Equal(before.level, after.level) && maps.Equal(before.collapsed, after.collapsed) {
		return nil, nil
	}
	return w.reshape(Change{Sheet: s.name, Structural: true}, [2]string{}, func() error {
		return w.syncOutline(s, op.Rows, *before, after)
	})
}

func (w *Workbook) syncOutline(s *Sheet, rows bool, before, after outlineAxis) error {
	oldHidden, newHidden := collapsedOutlineTracks(before.groups()), collapsedOutlineTracks(after.groups())
	changes := make(map[int]outlineTrack)
	for index, level := range before.level {
		if level != after.level[index] {
			changes[index] = after.track(index)
		}
	}
	for index := range after.level {
		if before.level[index] != after.level[index] {
			changes[index] = after.track(index)
		}
	}
	for index := range before.collapsed {
		if !after.collapsed[index] {
			changes[index] = after.track(index)
		}
	}
	for index := range after.collapsed {
		if !before.collapsed[index] {
			changes[index] = after.track(index)
		}
	}
	for _, index := range slices.Sorted(maps.Keys(changes)) {
		// Ensure a row/column record exists before writing its outline attributes.
		var err error
		if rows {
			err = w.file.SetRowOutlineLevel(s.name, index+1, 1)
		} else {
			err = w.file.SetColOutlineLevel(s.name, columnName(index), 1)
		}
		if err != nil {
			return err
		}
	}
	for index := range oldHidden {
		if !newHidden[index] {
			if err := w.setOutlineVisibility(s, rows, index, true); err != nil {
				return err
			}
		}
	}
	for index := range newHidden {
		if !oldHidden[index] {
			if err := w.setOutlineVisibility(s, rows, index, false); err != nil {
				return err
			}
		}
	}
	return w.writeOutline(s, rows, changes)
}

func (w *Workbook) setOutlineVisibility(s *Sheet, rows bool, index int, visible bool) error {
	if rows {
		return w.file.SetRowVisible(s.name, index+1, visible && (s.filter == nil || s.filter.match(s, index)))
	}
	return w.file.SetColVisible(s.name, columnName(index), visible)
}

func collapsedOutlineTracks(groups []OutlineGroup) map[int]bool {
	var result map[int]bool
	for _, group := range groups {
		if group.Collapsed {
			for index := group.First; index <= group.Last; index++ {
				setIndex(&result, index, true)
			}
		}
	}
	return result
}

type outlineTrack struct {
	level     uint8
	collapsed bool
}

func (axis outlineAxis) track(index int) outlineTrack {
	return outlineTrack{axis.level[index], axis.collapsed[index]}
}

func (w *Workbook) writeOutline(s *Sheet, rows bool, changes map[int]outlineTrack) error {
	if _, err := w.file.WriteToBuffer(); err != nil {
		return err
	}
	part, found := w.file.Pkg.Load(s.part)
	if !found {
		return fmt.Errorf("missing worksheet part %q", s.part)
	}
	raw := part.([]byte)
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	var updated bytes.Buffer
	var offset int64
	for {
		startAt := decoder.InputOffset()
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if rows && start.Name.Local == "row" {
			number, _ := strconv.Atoi(attribute(start.Attr, "r"))
			if track, changed := changes[number-1]; changed {
				updated.Write(raw[offset:startAt])
				if err := writeOutlineTag(&updated, start, track, 0, 0); err != nil {
					return err
				}
				offset = decoder.InputOffset()
			}
		} else if !rows && start.Name.Local == "col" {
			first, _ := strconv.Atoi(attribute(start.Attr, "min"))
			last, _ := strconv.Atoi(attribute(start.Attr, "max"))
			touched := false
			for index := first; index <= last; index++ {
				if _, found := changes[index-1]; found {
					touched = true
					break
				}
			}
			if !touched {
				continue
			}
			if err := decoder.Skip(); err != nil {
				return err
			}
			updated.Write(raw[offset:startAt])
			base := outlineAttributes(start.Attr)
			get := func(number int) outlineTrack {
				if track, changed := changes[number-1]; changed {
					return track
				}
				return base
			}
			for begin := first; begin <= last; {
				track := get(begin)
				end := begin
				for end < last && get(end+1) == track {
					end++
				}
				if err := writeOutlineTag(&updated, start, track, begin, end); err != nil {
					return err
				}
				begin = end + 1
			}
			offset = decoder.InputOffset()
		}
	}
	updated.Write(raw[offset:])
	w.file.Pkg.Store(s.part, updated.Bytes())
	w.file.Sheet.Delete(s.part)
	return nil
}

func outlineAttributes(attrs []xml.Attr) outlineTrack {
	level, _ := strconv.ParseUint(attribute(attrs, "outlineLevel"), 10, 8)
	collapsed, _ := strconv.ParseBool(attribute(attrs, "collapsed"))
	return outlineTrack{uint8(min(7, level)), collapsed}
}

func writeOutlineTag(out *bytes.Buffer, start xml.StartElement, track outlineTrack, first, last int) error {
	enc := xml.NewEncoder(out)
	start.Attr = slices.DeleteFunc(slices.Clone(start.Attr), func(attr xml.Attr) bool {
		switch attr.Name.Local {
		case "outlineLevel", "collapsed":
			return true
		case "min", "max":
			return first != 0
		}
		return false
	})
	start.Name.Space = ""
	set := func(name, value string) {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: name}, Value: value})
	}
	if first != 0 {
		set("min", strconv.Itoa(first))
		set("max", strconv.Itoa(last))
	}
	if track.level != 0 {
		set("outlineLevel", strconv.Itoa(int(track.level)))
	}
	if track.collapsed {
		set("collapsed", "1")
	}
	if err := enc.EncodeToken(start); err != nil {
		return err
	}
	if first != 0 {
		if err := enc.EncodeToken(start.End()); err != nil {
			return err
		}
	}
	return enc.Flush()
}
