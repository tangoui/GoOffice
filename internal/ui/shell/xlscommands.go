package shell

import (
	"fmt"
	"strconv"
	"strings"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
)

func (s *Shell) xlsReady() bool {
	x := s.activeXLS()
	return x != nil && x.book != nil
}

func (s *Shell) registerXLSCommands(add func(command.Command)) {
	labels := make(map[string]string)
	var labelsOf func([]ribbon.Item)
	labelsOf = func(items []ribbon.Item) {
		for _, it := range items {
			if it.Action != "" {
				labels[it.Action] = it.Label
			}
			labelsOf(it.Children)
		}
	}
	for _, tab := range ribbon.For(kind.XLS) {
		labelsOf(tab.Items)
	}
	for _, action := range ribbon.Actions(kind.XLS) {
		if !strings.HasPrefix(action, "x:") && !strings.HasPrefix(action, "flag:x") {
			continue
		}
		add(command.Command{
			ID: action, Label: labels[action], Shortcut: prototypeTips()[labels[action]][0],
			Enabled: func() bool { return s.xlsCommandEnabled(action) }, Checked: func() bool {
				x := s.activeXLS()
				return x != nil && x.book != nil && x.commandChecked(action)
			},
			Run: func(arg string) {
				if x := s.activeXLS(); x != nil && x.book != nil {
					xlsToast(x.runCommand(action, arg))
				}
			},
		})
	}
}

func (s *Shell) xlsCommandEnabled(action string) bool {
	if !s.xlsReady() {
		return false
	}
	x := s.activeXLS()
	switch action {
	case "x:evaluate-formula":
		ws, view := x.current()
		at := view.Active()
		return !x.calculating && ws.Cell(at.Row, at.Col).Formula != ""
	case "x:slicer":
		return !x.calculating && len(x.book.SlicerTargets()) > 0
	}
	return true
}

func (x *xlsDocument) commandChecked(action string) bool {
	ws, v := x.current()
	switch action {
	case "flag:xgrid":
		return !v.hideGrid
	case "flag:xfbar":
		return !x.hideFormulaBar
	case "flag:xfreeze":
		rows, cols := ws.Freeze()
		return rows != 0 || cols != 0
	case "flag:xshowf", "x:showf":
		return v.showFormulas
	case "flag:xheadings":
		return !v.HideHeaders
	case "x:strike":
		return x.activeStyle().Font.Strike
	case "x:va:top", "x:va:center", "x:va:bottom":
		return x.activeStyle().VAlign == strings.TrimPrefix(action, "x:va:")
	case "x:lock-cell":
		return x.activeStyle().Locked
	case "x:print-grid":
		return ws.PrintSettings().Grid
	case "x:page-break-view":
		return v.pageBreakPreview
	case "x:show-all-notes":
		return v.showNotes
	case "x:reading-mode":
		return v.reading
	case "x:print-headings":
		return ws.PrintSettings().Headings
	case "flag:xcond":
		return ws.HasConditions()
	case "x:filter":
		_, active := ws.FilterRange()
		return active
	case "brush":
		return x.painter != nil
	case "x:bold", "x:italic", "x:u", "x:wrap", "x:al:l", "x:al:c", "x:al:r":
		st := x.activeStyle()
		switch action {
		case "x:bold":
			return st.Font.Bold
		case "x:italic":
			return st.Font.Italic
		case "x:u":
			return st.Font.Underline != ""
		case "x:wrap":
			return st.Wrap
		case "x:al:l":
			return st.HAlign == "left"
		case "x:al:c":
			return st.HAlign == "center"
		default:
			return st.HAlign == "right"
		}
	}
	return false
}

func (x *xlsDocument) runCommand(action, arg string) error {
	if handled, err := x.runXLSAdvanced(action); handled {
		return err
	}
	if chartAction, ok := strings.CutPrefix(action, "x:chart:"); ok {
		if chartAction == "more" {
			chartAction = "column"
		}
		kind, err := xlsChartKind(chartAction)
		if err != nil {
			return err
		}
		return x.insertChart(kind)
	}
	ws, v := x.current()
	st := x.activeStyle()
	var patch sheet.StylePatch
	option := func() string {
		_, value, _ := strings.Cut(arg, ":")
		return value
	}
	switch action {
	case "x:font":
		value := option()
		if value == "" {
			value = "微软雅黑"
		}
		patch.FontName = &value
	case "x:size":
		size, _ := strconv.ParseFloat(option(), 64)
		if size <= 0 {
			size = 11
		}
		patch.FontSize = &size
	case "x:grow", "x:shrink":
		delta := 1.0
		if action == "x:shrink" {
			delta = -1
		}
		patch.FontSize = xlsPtr(max(1, min(409, max(1, st.Font.Size)+delta)))
	case "x:bold":
		patch.Bold = xlsPtr(!st.Font.Bold)
	case "x:italic":
		patch.Italic = xlsPtr(!st.Font.Italic)
	case "x:u":
		underline := ""
		if st.Font.Underline == "" {
			underline = "single"
		}
		patch.Underline = &underline
	case "x:strike":
		patch.Strike = xlsPtr(!st.Font.Strike)
	case "x:va:top", "x:va:center", "x:va:bottom":
		patch.VAlign = xlsPtr(option())
	case "x:lock-cell":
		patch.Locked = xlsPtr(!st.Locked)
	case "x:fill":
		patch.Fill = xlsPtr(x.colorFill)
	case "x:color":
		patch.FontColor = xlsPtr(x.colorInk)
	case "x:border:all":
		return x.applyBorder("all")
	case "x:clear":
		patch = xlsFullStyle(sheet.Style{Locked: true})
	case "x:al:l", "x:al:c", "x:al:r":
		align := map[string]string{"l": "left", "c": "center", "r": "right"}[option()]
		patch.HAlign = &align
	case "x:indent:-1", "x:indent:1":
		delta, _ := strconv.Atoi(option())
		patch.Indent = xlsPtr(max(0, min(250, st.Indent+delta)))
	case "x:wrap":
		patch.Wrap = xlsPtr(!st.Wrap)
	case "x:merge:center":
		return x.mergeSelection("center")
	case "x:fmt", "x:fmt:cur", "x:fmt:pct", "x:fmt:num":
		patch.NumFmt = xlsPtr(xlsNumFormat(option()))
	case "x:dp:1", "x:dp:-1":
		delta, _ := strconv.Atoi(option())
		patch.NumFmt = xlsPtr(xlsChangeDecimals(st.NumFmt, delta))
	case "x:fmtdlg:0", "x:fmtdlg:1", "x:fmtdlg:2":
		tab, _ := strconv.Atoi(option())
		x.openFormat(tab)
		return nil
	case "x:cond":
		x.openCondition(sheet.CondGreater, i18n.T("sheet.advancedvalidation.greaterThan"))
		return nil
	case "x:sum":
		return x.autoSum("SUM")
	case "x:insfx":
		x.openFunctions("")
		return nil
	case "x:define-name":
		x.openXLSDefinedName()
		return nil
	case "x:trace:precedents", "x:trace:dependents":
		return x.traceXLSReferences(action == "x:trace:precedents")
	case "x:trace:clear":
		v.precedentTrace, v.dependentTrace = nil, nil
		return nil
	case "x:split-text":
		x.openTextColumns()
		return nil
	case "x:show-all":
		return x.mutate(sheet.ResetFilterCriteria{Sheet: ws.Name()})
	case "x:reapply-filter":
		return x.mutate(sheet.ReapplyFilter{Sheet: ws.Name()})
	case "x:note:new":
		x.openXLSObject(i18n.T("ribbon.toolbar.comment"))
		return nil
	case "x:note:delete":
		if x.book.SheetNote(ws.Name(), v.Active()) == "" {
			return nil
		}
		return x.mutate(sheet.SetSheetNote{Sheet: ws.Name(), At: v.Active()})
	case "x:note:prev", "x:note:next":
		return x.moveXLSNote(action == "x:note:next")
	case "x:print-preview":
		x.openPrint()
		return nil
	case "x:page-break-view":
		v.pageBreakPreview = !v.pageBreakPreview
		return nil
	case "x:insert-page-break":
		return x.mutate(sheet.ChangePageBreak{Sheet: ws.Name(), At: v.Active()})
	case "x:show-all-notes":
		v.showNotes = !v.showNotes
		return nil
	case "x:reading-mode":
		v.reading = !v.reading
		return nil
	case "x:print-grid":
		return x.mutate(sheet.SetPrintLayout{Sheet: ws.Name(), Grid: xlsPtr(!ws.PrintSettings().Grid)})
	case "x:print-headings":
		return x.mutate(sheet.SetPrintLayout{Sheet: ws.Name(), Headings: xlsPtr(!ws.PrintSettings().Headings)})
	case "x:filter":
		return x.toggleFilter()
	case "x:sort":
		x.openSort()
		return nil
	case "x:recalc", "x:recalc-sheet":
		if x.calculating {
			return i18n.Error("sheet.recalculatingTryAgainInAMoment")
		}
		scope := ""
		if action == "x:recalc-sheet" {
			scope = ws.Name()
		}
		x.calculate(nil, scope)
		return nil
	case "x:showf", "flag:xshowf":
		v.showFormulas = !v.showFormulas
		return nil
	case "flag:xgrid":
		v.hideGrid = !v.hideGrid
		return nil
	case "flag:xfbar":
		x.hideFormulaBar = !x.hideFormulaBar
		return nil
	case "flag:xheadings":
		v.HideHeaders = !v.HideHeaders
		return nil
	case "flag:xfreeze":
		freezeRows, freezeCols := ws.Freeze()
		if freezeRows == 0 && freezeCols == 0 {
			at := v.Active()
			freezeRows, freezeCols = at.Row, at.Col
			if freezeRows == 0 && freezeCols == 0 {
				freezeRows = 1
			}
		} else {
			freezeRows, freezeCols = 0, 0
		}
		return x.setFreeze(freezeRows, freezeCols)
	case "brush":
		x.armPainter()
		return nil
	case "fr:find":
		x.openFind(i18n.T("ribbon.toolbar.find"))
		return nil
	case "flag:xcond":
		x.conditions.manager = true
		return nil
	default:
		return fmt.Errorf(i18n.T("sheet.commands.unsupportedSpreadsheetCommand"), action)
	}
	return x.applyStyle(patch)
}

func (x *xlsDocument) applyBorder(mode string) error {
	border := sheet.RangeBorder{Line: sheet.BorderSide{Style: 1, Color: "1F2328"}}
	switch mode {
	case "none":
		empty := [4]sheet.BorderSide{}
		return x.applyStyle(sheet.StylePatch{Border: &empty})
	case "all", "outer", "thick":
		border.Perimeter = [4]bool{true, true, true, true}
		border.Inside = mode == "all"
		if mode == "thick" {
			border.Line.Style = 2
		}
	case "inner":
		border.Inside = true
	case "b", "bb", "t", "l", "r":
		border.Perimeter[map[string]int{"l": 0, "r": 1, "t": 2, "b": 3, "bb": 3}[mode]] = true
		if mode == "bb" {
			border.Line.Style = 2
		}
	}
	return x.applyStyle(sheet.StylePatch{RangeBorder: &border})
}

func (x *xlsDocument) mergeSelection(mode string) error {
	ws, v := x.current()
	rng := v.Primary()
	if mode == "un" || mode == "unfill" {
		var ops []sheet.Op
		for _, m := range ws.Merges() {
			if intersectsXLS(rng, m) {
				ops = append(ops, sheet.Unmerge{Sheet: ws.Name(), Rng: m})
				if mode == "unfill" {
					ops = append(ops, sheet.FillUnmergedCells{Sheet: ws.Name(), Region: m})
				}
			}
		}
		if err := x.mutate(ops...); err != nil {
			return err
		}
		if mode == "unfill" {
			x.recalc(nil)
		}
		return nil
	}
	if rng.Start == rng.End {
		return nil
	}
	var ops []sheet.Op
	if mode == "rows" {
		for r := rng.Start.Row; r <= rng.End.Row; r++ {
			ops = append(ops, sheet.Merge{Sheet: ws.Name(), Rng: xlsRange(r, rng.Start.Col, r, rng.End.Col)})
		}
	} else {
		if mode == "content" {
			var values []string
			ws.Iter(rng, func(_, _ int, c sheet.Cell) bool {
				values = append(values, xlsCellText(c.Value))
				return true
			})
			cell := ws.Cell(rng.Start.Row, rng.Start.Col)
			cell.Value, cell.Formula = sheet.Value{Kind: sheet.String, Str: strings.Join(values, " ")}, ""
			ops = append(ops, sheet.SetCells{Sheet: ws.Name(), At: rng.Start, Cells: [][]sheet.Cell{{cell}}})
		}
		ops = append(ops, sheet.Merge{Sheet: ws.Name(), Rng: rng})
	}
	if mode == "center" {
		ops = append(ops, sheet.SetStyle{Sheet: ws.Name(), Rng: sheet.Range{Start: rng.Start, End: rng.Start}, Patch: sheet.StylePatch{HAlign: xlsPtr("center")}})
	}
	if err := x.mutate(ops...); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}

func (x *xlsDocument) setFreeze(rows, cols int) error {
	ws, _ := x.current()
	return x.mutate(sheet.SetFreeze{Sheet: ws.Name(), Rows: rows, Cols: cols})
}

func (x *xlsDocument) autoSum(name string) error {
	ws, v := x.current()
	rng := v.Primary()
	at := v.Active()
	if rng.Start == rng.End {
		last := at
		first := at
		for first.Row > 0 && ws.Cell(first.Row-1, at.Col).Value.Kind == sheet.Number {
			first.Row--
		}
		if first.Row < at.Row {
			last.Row--
		} else {
			for first.Col > 0 && ws.Cell(at.Row, first.Col-1).Value.Kind == sheet.Number {
				first.Col--
			}
			if first.Col < at.Col {
				last.Col--
			} else {
				x.pendingFormula = "=" + name + "("
				return nil
			}
		}
		rng = sheet.Range{Start: first, End: last}
	} else {
		at = sheet.Ref{Row: rng.End.Row + 1, Col: rng.Start.Col}
	}
	if !at.Valid() {
		return i18n.Error("sheet.commands.theResultIsOutsideTheWorksheetBounds")
	}
	return x.setCellInput(ws.Name(), at, "="+name+"("+sheet.FormatRef(rng.Start)+":"+sheet.FormatRef(rng.End)+")")
}
