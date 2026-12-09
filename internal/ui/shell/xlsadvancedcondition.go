package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/theme"
	"gooffice/internal/ui/widget"
)

func (s *Shell) xlsAdvancedConditionMenu(x *xlsDocument, items []widget.MenuItem) []widget.MenuItem {
	add := func(title string, rule sheet.CondRule) widget.MenuItem {
		return widget.MenuItem{Label: title, Run: func() {
			xlsToast(x.addCondition(x.conditionRegion(), rule))
		}}
	}
	for i, item := range items {
		switch item.Label {
		case "项目选取规则":
			items[i].Sub = func() []widget.MenuItem {
				return append(item.Sub(),
					widget.MenuItem{Label: "后 10 项…", Run: func() { x.openCondition(sheet.CondBottom, "后 10 项") }},
					widget.MenuItem{Separator: true},
					add("高于平均值", sheet.CondRule{Kind: sheet.CondAboveAverage, Style: sheet.StylePatch{Fill: xlsPtr("C6EFCE"), FontColor: xlsPtr("006100")}}),
					add("低于平均值", sheet.CondRule{Kind: sheet.CondBelowAverage, Style: sheet.StylePatch{Fill: xlsPtr("FFC7CE"), FontColor: xlsPtr("9C0006")}}),
				)
			}
		case "数据条":
			items[i].Sub = func() []widget.MenuItem {
				var bars []widget.MenuItem
				for _, bar := range [][2]string{{"蓝色", "5B9BD5"}, {"绿色", "63BE7B"}, {"红色", "F8696B"}, {"橙色", "FFB628"}, {"浅蓝", "008AEF"}, {"紫色", "D6007B"}} {
					entry := add(bar[0], sheet.CondRule{Kind: sheet.CondDataBar, MinColor: bar[1]})
					entry.Swatch = xlsPtr(xlsColor(bar[1], s.palette().XLS))
					bars = append(bars, entry)
				}
				return bars
			}
		case "色阶":
			items[i].Sub = func() []widget.MenuItem {
				return append(item.Sub(),
					add("绿-白", sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "FFFFFF", MaxColor: "63BE7B"}),
					add("红-白", sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "FFFFFF", MaxColor: "F8696B"}),
					add("蓝-白-红", sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "5A8AC6", MidColor: "FCFCFF", MaxColor: "E8590C"}),
				)
			}
		}
		if item.Label == "色阶" {
			icons := widget.MenuItem{Label: "图标集", Icon: "star", Sub: func() []widget.MenuItem {
				return []widget.MenuItem{
					add("▲ ► ▼　 三向箭头", sheet.CondRule{Kind: sheet.CondIconSet, IconSet: sheet.IconArrows}),
					add("● ● ●　 三色交通灯", sheet.CondRule{Kind: sheet.CondIconSet, IconSet: sheet.IconTrafficLights}),
					add("★ ★ ☆　 三星形", sheet.CondRule{Kind: sheet.CondIconSet, IconSet: sheet.IconStars}),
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
