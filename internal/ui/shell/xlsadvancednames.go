package shell

import (
	"fmt"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/widget"
)

type xlsNameEditor struct {
	open     bool
	deleting bool
	before   *sheet.DefinedName
	value    sheet.DefinedName
}

func (s *Shell) drawXLSAdvancedNames(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.names
	if x.namesOpen && !d.open && !d.deleting {
		widget.Dialog(c, &widget.DialogSpec{
			Title: "名称管理器", Width: 600, Centered: true, NoCancel: true, OK: "关闭",
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					if s.xlsDialogButton(c, "＋ 新建名称", false, false) {
						ws, v := x.current()
						start, end := v.Primary().Start, v.Primary().End
						start.Sheet, start.AbsCol, start.AbsRow = ws.Name(), true, true
						end.Sheet, end.AbsCol, end.AbsRow = "", true, true
						ref := sheet.FormatRef(start) + ":" + sheet.FormatRef(end)
						*d = xlsNameEditor{open: true, value: sheet.DefinedName{Ref: ref, Scope: "Workbook"}}
					}
					names := x.book.DefinedNames()
					if len(names) == 0 {
						label(c, "此工作簿没有定义的名称", 13, s.palette().Ink3)
						return
					}
					ui.Scroll(c, func() {
						ui.Column(c, func() {
							for _, item := range names {
								ui.Key(c, item.Scope+"\x00"+item.Name, func() {
									ui.Row(c, func() {
										label(c, item.Name, 13, s.palette().Ink).Ellipsis().Layout(layout.W(130))
										label(c, item.Ref, 12, s.palette().Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
										label(c, xlsNameScope(item.Scope), 12, s.palette().Ink3).Ellipsis().Layout(layout.W(80))
										if s.xlsDialogButton(c, "编辑", false, false) {
											*d = xlsNameEditor{open: true, before: &item, value: item}
										}
										if s.xlsDialogButton(c, "删除", false, false) {
											*d = xlsNameEditor{deleting: true, before: &item}
										}
									}, layout.Gap(8), layout.H(32), layout.Middle())
								})
							}
						}, layout.Gap(3))
					}, layout.H(min(290, 35*float32(len(names)))))
				}, layout.Pad(16), layout.Gap(8))
			},
		}, &x.namesOpen)
	}
	if d.open {
		title := "新建名称"
		if d.before != nil {
			title = "编辑名称"
		}
		xlsAdvancedModal(c, &d.open, title, 440, func() {
			ui.Column(c, func() {
				s.xlsAdvancedField(c, "名称", &d.value.Name, nil)
				s.xlsAdvancedField(c, "引用位置", &d.value.Ref, nil)
				scopes := []ui.Option{{Label: "工作簿", Value: "Workbook"}}
				for _, name := range x.sheetNames() {
					scopes = append(scopes, ui.Option{Label: name, Value: name})
				}
				s.xlsAdvancedField(c, "作用域", &d.value.Scope, scopes)
			}, layout.Pad(16), layout.Gap(8))
		}, func() error {
			err := x.mutate(sheet.EditDefinedName{Before: d.before, After: &d.value})
			if err == nil {
				x.recalc(nil)
			}
			return err
		})
	}
	if d.deleting && d.before != nil {
		widget.Dialog(c, &widget.DialogSpec{
			Title: "删除名称", Width: 420, Centered: true, OK: "删除",
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					label(c, fmt.Sprintf("删除 %s 中的名称“%s”？", xlsNameScope(d.before.Scope), d.before.Name), 13, s.palette().Ink)
				}, layout.Pad(16))
			},
			OnOK: func() bool {
				err := x.mutate(sheet.EditDefinedName{Before: d.before})
				xlsToast(err)
				if err == nil {
					x.recalc(nil)
				}
				return err == nil
			},
		}, &d.deleting)
	}
}

func xlsNameScope(scope string) string {
	if scope == "" || scope == "Workbook" {
		return "工作簿"
	}
	return scope
}

func (s *Shell) xlsAdvancedNameMenu(x *xlsDocument, items []widget.MenuItem) []widget.MenuItem {
	ws, _ := x.current()
	var names []widget.MenuItem
	for _, item := range x.book.DefinedNames() {
		if item.Scope != "Workbook" && !strings.EqualFold(item.Scope, ws.Name()) {
			continue
		}
		ref, err := sheet.ParseRange(strings.TrimPrefix(item.Ref, "="))
		if err != nil {
			continue
		}
		names = append(names, widget.MenuItem{Label: item.Name, Run: func() {
			if ref.Start.Sheet != "" {
				if err := x.switchSheet(ref.Start.Sheet); err != nil {
					xlsToast(err)
					return
				}
			}
			current, view := x.current()
			ref.Start.Sheet, ref.End.Sheet = "", ""
			xlsToast(view.GoTo(current, xlsAdvancedRange(ref)))
			x.updateSelection()
		}})
	}
	if len(names) > 0 {
		names = append(names, widget.MenuItem{Separator: true})
	}
	return append(names, items...)
}
