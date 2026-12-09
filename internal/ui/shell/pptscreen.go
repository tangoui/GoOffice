package shell

import (
	"context"
	"slices"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/i18n"
	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/pptmedia"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/widget"
)

type pptScreenCapture struct {
	open    bool
	target  *pptx.Slide
	started <-chan captureStart
	record  *pptmedia.ScreenRecording
	saved   <-chan captureEnd
	cancel  context.CancelFunc
}

type captureStart struct {
	record *pptmedia.ScreenRecording
	err    error
}

type captureEnd struct {
	video []byte
	err   error
}

func (s *Shell) registerPPTScreenCapture(add func(command.Command)) {
	add(command.Command{ID: "p:record:screen", Label: i18n.T("m6d.screenRecord"),
		Enabled: func() bool {
			v := s.activePPT()
			return s.pptSave.media.screenSource != nil && v != nil && v.current() != nil && v.screenCapture.cancel == nil
		},
		Run: func(string) {
			v := s.activePPT()
			v.screenCapture = pptScreenCapture{open: true}
		}})
}

func (s *Shell) drawPPTScreenCapture(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.screenCapture
	if d.cancel == nil && !d.open {
		return
	}
	s.pollPPTScreen(tab, v)
	var next string
	switch {
	case d.started != nil:
		next = i18n.T("m6d.screenRecordStarting")
	case d.saved != nil:
		next = i18n.T("m6d.screenRecordSaving")
	case d.record != nil:
		next = i18n.T("m6d.screenRecording")
	case !d.open:
		return
	}
	if d.cancel != nil {
		d.open = true
		c.WakeAt(c.Now().Add(80 * time.Millisecond))
	}
	ui.Modal(c, &d.open, i18n.T("m6d.screenRecord")).Centered().Width(430).NoFooter().
		MaskClosable(false).Keyboard(d.cancel == nil).Closable(d.cancel == nil).Body(func() {
		ui.Column(c, func() {
			if next != "" {
				label(c, next, 13, s.palette().Ink)
			}
			if d.cancel == nil && ui.Button(c, i18n.T("m6d.screenRecordStart")).Clicked() {
				s.startPPTScreen(v)
				c.Invalidate()
			}
			if d.record != nil && d.saved == nil && ui.Button(c, i18n.T("m6d.screenRecordStop")).Clicked() {
				d.finish()
				c.Invalidate()
			}
			if d.cancel != nil && ui.Button(c, i18n.T("pdf.print.cancel")).Clicked() {
				d.close()
				c.Invalidate()
			}
		}, layout.Gap(10))
	})
}

func (s *Shell) startPPTScreen(v *pptDocument) {
	factory := s.pptSave.media.screenSource
	if factory == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	start := make(chan captureStart, 1)
	d := &v.screenCapture
	d.cancel, d.started, d.target = cancel, start, v.current()
	go func() {
		bundle, err := pptMediaBundle()
		if err != nil && bundle.FFmpeg == "" {
			start <- captureStart{err: err}
			return
		}
		source, err := factory(ctx)
		if err != nil {
			start <- captureStart{err: err}
			return
		}
		rec, err := bundle.RecordScreen(ctx, source)
		start <- captureStart{record: rec, err: err}
	}()
}

func (d *pptScreenCapture) finish() {
	saved := make(chan captureEnd, 1)
	record := d.record
	d.saved = saved
	go func() {
		data, err := record.Finish()
		saved <- captureEnd{video: data, err: err}
	}()
}

func (s *Shell) pollPPTScreen(tab *workspace.Doc, v *pptDocument) {
	d := &v.screenCapture
	select {
	case start := <-d.started:
		d.started = nil
		d.record = start.record
		if start.err != nil {
			d.close()
			widget.Toast(i18n.T("m6d.screenRecordFailed"))
		}
	default:
	}
	select {
	case result := <-d.saved:
		slide := d.target
		d.close()
		if result.err != nil || !slices.Contains(v.p.Slides, slide) {
			widget.Toast(i18n.T("m6d.screenRecordFailed"))
			return
		}
		width, height := v.p.SlideWEMU/2, v.p.SlideHEMU/2
		frame := dml.Xfrm{OffX: width / 2, OffY: height / 2, ExtCX: width, ExtCY: height}
		view := v.viewFor(slide)
		view.Checkpoint()
		pic, err := slide.AddMedia(pptx.VideoMedia, i18n.T("m6d.screenRecordFilename")+".mp4", result.video, nil, frame)
		if err != nil {
			widget.Toast(i18n.T("m6d.screenRecordFailed"))
			return
		}
		view.Selected = []int{pic.ID}
		tab.Dirty = true
		delete(v.thumbs, slide)
		v.versions[slide]++
	default:
	}
}

func (d *pptScreenCapture) close() {
	if d.cancel != nil {
		d.cancel()
	}
	*d = pptScreenCapture{}
}
