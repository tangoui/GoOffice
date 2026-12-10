package slideview

import (
	"math"
	"time"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
)

type Effect struct {
	Label, Kind, Preset string
}

var Effects = i18n.ByLocale(func() []Effect {
	return []Effect{
		{i18n.T("ribbon.toolbar.appear"), "entr", "1"}, {i18n.T("ribbon.toolbar.fadeIn"), "entr", "10"}, {i18n.T("ribbon.toolbar.flyIn"), "entr", "2"},
		{i18n.T("ribbon.toolbar.zoom2"), "entr", "23"}, {i18n.T("ribbon.toolbar.floatIn"), "entr", "42"}, {i18n.T("ribbon.toolbar.wipe"), "entr", "22"},
		{i18n.T("slideview.pulse"), "emph", "6"}, {i18n.T("ribbon.toolbar.rotate"), "emph", "8"}, {i18n.T("slideview.growShrink"), "emph", "1"},
		{i18n.T("slideview.disappear"), "exit", "1"}, {i18n.T("ribbon.toolbar.fade"), "exit", "10"}, {i18n.T("slideview.flyOut"), "exit", "2"}, {i18n.T("statusbar.zoomOut"), "exit", "23"}, {i18n.T("slideview.wipe"), "exit", "22"},
	}
})

func EffectLabel(effect pptx.Effect) string {
	for _, e := range Effects() {
		if e.Kind == effect.Kind && e.Preset == effect.Preset {
			return e.Label
		}
	}
	return effect.Preset
}

type motion struct {
	effect     pptx.Effect
	step       int
	start, end time.Duration
	text       []int
	paragraph  int
}

func timeline(s *pptx.Slide, autoplay bool) ([]motion, int) {
	var motions []motion
	if s == nil || s.Timing == nil {
		return nil, 0
	}
	var step int
	var previousStart, previousEnd time.Duration
	for _, e := range s.Timing.Effects {
		start := previousStart
		switch {
		case e.Trigger == "onClick" && !autoplay:
			step++
			start = 0
		case e.Trigger == "afterPrev" || autoplay && e.Trigger == "onClick":
			start = previousEnd
		}
		start += time.Duration(max(0, e.DelayMs)) * time.Millisecond
		duration := time.Duration(max(1, e.DurMs)) * time.Millisecond
		var units []int
		if e.TextBuild != "" && e.Kind != "emph" {
			units = textUnits(animatedText(s.Shapes, e.Shape), e.TextBuild)
		}
		if e.TextBuild == pptx.TextByParagraph && len(units) > 0 {
			for index := 1; index < len(units); index++ {
				if index > 1 {
					if e.Trigger == "onClick" && !autoplay {
						step++
						start = 0
					} else {
						start += duration
					}
				}
				motions = append(motions, motion{effect: e, step: step, start: start, end: start + duration, text: units, paragraph: index})
			}
		} else {
			motions = append(motions, motion{effect: e, step: step, start: start, end: start + duration, text: units})
		}
		previousStart, previousEnd = start, start+duration
	}
	return motions, step
}

type AnimationFrame struct {
	Hidden, Active bool
	Progress       float64
	Effect         pptx.Effect
	Text           *TextRange
}

func evaluate(motions []motion, step, id int, elapsed time.Duration) AnimationFrame {
	out := AnimationFrame{Progress: 1}
	seen := false
	for _, m := range motions {
		if m.effect.Shape != id {
			continue
		}
		if !seen && m.effect.Kind == "entr" {
			if len(m.text) > 0 {
				out.Text = &TextRange{ByParagraph: m.paragraph > 0}
			} else {
				out.Hidden = true
			}
		}
		seen = true
		if m.step > step || m.step == step && elapsed < m.start {
			continue
		}
		progress := 1.0
		if m.step == step && elapsed < m.end {
			progress = float64(elapsed-m.start) / float64(m.end-m.start)
		}
		out.Progress = progress
		out.Effect = m.effect
		out.Active = progress < 1
		out.Text = m.textRange(progress)
		if out.Text != nil {
			out.Hidden = false
			continue
		}
		switch m.effect.Kind {
		case "entr":
			out.Hidden = false
		case "exit":
			out.Hidden = progress >= 1
		}
	}
	return out
}

type Preview struct {
	motions []motion
	start   time.Time
	length  time.Duration
}

func NewPreview(slide *pptx.Slide, now time.Time) Preview {
	motions, _ := timeline(slide, true)
	p := Preview{motions: motions, start: now}
	for _, m := range motions {
		p.length = max(p.length, m.end)
	}
	return p
}
func (p Preview) Active(now time.Time) bool { return p.length > 0 && now.Sub(p.start) < p.length }
func (p Preview) Object(id int, now time.Time) AnimationFrame {
	return evaluate(p.motions, 0, id, now.Sub(p.start))
}

func Phase(elapsed time.Duration, durationMS int) float64 {
	return math.Max(0, math.Min(1, float64(elapsed)/float64(time.Duration(max(1, durationMS))*time.Millisecond)))
}
