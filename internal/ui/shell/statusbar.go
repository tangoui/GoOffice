package shell

import (
	"fmt"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	uitheme "github.com/tangoui/tango/ui/theme"

	"gooffice/internal/core/kind"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/theme"
)

func (s *Shell) drawStatus(c *ui.Context, d *workspace.Doc) {
	p, accent := s.palette(), s.accent()
	left, indicators, controls := statusItems(d.Kind)
	view := s.activePDF()
	x := s.activeXLS()
	word := s.activeDocument()
	xlsReady := x != nil && x.book != nil
	wordReady := word != nil && word.editor != nil
	ppt := s.activePPT()
	if view != nil {
		left, indicators = pdfStatus(d, view)
	}
	if word != nil {
		left, indicators = wordStatus(d, word)
	}
	if x != nil {
		if x.aggregate != "" {
			indicators = []string{x.aggregate}
		}
		left = []string{x.inputStatus()}
	}
	if ppt != nil {
		left, indicators = ppt.status(), nil
	}
	ui.Column(c, func() {
		ui.Div(c, layout.H(1)).Bg(p.Line)
		ui.Row(c, func() {
			for _, title := range left {
				label(c, title, 11.8, p.Ink3)
			}
			if d.PartialContent {
				label(c, "部分内容无法显示", 11.8, p.Warn)
			}
			if wordReady {
				words := fmt.Sprintf("字数 %d", word.editor.WordCount().Words)
				box := ui.Row(c, func() { label(c, words, 11.8, p.Ink3) }, layout.H(24), layout.Middle())
				if buttonHit(c, box, words, false, p.Hover).Clicked {
					s.wordFormatCommand("d:count", "")
					c.Invalidate()
				}
				check := ui.Row(c, func() { label(c, "拼写检查", 11.8, p.Ink3) }, layout.H(24), layout.Middle())
				hit := buttonHit(c, check, "拼写检查", true, p.Hover)
				s.controlTip(c, check, hit, "拼写检查", "", "M5")
			}
			ui.Div(c, layout.Grow(1))
			if ppt != nil {
				s.drawPPTStatus(c, ppt)
			}
			if fontStatus := documentFontStatus(d); fontStatus != "" {
				label(c, fontStatus, 11.8, p.Ink3)
			}
			for _, title := range indicators {
				label(c, title, 11.8, p.Ink3)
			}
			ui.Row(c, func() {
				for i, control := range controls {
					ink, stage := p.Ink3, stageForKind(d.Kind)
					selected := i == 0
					if view != nil {
						selected = i == 0 && !view.Dual || i == 1 && view.Dual
						stage = ""
					}
					if wordReady {
						selected = word.mode == wordViewTitle(i)
						stage = ""
					}
					if xlsReady {
						_, current := x.current()
						selected = i == 0 && !current.eye || i == 2 && current.eye
						stage = ""
					}
					if ppt != nil {
						selected, stage = i == ppt.viewMode, ""
					}
					if selected {
						ink, stage = accent, ""
					}
					box := ui.Row(c, func() { s.symbol(c, control.icon, 16, ink) },
						layout.Size(24, 22), layout.Center(), layout.Middle()).Radius(4)
					if selected {
						box.Bg(p.KindSoft(d.Kind))
					}
					hit := buttonHit(c, box, control.label, view == nil && !wordReady && !xlsReady && ppt == nil, p.Hover)
					s.controlTip(c, box, hit, control.label, "", stage)
					if ppt != nil && hit.Clicked {
						if i == 3 {
							s.startPPTShow(ppt, ppt.index, false)
						} else {
							ppt.viewMode = i
						}
						c.Invalidate()
					}
					if view != nil && hit.Clicked {
						if i == 2 {
							view.Reading = true
						} else {
							view.Dual = i == 1
						}
						c.Invalidate()
					}
					if wordReady && hit.Clicked {
						s.setWordView(word, wordViewTitle(i))
						c.Invalidate()
					}
					if xlsReady && hit.Clicked {
						s.runXLSRibbon(c, control.label)
					}
				}
			}, layout.Gap(1))
			ui.Row(c, func() {
				s.zoomButton(c, d, "缩小", "minus2", -workspace.ZoomStep)
				ui.ConfigProvider(c).Components(uitheme.Components{Slider: uitheme.SliderToken{
					RailSize: 3, RailBg: p.Line2, RailHoverBg: p.Line2, TrackBg: accent, TrackHoverBg: accent,
					HandleSize: 12, HandleSizeHover: 12, HandleLineWidth: 1.5, HandleLineWidthHover: 1.5,
					HandleColor: accent, HandleActiveColor: accent, HandleBg: p.Panel,
				}}).Body(func() {
					zoom := float64(d.Zoom)
					if ui.Slider(c, &zoom, workspace.MinZoom, workspace.MaxZoom).Step(workspace.ZoomStep).
						A11yLabel("缩放").Layout(layout.Size(100, 20), layout.Margin(geom.VH(0, 4))).Changed() {
						s.ws.SetZoom(d.ID, int(zoom))
					}
				})
				s.zoomButton(c, d, "放大", "plus2", workspace.ZoomStep)
				percent := fmt.Sprintf("%d%%", d.Zoom)
				box := ui.Row(c, func() { label(c, percent, 11.8, p.Ink2) },
					layout.H(20), layout.MinW(38), layout.End(), layout.Middle()).Radius(4)
				if buttonHit(c, box, percent, false, p.Hover).Clicked {
					s.ws.SetZoom(d.ID, workspace.DefaultZoom)
					c.Invalidate()
				}
			}, layout.Gap(3), layout.Middle())
		}, layout.H(theme.StatusBarHeight-1), layout.Gap(16), layout.Middle(), layout.PadSE(0, 12, 10))
	}, layout.H(theme.StatusBarHeight), layout.Shrink(0)).Bg(p.Panel)
}

func (s *Shell) zoomButton(c *ui.Context, d *workspace.Doc, title, icon string, delta int) {
	p := s.palette()
	box := ui.Row(c, func() { s.symbol(c, icon, 14, p.Ink2) },
		layout.Size(20, 20), layout.Center(), layout.Middle()).Radius(4)
	if buttonHit(c, box, title, false, p.Hover).Clicked {
		s.ws.SetZoom(d.ID, d.Zoom+delta)
		c.Invalidate()
	}
}

type statusControl struct{ label, icon string }

func statusItems(k kind.Kind) (left, indicators []string, controls []statusControl) {
	switch k {
	case kind.PDF:
		return []string{"页面 1 / 1", "未选中"}, nil,
			[]statusControl{{"单页连续", "page1"}, {"双页", "cols"}, {"阅读模式", "read"}}
	case kind.XLS:
		return []string{"就绪"}, nil, []statusControl{{"普通", "grid"}, {"分页预览", "page1"}, {"护眼模式", "eye"}}
	case kind.DOC:
		return []string{"页码 1 / 1"}, nil,
			[]statusControl{{"页面视图", "page1"}, {"大纲", "olist"}, {"阅读模式", "read"}, {"Web 版式", "layout"}}
	case kind.PPT:
		return []string{"幻灯片 1 / 1"}, []string{"备注"},
			[]statusControl{{"普通视图", "layout"}, {"幻灯片浏览", "grid"}, {"阅读视图", "read"}, {"从当前页放映", "play"}}
	}
	return nil, nil, nil
}
