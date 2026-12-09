package shell

import (
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/core/i18n"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/slidepaint"
	"gooffice/internal/ui/slideview"
	"gooffice/internal/ui/widget"
)

type pptThumbDrag struct {
	startX         float32
	at, boundary   int
	start          float32
	active, moving bool
}

func (s *Shell) drawPPTThumbnails(c *ui.Context, tab *workspace.Doc, v *pptDocument, width float32) {
	p := s.palette()
	var rects []geom.Rect
	w, h := slidepaint.SlideSize(v.p)
	if w <= 0 || h <= 0 {
		return
	}
	const thumbW = 150
	thumbH := float32(thumbW) * h / w
	scroll := ui.Scroll(c, func() {
		for i, slide := range v.p.Slides {
			ui.Key(c, slide, func() {
				ink := p.Ink3
				selected := slices.Contains(v.selected, i)
				if selected {
					ink = p.PPT
				}
				name := fmt.Sprintf(i18n.T("slides.thumbs.slide"), i+1)
				row := ui.Row(c, func() {
					ui.Column(c, func() {
						label(c, fmt.Sprint(i+1), 11.5, ink)
						if slide.Timing != nil || slide.Transition != nil {
							label(c, "★", 9, p.Ink4)
						}
					}, layout.W(16), layout.Shrink(0), layout.AlignItems(layout.AlignEnd))
					box := ui.Div(c, layout.Size(thumbW, thumbH), layout.Shrink(0)).
						Bg(p.Paper).Radius(3).Shadow(paperShadow())
					box.Paint(func(l *paint.List, r geom.Rect) {
						if img := v.thumbs[slide]; img != nil {
							if slide.Hidden {
								l.Opacity(.45)
								defer l.Pop()
							}
							l.DrawImage(img, r, geom.Rad(2))
						}
					})
					if selected {
						box.PaintOver(func(l *paint.List, r geom.Rect) { l.Stroke(r, geom.Rad(3), 2, p.PPT) })
					}
				}, layout.Gap(6), layout.H(thumbH), layout.Shrink(0)).
					Semantics(a11y.RoleButton, name)
				hit := row.Focusable(input.CursorPointer)
				if hit.FocusVisible {
					row.Border(2, popupFocusColor(c))
				}
				if selected {
					row.A11yState(a11y.Selected)
				}
				if v.thumbDrag.moving && (v.thumbDrag.boundary == i || i == len(v.p.Slides)-1 && v.thumbDrag.boundary == i+1) {
					row.PaintOver(func(l *paint.List, r geom.Rect) {
						y := r.Y - 5
						if v.thumbDrag.boundary > i {
							y = r.Y + r.H + 4
						}
						l.Fill(geom.R(r.X+22, y, thumbW, 2), geom.Rad(1), p.PPT)
					})
				}
				rects = append(rects, row.Rect())
				if hit.Clicked && !v.thumbDrag.active {
					v.goTo(i, false)
					if !hit.FocusVisible {
						c.SetFocus(v.thumbFocus)
					}
					c.Invalidate()
				}
			})
		}
	}, layout.W(width), layout.Shrink(0), layout.Pad(12), layout.Gap(10))
	v.thumbFocus = scroll.ID()
	for _, ev := range c.PointerEvents() {
		switch ev.Kind {
		case input.Press:
			i := slices.IndexFunc(rects, func(r geom.Rect) bool { return r.Contains(ev.Pos) })
			if i < 0 || !scroll.Rect().Contains(ev.Pos) {
				continue
			}
			if ev.Button == input.ButtonRight {
				v.goTo(i, false)
				s.pptThumbMenu(c, tab, v, geom.R(ev.Pos.X, ev.Pos.Y, 1, 1))
			} else if ev.Button == input.ButtonLeft {
				extend := ev.Mods.Has(input.ModShift) || ev.Mods.Shortcut()
				if extend || !slices.Contains(v.selected, i) {
					v.goTo(i, extend)
				} else {
					v.index = i
					v.edit = nil
				}
				v.thumbDrag = pptThumbDrag{at: i, boundary: -1, start: ev.Pos.Y, active: true}
				c.SetFocus(v.thumbFocus)
				c.Invalidate()
			}
		case input.Move:
			d := &v.thumbDrag
			if !d.active || !d.moving && math.Abs(float64(ev.Pos.Y-d.start)) < 6 {
				continue
			}
			d.moving = true
			i := slices.IndexFunc(rects, func(r geom.Rect) bool { return ev.Pos.Y < r.Y+r.H/2 })
			if i < 0 {
				i = len(rects)
			}
			d.boundary = i
			c.Invalidate()
		case input.Release:
			d := v.thumbDrag
			if d.moving && v.reorder(v.selected, d.boundary) {
				v.changed(tab)
			}
			if d.active {
				v.thumbDrag = pptThumbDrag{}
				c.Invalidate()
			}
		}
	}
	for _, e := range c.EventsFor(v.thumbFocus) {
		key, ok := e.(input.KeyEvent)
		if !ok || !key.Down {
			continue
		}
		switch key.Key {
		case input.KeyEnter:
			if v.addSlide(nil) {
				v.changed(tab)
			}
		case input.KeyDelete, input.KeyBackspace:
			if v.removeSlides() {
				v.changed(tab)
			}
		case input.KeyUp:
			v.goTo(v.index-1, false)
		case input.KeyDown:
			v.goTo(v.index+1, false)
		case input.KeyD:
			if key.Mods.Shortcut() && v.duplicateSlide() {
				v.changed(tab)
			}
		}
		c.Invalidate()
	}
	s.queuePPTThumbnails(v)
}

func (v *pptDocument) duplicateSlide() bool {
	if v.poster {
		return false
	}
	n := len(v.p.Slides)
	v.recordDeck()
	v.p.DuplicateSlide(v.index)
	if len(v.p.Slides) == n {
		return false
	}
	v.goTo(v.index+1, false)
	return true
}

func (s *Shell) pptThumbMenu(c *ui.Context, tab *workspace.Doc, v *pptDocument, anchor geom.Rect) {
	item := func(name, icon string, run func() bool) widget.MenuItem {
		return widget.MenuItem{Label: name, Icon: icon, Run: func() {
			if run() {
				v.changed(tab)
				c.Invalidate()
			}
		}}
	}
	hide := i18n.T("ribbon.toolbar.hideSlide")
	if v.current().Hidden {
		hide = i18n.T("slides.thumbs.unhideSlide")
	}
	items := []widget.MenuItem{
		item(i18n.T("ribbon.toolbar.newSlide"), "newslide", func() bool { return v.addSlide(nil) }),
		item(i18n.T("slides.thumbs.duplicateSlide"), "dup", v.duplicateSlide),
		item(i18n.T("slides.thumbs.deleteSlide"), "trash", v.removeSlides),
		item(hide, "eye", func() bool { slide := v.current(); slide.Hidden = !slide.Hidden; slide.Touch(); return true }),
	}
	if v.poster {
		items = nil
	}
	var layouts []widget.MenuItem
	for _, l := range v.p.Layouts {
		layouts = append(layouts, item(l.Name, "layout", func() bool { v.current().Layout = l; v.current().Touch(); return true }))
	}
	items = append(items, widget.MenuItem{Label: i18n.T("ribbon.toolbar.layout"), Icon: "layout", Sub: func() []widget.MenuItem { return layouts }})
	widget.OpenMenu(c, "ppt-thumbnails", items, geom.Pt(anchor.X, anchor.Y))
}

func (s *Shell) queuePPTThumbnails(v *pptDocument) {
	if len(v.pending) > 0 {
		return
	}
	post := s.pdf.post
	var indices []int
	for i, slide := range v.p.Slides {
		if v.thumbs[slide] == nil {
			indices = append(indices, i)
		}
	}
	if len(indices) == 0 {
		return
	}
	if post == nil {
		for _, i := range indices {
			v.thumbs[v.p.Slides[i]] = slidepaint.Thumbnail(v.p.Slides[i], v.p, 176, 99, slidepaint.Opt{})
		}
		return
	}
	// Snapshot the editable shape trees on the UI thread. The worker owns the
	// copies and gets its own decoded assets for the batch.
	presentation := *v.p
	presentation.Slides = nil
	type job struct {
		target     *pptx.Slide
		slide      pptx.Slide
		generation int
		assets     *slidepaint.Media
	}
	var jobs []job
	for _, i := range indices[:min(12, len(indices))] {
		slide := v.p.Slides[i]
		copySlide := *slide
		copySlide.Shapes = slideview.CloneShapes(slide.Shapes)
		v.pending[slide] = true
		jobs = append(jobs, job{slide, copySlide, v.versions[slide], slidepaint.ReadMedia(v.p, slide)})
	}
	go func() {
		for _, job := range jobs {
			img := slidepaint.Thumbnail(&job.slide, &presentation, 176, 99, slidepaint.Opt{Media: job.assets})
			post(func() {
				delete(v.pending, job.target)
				if v.versions[job.target] == job.generation && slices.Contains(v.p.Slides, job.target) {
					v.thumbs[job.target] = image.Image(img)
				}
			})
		}
	}()
}
