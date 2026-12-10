package shell

import (
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

func (x *xlsDocument) printLayoutMenu(title string) []widget.MenuItem {
	ws, view := x.current()
	name := ws.Name()
	entry := func(key, icon string, op sheet.Op) widget.MenuItem {
		return widget.MenuItem{Label: i18n.T(key), Icon: icon, Run: func() { xlsToast(x.mutate(op)) }}
	}
	settings := func(key, icon string, op sheet.SetPrintLayout) widget.MenuItem {
		op.Sheet = name
		return entry(key, icon, op)
	}
	switch title {
	case i18n.T("ribbon.toolbar.margins"):
		return []widget.MenuItem{
			settings("ribbon.toolbar.normal", "margin", sheet.SetPrintLayout{Margins: &sheet.PrintMargins{Left: .7, Right: .7, Top: .75, Bottom: .75}}),
			settings("word.view.narrow", "margin", sheet.SetPrintLayout{Margins: &sheet.PrintMargins{Left: .25, Right: .25, Top: .5, Bottom: .5}}),
			settings("word.view.wide", "margin", sheet.SetPrintLayout{Margins: &sheet.PrintMargins{Left: 1, Right: 1, Top: 1, Bottom: 1}}),
		}
	case i18n.T("ribbon.toolbar.orientation"):
		return []widget.MenuItem{
			settings("word.view.portrait", "orient", sheet.SetPrintLayout{Landscape: xlsPtr(false)}),
			settings("word.view.landscape", "orient", sheet.SetPrintLayout{Landscape: xlsPtr(true)}),
		}
	case i18n.T("ribbon.toolbar.size2"):
		return []widget.MenuItem{
			settings(xlsA4, "paper", sheet.SetPrintLayout{Paper: xlsPtr(9)}),
			settings("sheet.print.a329742Cm", "paper", sheet.SetPrintLayout{Paper: xlsPtr(8)}),
			settings("sheet.print.b517625Cm", "paper", sheet.SetPrintLayout{Paper: xlsPtr(13)}),
			settings("sheet.ribbon.letter", "paper", sheet.SetPrintLayout{Paper: xlsPtr(1)}),
		}
	case i18n.T("ribbon.toolbar.printArea"):
		return []widget.MenuItem{
			entry("sheet.ribbon.setPrintArea", "crop", sheet.SetPrintArea{Sheet: name, Range: xlsPtr(view.Primary())}),
			entry("sheet.ribbon.clearPrintArea", "clear", sheet.SetPrintArea{Sheet: name}),
		}
	case i18n.T("sheet.ribbon.printScale"):
		return []widget.MenuItem{
			settings(xlsNoFit, "xls-paper-scale", sheet.SetPrintLayout{FitWidth: xlsPtr(0), FitHeight: xlsPtr(0)}),
			settings(xlsFitWidth, "xls-paper-scale", sheet.SetPrintLayout{FitWidth: xlsPtr(1), FitHeight: xlsPtr(0)}),
			settings(xlsFitHeight, "xls-paper-scale", sheet.SetPrintLayout{FitWidth: xlsPtr(0), FitHeight: xlsPtr(1)}),
			settings(xlsFitPage, "xls-paper-scale", sheet.SetPrintLayout{FitWidth: xlsPtr(1), FitHeight: xlsPtr(1)}),
		}
	case i18n.T("ribbon.toolbar.pageBreak"):
		return []widget.MenuItem{
			entry("sheet.ribbon.insertBreak", "pagebreak", sheet.ChangePageBreak{Sheet: name, At: view.Active()}),
			entry("sheet.ribbon.removeBreak", "clear", sheet.ChangePageBreak{Sheet: name, At: view.Active(), Remove: true}),
		}
	}
	return nil
}
