package shell

import (
	"fmt"
	"image/color"
	"math"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/uihost"

	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/ui/slidepaint"
	"gooffice/internal/ui/slideview"
	"gooffice/internal/ui/widget"
)

var showDark = color.NRGBA{R: 27, G: 29, B: 34, A: 255}
var showWhite = color.NRGBA{R: 230, G: 232, B: 236, A: 255}
var showBlack = color.NRGBA{A: 255}
var showButton = color.NRGBA{R: 42, G: 46, B: 54, A: 255}

type pptShowState struct {
	state     *slideview.Show
	presenter bool
	kioskNext time.Time
	close     func()
}

func (s *Shell) bindPPTShow(app *tango.App) {
	s.pptDisplays = func() []screen.Display { displays, _ := screen.All(app); return displays }
	s.pptLaunch = func(v *pptDocument, show *pptShowState) {
		app.Post(func() {
			surfaceOpts := tango.SurfaceOptions{
				Title: "GoOffice 放映", Width: 1400, Height: 900, Centered: true, Resizable: true, Auxiliary: true,
				Appearance: tango.Appearance{TitleBar: tango.TitleBarNone},
			}
			for _, display := range s.pptDisplays() {
				if display.ID == v.anim.display {
					surfaceOpts.Centered = false
					surfaceOpts.X, surfaceOpts.Y = display.Bounds.X+12, display.Bounds.Y+12
					surfaceOpts.Width, surfaceOpts.Height = min(1400, display.WorkArea.Width-24), min(900, display.WorkArea.Height-24)
					break
				}
			}
			_, surface, err := uihost.Open(app, uihost.Options{Surface: surfaceOpts, Flavor: NewTangoTheme}, func(c *ui.Context) { s.drawPPTShow(c, v, show) }, ui.RunnerOptions{})
			if err != nil {
				v.show = nil
				widget.Toast("无法启动放映：" + err.Error())
				return
			}
			show.close = surface.Close
			surface.OnClosed(func() {
				if v.show == show {
					v.goTo(show.state.Index, false)
					v.show = nil
				}
			})
			if err := surface.Fullscreen(); err != nil {
				surface.Close()
				widget.Toast("无法进入全屏：" + err.Error())
				return
			}
			surface.Focus()
		})
	}
}

func (s *Shell) startPPTShow(v *pptDocument, index int, presenter bool) {
	if v.show != nil {
		return
	}
	v.edit = nil
	state := slideview.NewShow(v.p.Slides, index, time.Now)
	if state.Ended {
		widget.Toast("没有可以放映的幻灯片")
		return
	}
	state.Loop = v.flags["ploop"] || v.anim.showMode == "kiosk"
	v.show = &pptShowState{state: state, presenter: presenter || v.anim.showPresenter}
	if v.anim.showMode == "kiosk" {
		v.show.kioskNext = time.Now().Add(5 * time.Second)
	}
	if s.pptLaunch != nil {
		s.pptLaunch(v, v.show)
	}
}

func (s *Shell) drawPPTShow(c *ui.Context, v *pptDocument, show *pptShowState) {
	state := show.state
	if !show.kioskNext.IsZero() {
		now := time.Now()
		if !now.Before(show.kioskNext) {
			state.Next()
			show.kioskNext = now.Add(5 * time.Second)
		}
		c.WakeAt(c.Now().Add(time.Until(show.kioskNext)))
	}
	if state.Moving() {
		c.WakeAt(c.Now().Add(time.Second / 60))
	}
	area := ui.StackBox(c, func() {
		if show.presenter {
			s.drawPPTPresenter(c, v, show)
			return
		}
		page := ui.Div(c, layout.Fill()).Semantics(a11y.RoleGroup, "幻灯片放映")
		page.Paint(func(l *paint.List, r geom.Rect) {
			width := min(r.W*.96, 1100)
			paintShowFrame(l, v, state, geom.R(r.X+(r.W-width)/2, r.Y, width, r.H))
		})
		if page.Interact(input.CursorPointer).Clicked {
			state.Next()
			c.Invalidate()
		}
		ui.Row(c, func() {
			label(c, "← → 翻页 · 点击下一步 · Esc 退出放映", 12, color.NRGBA{R: 255, G: 255, B: 255, A: 145})
		}, layout.Abs(0, layout.Unset, 0, 14), layout.Center()).A11yHidden()
		ui.Row(c, func() {
			for _, control := range []struct {
				icon, title string
				run         func()
			}{
				{"prev", "上一页", state.Prev}, {"next", "下一页", state.Next}, {"speaker", "演讲者视图", func() { show.presenter = true }}, {"x", "结束放映", func() { state.Ended = true }},
			} {
				box := ui.Row(c, func() { s.symbol(c, control.icon, 16, showWhite) }, layout.Size(30, 30), layout.Center(), layout.Middle()).Radius(15).Bg(showButton)
				if buttonHit(c, box, control.title, false, showDark).Clicked {
					control.run()
					c.Invalidate()
				}
			}
		}, layout.Abs(16, layout.Unset, layout.Unset, 14), layout.Gap(4))
	}, layout.Fill()).Bg(showBlack).Semantics(a11y.RoleGroup, "放映窗口").A11yKeyboard()
	area.Focusable(input.CursorDefault)
	if c.Focused() == 0 {
		c.SetFocus(area.ID())
	}
	for _, ev := range c.EventsFor(area.ID()) {
		switch ev := ev.(type) {
		case input.KeyEvent:
			if ev.Down {
				key := showKeyName(ev.Key)
				if key != "" {
					state.Key(key)
					c.Invalidate()
				}
			}
		case input.TextInput:
			for _, r := range ev.Text {
				if r >= '0' && r <= '9' {
					state.Key(string(r))
				}
			}
		}
	}
	if state.Ended && show.close != nil {
		fc := show.close
		show.close = nil
		fc()
	}
}

func showKeyName(k input.Key) string {
	return map[input.Key]string{
		input.KeyRight: "Right", input.KeyLeft: "Left", input.KeyUp: "Up", input.KeyDown: "Down", input.KeySpace: "Space", input.KeyEnter: "Enter",
		input.KeyPageUp: "PageUp", input.KeyPageDown: "PageDown", input.KeyBackspace: "Backspace", input.KeyEscape: "Escape", input.KeyHome: "Home",
		input.KeyEnd: "End", input.KeyB: "B", input.KeyW: "W", input.KeyN: "N", input.KeyP: "P",
	}[k]
}

func fitShow(r geom.Rect, p *pptx.Presentation) (geom.Rect, float32) {
	w, h := slidepaint.SlideSize(p)
	if w <= 0 || h <= 0 {
		return geom.Rect{}, 1
	}
	scale := min(r.W/w, r.H/h)
	return geom.R(r.X+(r.W-w*scale)/2, r.Y+(r.H-h*scale)/2, w*scale, h*scale), scale
}

func paintShowFrame(l *paint.List, v *pptDocument, state *slideview.Show, r geom.Rect) {
	l.Fill(r, geom.Rad(0), showBlack)
	if state.Ended || state.Index >= len(v.p.Slides) || state.Blank == "black" {
		return
	}
	if state.Blank == "white" {
		l.Fill(r, geom.Rad(0), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		return
	}
	bounds, scale := fitShow(r, v.p)
	slide := v.p.Slides[state.Index]
	kind, phase := state.Transition()
	opt := slidepaint.Opt{Origin: geom.Pt(bounds.X, bounds.Y), Assets: v.images, Object: func(id int) slidepaint.ObjectFrame {
		return visualAnimation(state.Object(id), objectBounds(slide.Shapes, id, scale, v.p, v.p.Slides[state.Index]), bounds.H)
	}}
	paintPPTTransition(l, v.p, slide, bounds, scale, opt, kind, phase)
}

func paintPPTTransition(l *paint.List, p *pptx.Presentation, slide *pptx.Slide, r geom.Rect, scale float32, opt slidepaint.Opt, kind string, phase float64) {
	if phase >= 1 || kind == "" {
		slidepaint.Paint(l, slide, p, scale, opt)
		return
	}
	l.Clip(r, geom.Rad(0))
	defer l.Pop()
	progress := float32(phase)
	switch kind {
	case "fade":
		l.Opacity(progress)
		defer l.Pop()
	case "push", "cover", "pull":
		dx, dy := r.W*(1-progress), float32(0)
		if slide.Transition != nil {
			switch slide.Transition.Direction {
			case "r":
				dx = -dx
			case "u":
				dx, dy = 0, r.H*(1-progress)
			case "d":
				dx, dy = 0, -r.H*(1-progress)
			}
		}
		l.Transform(geom.Translate(dx, dy))
		defer l.Pop()
	case "wipe":
		wipe := geom.R(r.X, r.Y, r.W*progress, r.H)
		if slide.Transition != nil {
			switch slide.Transition.Direction {
			case "r":
				wipe.X = r.X + r.W - wipe.W
			case "u":
				wipe = geom.R(r.X, r.Y+r.H*(1-progress), r.W, r.H*progress)
			case "d":
				wipe = geom.R(r.X, r.Y, r.W, r.H*progress)
			}
		}
		l.Clip(wipe, geom.Rad(0))
		defer l.Pop()
	case "zoom":
		s := .6 + .4*progress
		l.Transform(geom.ScaleAround(s, s, geom.Pt(r.X+r.W/2, r.Y+r.H/2)))
		defer l.Pop()
		l.Opacity(progress)
		defer l.Pop()
	default:
		l.Opacity(progress)
		defer l.Pop()
	}
	slidepaint.Paint(l, slide, p, scale, opt)
}

func objectBounds(shapes []pptx.Shape, id int, scale float32, p *pptx.Presentation, slide *pptx.Slide) geom.Rect {
	k := scale / slidepaint.EMUPerPoint
	for _, shape := range shapes {
		if slideview.ShapeID(shape) == id {
			var x *dml.Xfrm
			if s, ok := shape.(*pptx.SpShape); ok {
				f := slidepaint.ShapeTransform(slide, p, s)
				x = &f
			} else {
				x = slideview.Xfrm(shape)
			}
			if x != nil {
				return geom.R(float32(x.OffX)*k, float32(x.OffY)*k, float32(x.ExtCX)*k, float32(x.ExtCY)*k)
			}
		}
		if g, ok := shape.(*pptx.Group); ok {
			if r := objectBounds(g.Shapes, id, scale, p, slide); r != (geom.Rect{}) {
				return r
			}
		}
	}
	return geom.Rect{}
}

func visualAnimation(f slideview.AnimationFrame, r geom.Rect, slideHeight float32) slidepaint.ObjectFrame {
	out := slidepaint.ObjectFrame{Hidden: f.Hidden}
	if !f.Active || f.Hidden {
		return out
	}
	p := float32(f.Progress)
	eased := p * (2 - p)
	if f.Effect.Kind == "exit" {
		eased = 1 - eased
	}
	center := geom.Pt(r.X+r.W/2, r.Y+r.H/2)
	if f.Effect.Kind == "emph" {
		switch f.Effect.Preset {
		case "8":
			out.Transform = geom.RotateAround(float64(p)*2*math.Pi, center)
		default:
			s := 1 + float32(math.Sin(float64(p)*math.Pi))*.2
			out.Transform = geom.ScaleAround(s, s, center)
		}
		return out
	}
	switch f.Effect.Preset {
	case "1":
		out.Hidden = f.Effect.Kind == "exit"
	case "2":
		out.Transform = geom.Translate(0, (1-eased)*slideHeight)
		out.Opacity = max(.001, eased)
	case "22":
		out.ClipFraction = max(.001, eased)
	case "23":
		s := .3 + .7*eased
		out.Transform = geom.ScaleAround(s, s, center)
		out.Opacity = max(.001, eased)
	case "42":
		out.Transform = geom.Translate(0, (1-eased)*slideHeight*.15)
		out.Opacity = max(.001, eased)
	default:
		out.Opacity = max(.001, eased)
	}
	return out
}

func (s *Shell) drawPPTPresenter(c *ui.Context, v *pptDocument, show *pptShowState) {
	state := show.state
	p := state.Presenter()
	c.WakeAt(c.Now().Add(500 * time.Millisecond))
	button := func(title string, run func()) {
		buttonColor := showButton
		if title == "结束放映" {
			buttonColor = color.NRGBA{R: 229, G: 72, B: 77, A: 255}
		}
		box := ui.Row(c, func() { label(c, title, 13, showWhite) }, layout.H(30), layout.PadVH(0, 12), layout.Middle()).Bg(buttonColor).Radius(6)
		if buttonHit(c, box, title, false, showDark).Clicked {
			run()
			c.Invalidate()
		}
	}
	ui.Column(c, func() {
		ui.Row(c, func() {
			s.symbol(c, "timer", 16, showWhite)
			n := int(p.Elapsed.Seconds())
			label(c, fmt.Sprintf("%02d:%02d:%02d", n/3600, n/60%60, n%60), 22, showWhite)
			pause := "暂停"
			if p.Paused {
				pause = "继续"
			}
			button(pause, state.ToggleTimer)
			button("重新计时", state.ResetTimer)
			ui.Div(c, layout.Grow(1))
			label(c, c.Now().Format("15:04"), 13, showWhite)
			button("结束放映", func() { state.Ended = true })
		}, layout.H(46), layout.Gap(18), layout.PadVH(0, 18), layout.Middle())
		width := c.Size().W
		ui.Row(c, func() {
			current := ui.Div(c, layout.W((width-54)*.63), layout.Grow(1))
			current.Paint(func(l *paint.List, r geom.Rect) {
				bounds, _ := fitShow(r, v.p)
				l.Shadows(bounds, geom.Rad(0), []paint.Shadow{{Y: 8, Blur: 30, Color: color.NRGBA{A: 128}}})
				paintShowFrame(l, v, state, bounds)
			})
			if current.Interact(input.CursorPointer).Clicked {
				state.Next()
				c.Invalidate()
			}
			ui.Column(c, func() {
				label(c, "下一张", 12, showWhite)
				next := ui.Div(c, layout.H((width-54)*.37*.5625)).Bg(showBlack)
				next.Paint(func(l *paint.List, r geom.Rect) {
					if p.Next >= 0 {
						bounds, scale := fitShow(r, v.p)
						slidepaint.Paint(l, v.p.Slides[p.Next], v.p, scale, slidepaint.Opt{Origin: geom.Pt(bounds.X, bounds.Y), Assets: v.images})
					} else {
						slidepaint.DrawText(l, slidepaint.TextSpan{Text: "放映结束", Origin: geom.Pt(r.X+r.W/2-26, r.Y+r.H/2), Size: 13, Color: showWhite})
					}
				})
				label(c, "备注", 12, showWhite)
				ui.Scroll(c, func() {
					value := p.Notes
					if value == "" {
						value = "（这一页没有备注）"
					}
					label(c, value, 15, showWhite)
				}, layout.Grow(1), layout.Pad(14)).Label("放映备注")
			}, layout.Grow(1), layout.MinW(0), layout.Gap(10))
		}, layout.Grow(1), layout.MinH(0), layout.Gap(18), layout.Pad(18))
		ui.Row(c, func() {
			button("上一张", state.Prev)
			label(c, fmt.Sprintf("第 %d / %d 张", p.Page, p.Total), 13, showWhite)
			button("下一张", state.Next)
			box := ui.Row(c, func() { label(c, "全部幻灯片", 13, showWhite) }, layout.H(30), layout.PadVH(0, 12), layout.Middle()).Bg(showButton).Radius(6)
			if buttonHit(c, box, "全部幻灯片", false, showDark).Clicked {
				var items []widget.MenuItem
				for i, slide := range v.p.Slides {
					if !slide.Hidden {
						items = append(items, widget.MenuItem{Label: fmt.Sprintf("第 %d 张", i+1), Run: func() { state.Jump(i); c.Invalidate() }})
					}
				}
				r := box.Rect()
				widget.OpenMenu(c, "全部幻灯片", items, geom.Pt(r.X, r.Y))
			}
		}, layout.H(52), layout.Center(), layout.Middle(), layout.Gap(10))
	}, layout.Fill()).Bg(showDark)
}
