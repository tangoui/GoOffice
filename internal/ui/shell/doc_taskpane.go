package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
)

func (s *Shell) drawWordTaskPane(c *ui.Context, v *wordDocument, width float32) {
	state := &v.wordViewFlags
	ui.Column(c, func() {
		ui.Row(c, func() {
			if ui.Button(c, i18n.T("word.appearance.style")).Text().Clicked() {
				state.taskPaneReview = false
			}
			if ui.Button(c, i18n.T("doc.parity.reviewPane")).Text().Clicked() {
				state.taskPaneReview = true
			}
		}, layout.PadVH(6, 8), layout.Gap(4), layout.Shrink(0))
		if state.taskPaneReview {
			s.drawWordCommentCards(c, v)
			return
		}
		ui.Scroll(c, func() {
			for i, item := range s.wordStyleMenu(c, v) {
				if item.Separator || item.Label == i18n.T("word.commands.moreStyles") {
					continue
				}
				ui.Key(c, i, func() {
					if ui.Button(c, item.Label).Text().Disabled(item.Disabled).Clicked() {
						item.Run()
					}
				})
			}
		}, layout.Grow(1), layout.Padding(geom.VH(0, 8)))
	}, layout.W(width), layout.Shrink(0)).Bg(s.palette().Panel)
}
