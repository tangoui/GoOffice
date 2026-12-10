package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) xlsAdvancedConditionMenu(x *xlsDocument, items []widget.MenuItem) []widget.MenuItem {
	add := func(title string, rule sheet.CondRule) widget.MenuItem {
		return widget.MenuItem{Label: title, Run: func() {
			xlsToast(x.addCondition(x.conditionRegion(), rule))
		}}
	}
	percent := func(key string, kind sheet.CondKind) widget.MenuItem {
		title := i18n.T(key)
		return widget.MenuItem{Label: title, Run: func() {
			x.openCondition(kind, title)
			x.conditions.percent = true
		}}
	}
	for i, item := range items {
		switch item.Label {
		case i18n.T("sheet.advancedcondition.topBottomRules"):
			items[i].Sub = func() []widget.MenuItem {
				return append(item.Sub(),
					percent("sheet.dropdown.topPercent", sheet.CondTop),
					widget.MenuItem{Label: i18n.T("sheet.advancedcondition.bottom10Items"), Run: func() { x.openCondition(sheet.CondBottom, i18n.T("sheet.advancedcondition.bottom10Items2")) }},
					percent("sheet.dropdown.bottomPercent", sheet.CondBottom),
					widget.MenuItem{Separator: true},
					add(i18n.T("sheet.advancedcondition.aboveAverage"), sheet.CondRule{Kind: sheet.CondAboveAverage, Style: sheet.StylePatch{Fill: xlsPtr("C6EFCE"), FontColor: xlsPtr("006100")}}),
					add(i18n.T("sheet.advancedcondition.belowAverage"), sheet.CondRule{Kind: sheet.CondBelowAverage, Style: sheet.StylePatch{Fill: xlsPtr("FFC7CE"), FontColor: xlsPtr("9C0006")}}),
				)
			}
		case i18n.T("sheet.advancedcondition.dataBars"):
			items[i].Sub = func() []widget.MenuItem {
				var bars []widget.MenuItem
				for _, bar := range [][2]string{{i18n.T("ribbon.toolbar.blue"), "5B9BD5"}, {i18n.T("ribbon.toolbar.green"), "63BE7B"}, {i18n.T("word.commands.red"), "F8696B"}, {i18n.T("slides.menus.orange"), "FFB628"}, {i18n.T("word.appearance.lightBlue"), "008AEF"}, {i18n.T("word.commands.purple"), "D6007B"}} {
					entry := add(bar[0], sheet.CondRule{Kind: sheet.CondDataBar, MinColor: bar[1]})
					entry.Swatch = xlsPtr(xlsColor(bar[1], s.palette().XLS))
					bars = append(bars, entry)
				}
				return bars
			}
		case i18n.T("sheet.advancedcondition.colorScales"):
			items[i].Sub = func() []widget.MenuItem {
				return append(item.Sub(),
					add(i18n.T("sheet.advancedcondition.greenWhite"), sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "FFFFFF", MaxColor: "63BE7B"}),
					add(i18n.T("sheet.advancedcondition.redWhite"), sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "FFFFFF", MaxColor: "F8696B"}),
					add(i18n.T("sheet.advancedcondition.blueWhiteRed"), sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "5A8AC6", MidColor: "FCFCFF", MaxColor: "E8590C"}),
				)
			}
		}
		if item.Label == i18n.T("sheet.advancedcondition.colorScales") {
			icons := widget.MenuItem{Label: i18n.T("sheet.advancedcondition.iconSets"), Icon: "star", Sub: func() []widget.MenuItem {
				return []widget.MenuItem{
					add(i18n.T("sheet.advancedcondition.3Arrows"), sheet.CondRule{Kind: sheet.CondIconSet, IconSet: sheet.IconArrows}),
					add(i18n.T("sheet.advancedcondition.3TrafficLights"), sheet.CondRule{Kind: sheet.CondIconSet, IconSet: sheet.IconTrafficLights}),
					add(i18n.T("sheet.advancedcondition.3Stars"), sheet.CondRule{Kind: sheet.CondIconSet, IconSet: sheet.IconStars}),
				}
			}}
			items = append(items[:i+1:i+1], append([]widget.MenuItem{icons}, items[i+1:]...)...)
			break
		}
	}
	return items
}

// paintXLSConditionalIcon reserves a leading slot and returns whether the
// number should be hidden. The caller can still draw filter chrome and borders.
func paintXLSConditionalIcon(c *ui.Context, l *paint.List, p theme.Palette, ws *sheet.Sheet, row, col int, r *geom.Rect, zoom int) bool {
	if !ws.HasConditions() {
		return false
	}
	icon := ws.ConditionalIconAt(row, col)
	if icon.Set == "" {
		return false
	}
	glyph := "●"
	shade := [...]string{"E5484D", "F59F00", "1F9D55"}[icon.Level]
	switch icon.Set {
	case sheet.IconArrows:
		glyph = [...]string{"▼", "►", "▲"}[icon.Level]
	case sheet.IconStars:
		glyph = [...]string{"☆", "★", "★"}[icon.Level]
		shade = [...]string{"C9CDD4", "F5C46B", "F59F00"}[icon.Level]
	}
	scale := float32(zoom) / 100
	slot := min(r.W, 20*scale)
	b := geom.R(r.X, r.Y, slot, r.H)
	xlsGridText(c, l, glyph, b, "center", "center", c.TextStyle(12*scale, text.Semibold), xlsColor(shade, p.Ink), false, false, false)
	r.X += slot
	r.W -= slot
	return icon.Only
}
