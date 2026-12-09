package shell

import (
	"fmt"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/widget"
)

type xlsStructureDialog struct {
	open, insert bool
	mode         string
}

func (x *xlsDocument) openStructure(insert bool) {
	mode := "下方单元格上移"
	if insert {
		mode = "活动单元格下移"
	}
	x.structure = xlsStructureDialog{open: true, insert: insert, mode: mode}
}

func (s *Shell) drawXLSStructure(c *ui.Context, x *xlsDocument) {
	d := &x.structure
	if !d.open {
		return
	}
	title, horizontal, vertical := "删除", "右侧单元格左移", "下方单元格上移"
	if d.insert {
		title, horizontal, vertical = "插入", "活动单元格右移", "活动单元格下移"
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 340, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() { ui.RadioGroup(c, &d.mode, ui.Opts(horizontal, vertical, "整行", "整列")).Vertical() }, layout.Pad(16))
		},
		OnOK: func() bool {
			var err error
			switch d.mode {
			case "整行":
				err = x.changeAxis(true, d.insert, false)
			case "整列":
				err = x.changeAxis(false, d.insert, false)
			default:
				ws, v := x.current()
				err = x.mutate(sheet.ShiftCells{Sheet: ws.Name(), Range: v.Primary(), Row: d.mode == vertical, Insert: d.insert})
				if err == nil {
					x.recalc(nil)
				}
			}
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}

func (x *xlsDocument) changeAxis(row, insert, after bool) error {
	ws, v := x.current()
	t, l, b, r := v.Primary().Limits()
	at, n, limit := l, r-l+1, sheet.MaxCols
	if row {
		at, n, limit = t, b-t+1, sheet.MaxRows
	}
	if after {
		at += n
	}
	if at >= limit || n >= limit {
		return fmt.Errorf("操作超出了工作表范围")
	}
	var op sheet.Op
	switch {
	case row && insert:
		op = sheet.InsertRows{Sheet: ws.Name(), At: at, N: n}
	case row:
		op = sheet.DeleteRows{Sheet: ws.Name(), At: at, N: n}
	case insert:
		op = sheet.InsertCols{Sheet: ws.Name(), At: at, N: n}
	default:
		op = sheet.DeleteCols{Sheet: ws.Name(), At: at, N: n}
	}
	if err := x.mutate(op); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}

func (x *xlsDocument) hideAxis(row, hide bool) error {
	ws, v := x.current()
	t, l, b, r := v.Primary().Limits()
	first, last := l, r
	if row {
		first, last = t, b
	}
	return x.mutate(sheet.SetAxisHidden{Sheet: ws.Name(), Row: row, Hidden: hide, First: first, Last: last})
}
