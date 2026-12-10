package shell

import (
	"context"
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsCalcDiagnostic struct {
	open   bool
	title  string
	count  int
	cycles []sheet.Ref
}

func (x *xlsDocument) xlsFormulaDropdown(title string) []widget.MenuItem {
	entry := func(key, icon string, run func()) widget.MenuItem {
		return widget.MenuItem{Label: i18n.T(key), Icon: icon, Run: run}
	}
	switch title {
	case i18n.T("sheet.parity.otherFunctions"):
		statistical := []string{"COUNTIF", "COUNTIFS", "AVERAGEIF", "AVERAGEIFS", "COUNTA", "RANK", "MEDIAN", "STDEV", "VAR"}
		engineering := []string{"CONVERT", "DEC2BIN", "DEC2HEX", "BIN2DEC", "HEX2DEC", "COMPLEX", "IMREAL", "IMAGINARY"}
		information := []string{"ISNUMBER", "ISTEXT", "ISBLANK", "ISERROR", "ISNA", "ISLOGICAL", "TYPE", "N", "NA"}
		return []widget.MenuItem{
			{Label: i18n.T("sheet.edit.statistical"), Icon: "chart", Sub: func() []widget.MenuItem { return x.xlsFunctionMenu(statistical) }},
			{Label: i18n.T("sheet.dropdown.engineering"), Icon: "gear", Sub: func() []widget.MenuItem { return x.xlsFunctionMenu(engineering) }},
			{Label: i18n.T("sheet.dropdown.information"), Icon: "info", Sub: func() []widget.MenuItem { return x.xlsFunctionMenu(information) }},
		}
	case i18n.T("sheet.ribbon.clearTraces"):
		_, view := x.current()
		return []widget.MenuItem{
			entry("sheet.ribbon.clearTraces", "clear", func() { xlsToast(x.runCommand("x:trace:clear", "")) }),
			entry("sheet.dropdown.clearPrecedents", "xls-precedents", func() {
				view.precedentTrace = nil
			}),
			entry("sheet.dropdown.clearDependents", "xls-dependents", func() {
				view.dependentTrace = nil
			}),
		}
	case i18n.T("sheet.parity.errorCheck"):
		return []widget.MenuItem{
			entry("sheet.parity.errorCheck", "xls-error-check", func() { xlsToast(x.openFormulaTool("x:formula-errors")) }),
			entry("sheet.dropdown.circularRefs", "xls-precedents", func() { xlsToast(x.openXLSCalcDiagnosis(false)) }),
		}
	case i18n.T("sheet.parity.calcOptions"):
		active := x.book.CalculationMode()
		var items []widget.MenuItem
		for _, mode := range [][2]string{
			{"auto", "settings.automatic"}, {"manual", "sheet.parity.calcManual"},
			{"autoNoTable", "sheet.dropdown.autoExceptTables"},
		} {
			item := entry(mode[1], "", func() {
				if err := x.mutate(sheet.SetCalculationMode{Mode: mode[0]}); err != nil {
					xlsToast(err)
				} else {
					x.recalc(nil)
				}
			})
			item.Checked = active == mode[0]
			items = append(items, item)
		}
		return append(items, widget.MenuItem{Separator: true},
			entry("sheet.dropdown.calcDiagnostics", "gear", func() { xlsToast(x.openXLSCalcDiagnosis(true)) }))
	}
	return nil
}

func (x *xlsDocument) openXLSCalcDiagnosis(diagnostic bool) error {
	if x.calculating {
		return i18n.Error("sheet.recalculatingTryAgainInAMoment")
	}
	count, refs, err := x.book.CalculationDiagnostics(context.Background())
	if err != nil {
		return err
	}
	title := "sheet.dropdown.circularRefs"
	if diagnostic {
		title = "sheet.dropdown.calcDiagnostics"
	}
	x.advanced.calcDiagnostic = xlsCalcDiagnostic{open: true, title: title, count: count, cycles: refs}
	return nil
}

func (s *Shell) drawXLSCalcDiagnosis(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.calcDiagnostic
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T(d.title), Width: 420, Centered: true, NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if d.title == "sheet.dropdown.calcDiagnostics" {
					label(c, i18n.T("sheet.dropdown.formulaCount", "count", strconv.Itoa(d.count)), 13, s.palette().Ink)
				}
				if len(d.cycles) == 0 {
					label(c, i18n.T("sheet.dropdown.noCircularRefs"), 13, s.palette().Ink2)
					return
				}
				ui.Scroll(c, func() {
					for _, ref := range d.cycles {
						address := sheet.FormatRef(ref)
						ui.Key(c, address, func() {
							if s.xlsDialogButton(c, address, false, !x.book.SheetVisible(ref.Sheet)) {
								if err := x.goToTrace(sheet.Range{Start: ref, End: ref}); err != nil {
									xlsToast(err)
								} else {
									d.open = false
								}
							}
						})
					}
				}, layout.H(min(245, 26*float32(len(d.cycles))+8)), layout.Gap(4))
			}, layout.Pad(16), layout.Gap(8))
		},
	}, &d.open)
}
