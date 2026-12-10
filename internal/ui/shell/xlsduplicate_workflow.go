package shell

import (
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsDuplicateCounts struct {
	open   bool
	counts []sheet.DuplicateCount
}

func (x *xlsDocument) xlsDuplicateMenu() []widget.MenuItem {
	ws, view := x.current()
	name, region := ws.Name(), view.Primary()
	entry := func(key, icon string, run func() error) widget.MenuItem {
		return widget.MenuItem{Label: i18n.T(key), Icon: icon, Run: func() { xlsToast(run()) }}
	}
	return []widget.MenuItem{
		entry("sheet.dropdown.highlightDuplicates", "cond", func() error {
			return x.addCondition(region, sheet.CondRule{Kind: sheet.CondDuplicate, Style: sheet.StylePatch{
				Fill: xlsPtr("FFC7CE"), FontColor: xlsPtr("9C0006"),
			}})
		}),
		entry("sheet.dropdown.clearDuplicateHighlights", "clear", func() error {
			return x.mutate(sheet.ClearDuplicateHighlights{Sheet: name, Range: region})
		}),
		entry("sheet.dropdown.countDuplicates", "count", func() error {
			x.advanced.duplicateCounts = xlsDuplicateCounts{open: true, counts: ws.DuplicateCounts(region)}
			return nil
		}),
		{Separator: true},
		entry("sheet.dropdown.rejectDuplicates", "valid", func() error {
			return x.mutate(sheet.SetDuplicateEntryRule{Sheet: name, Range: region})
		}),
		entry("sheet.dropdown.clearRejectDuplicates", "clear", func() error {
			return x.mutate(sheet.SetDuplicateEntryRule{Sheet: name, Range: region, Clear: true})
		}),
		{Separator: true},
		entry("sheet.m6.removeDuplicates", "trash", func() error { return x.runCommand("x:duplicates", "") }),
	}
}

func (s *Shell) drawXLSDuplicateCounts(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.duplicateCounts
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("sheet.dropdown.countDuplicates"), Width: 420, Centered: true,
		NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			if len(d.counts) == 0 {
				ui.Text(c, i18n.T("sheet.dropdown.noDuplicates")).Layout(layout.Pad(16))
				return
			}
			ui.Column(c, func() {
				ui.Row(c, func() {
					label(c, i18n.T("sheet.advanced.values"), 12, s.palette().Ink2).Layout(layout.Grow(1))
					label(c, i18n.T("sheet.dropdown.duplicateCount"), 12, s.palette().Ink2)
				}, layout.Gap(8))
				ui.Scroll(c, func() {
					for index, result := range d.counts {
						ui.Key(c, index, func() {
							ui.Row(c, func() {
								label(c, xlsCellText(result.Value), 12, s.palette().Ink).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
								label(c, strconv.Itoa(result.Count), 12, s.palette().Ink)
							}, layout.Gap(8))
						})
					}
				}, layout.H(min(280, 22*float32(len(d.counts))+12)), layout.Gap(4))
			}, layout.Pad(16), layout.Gap(8))
		},
	}, &d.open)
}
