package shell

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/video"

	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/pptmedia"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/widget"
)

type pptShowMode uint8

const (
	pptShowStandard pptShowMode = iota
	pptShowRehearsal
	pptShowNarration
)

type pptShowMedia struct {
	mode           pptShowMode
	tab            *workspace.Doc
	app            *tango.App
	post           func(func())
	dir            string
	pageRect       geom.Rect
	visit          int
	clips          []pptx.SlideMedia
	players        map[int]*video.Player
	transition     *video.Player
	transitionLoop bool
	clipError      string
	record         *pptmedia.Recording
	recordAt       time.Time
	recordingBusy  bool
	recordPage     *pptx.Slide
	closed         bool
}

func (m *pptShowMedia) stopClips() {
	for _, clip := range m.players {
		_ = clip.Close()
	}
	clear(m.players)
}

func (m *pptShowMedia) stopTransition() {
	if m.transition != nil {
		_ = m.transition.Close()
		m.transition = nil
	}
	m.transitionLoop = false
}

func (m *pptShowMedia) play(asset pptx.MediaAsset, id string, draw, loop bool) (*video.Player, error) {
	bundle, err := pptMediaBundle()
	if err != nil {
		return nil, err
	}
	if err := bundle.CheckPlayback(); err != nil {
		return nil, err
	}
	if m.dir == "" {
		m.dir, err = os.MkdirTemp("", "gooffice-ppt-play-")
		if err != nil {
			return nil, err
		}
	}
	path, err := stagePPTMedia(m.dir, id, asset)
	if err != nil {
		return nil, err
	}
	player, err := video.New(m.app, video.Options{LibraryPath: bundle.LibMPV, Video: draw, OnEvent: func(event video.Event) {
		if m.post != nil {
			m.post(func() {
				if event.Err != nil {
					m.clipError = "媒体播放失败：" + event.Err.Error()
				}
			})
		}
	}})
	if err != nil {
		return nil, err
	}
	if err := player.Open(path, video.OpenOptions{}); err != nil {
		_ = player.Close()
		return nil, err
	}
	if loop {
		_ = player.SetLoop(true)
	}
	return player, nil
}

func (m *pptShowMedia) toggle(clip pptx.SlideMedia) {
	id := clip.Picture.ID
	if player := m.players[id]; player != nil {
		state := player.State()
		switch {
		case state.Phase == video.Ended || state.Phase == video.Failed:
			_ = player.Close()
			delete(m.players, id)
		case state.Paused:
			_ = player.Play()
			return
		default:
			_ = player.Pause()
			return
		}
	}
	player, err := m.play(clip.Asset, fmt.Sprintf("visit-%d-clip-%d", m.visit, id), clip.Kind == pptx.VideoMedia, false)
	if err != nil {
		m.clipError = "媒体播放失败：" + err.Error()
		return
	}
	if m.players == nil {
		m.players = make(map[int]*video.Player)
	}
	m.players[id] = player
	m.clipError = ""
}

func (m *pptShowMedia) sync(s *Shell, v *pptDocument, show *pptShowState) {
	state := show.state
	if m.visit == state.Visit() || state.Ended || m.app == nil {
		return
	}
	s.finishPPTNarration(v, m)
	m.visit = state.Visit()
	m.stopClips()
	if !m.transitionLoop {
		m.stopTransition()
	}
	m.clipError = ""
	page := state.Slides[state.Index]
	m.clips = page.Media()
	if m.mode == pptShowNarration {
		m.stopTransition()
		return
	}
	if t := page.Transition; t != nil && t.Sound != nil {
		m.stopTransition()
		if asset := page.TransitionAudio(); asset.Extension != "" {
			player, err := m.play(asset, fmt.Sprintf("visit-%d-transition", m.visit), false, t.Sound.Loop)
			if err != nil {
				m.clipError = "切换声音播放失败：" + err.Error()
			} else {
				m.transition, m.transitionLoop = player, t.Sound.Loop
			}
		}
	}
	for _, clip := range m.clips {
		if clip.Auto {
			m.toggle(clip)
		}
	}
}

func (s *Shell) drawPPTShowMedia(c *ui.Context, v *pptDocument, show *pptShowState) {
	m := &show.media
	if show.state.Ended || show.state.Blank != "" || m.mode == pptShowNarration {
		return
	}
	bounds, scale := fitShow(m.pageRect, v.p)
	slide := show.state.Slides[show.state.Index]
	buttons := make([]pptx.SlideMedia, 0, len(m.clips))
	for _, clip := range m.clips {
		if clip.Kind == pptx.NarrationMedia {
			continue
		}
		buttons = append(buttons, clip)
		r := objectBounds(slide.Shapes, clip.Picture.ID, scale, v.p, slide)
		if r.W <= 0 || r.H <= 0 || show.state.Object(clip.Picture.ID).Hidden {
			continue
		}
		x, y := bounds.X+r.X, bounds.Y+r.Y
		box := layout.Abs(x, y, layout.Unset, layout.Unset)
		if player := m.players[clip.Picture.ID]; player != nil && clip.Kind == pptx.VideoMedia && player.State().Phase != video.Ended && player.State().Phase != video.Failed {
			ui.Video(c, player, box, layout.Size(r.W, r.H))
		}
		hit := ui.Div(c, box, layout.Size(r.W, r.H))
		if hit.Interact(input.CursorPointer).Clicked {
			m.toggle(clip)
			c.Invalidate()
		}
	}
	if len(buttons) == 0 && m.clipError == "" {
		return
	}
	bottom := float32(54)
	if show.presenter {
		bottom = 60
	}
	ui.Row(c, func() {
		for _, clip := range buttons {
			player := m.players[clip.Picture.ID]
			action := "播放"
			var position string
			if player != nil {
				state := player.State()
				if !state.Paused && state.Phase != video.Ended && state.Phase != video.Failed {
					action = "暂停"
				}
				if state.Phase == video.Ready {
					at := int(state.Position.Seconds())
					position = fmt.Sprintf("%02d:%02d", at/60, at%60)
				}
			}
			title := action + " " + clip.Asset.Name
			button := ui.Row(c, func() { label(c, title, 13, showWhite) }, layout.H(34), layout.MaxW(280), layout.PadVH(0, 10), layout.Middle()).Radius(6).Bg(showButton)
			if buttonHit(c, button, title, false, showDark).Clicked {
				m.toggle(clip)
				c.Invalidate()
			}
			if position != "" {
				label(c, position, 12, showWhite)
			}
		}
		if m.clipError != "" {
			label(c, m.clipError, 13, showWhite)
		}
	}, layout.Abs(16, layout.Unset, 16, bottom), layout.Center(), layout.Middle(), layout.Gap(8))
}

func (s *Shell) togglePPTNarration(v *pptDocument, m *pptShowMedia, page *pptx.Slide) {
	if m.recordingBusy || m.app == nil {
		return
	}
	if m.record != nil {
		s.finishPPTNarration(v, m)
		return
	}
	m.recordingBusy = true
	go func() {
		bundle, err := pptMediaBundle()
		var rec *pptmedia.Recording
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			rec, err = bundle.Record(ctx)
			cancel()
		}
		m.app.Post(func() {
			m.recordingBusy = false
			if m.closed || v.show == nil || v.show.state.Slides[v.show.state.Index] != page {
				if rec != nil {
					go rec.Discard()
				}
				return
			}
			if err != nil {
				m.clipError = "无法录制旁白：" + err.Error()
			} else {
				m.record, m.recordAt, m.recordPage = rec, time.Now(), page
				m.clipError = ""
			}
			if m.post != nil {
				m.post(func() {})
			}
		})
	}()
}

func (s *Shell) finishPPTNarration(v *pptDocument, m *pptShowMedia) {
	if m.record == nil {
		return
	}
	rec, page := m.record, m.recordPage
	m.record, m.recordPage = nil, nil
	m.recordingBusy = true
	go func() {
		data, err := rec.Finish()
		m.app.Post(func() {
			m.recordingBusy = false
			if err != nil {
				m.clipError = "保存旁白失败：" + strings.TrimSpace(err.Error())
				widget.Toast(m.clipError)
			} else if slices.Contains(v.p.Slides, page) && slices.Contains(s.ws.Docs(), m.tab) {
				v.viewFor(page).Checkpoint()
				if err := page.SetNarration("录制旁白.wav", data); err != nil {
					widget.Toast("保存旁白失败：" + err.Error())
				} else {
					m.tab.Dirty = true
					v.versions[page]++
					delete(v.thumbs, page)
					widget.Toast("旁白已加入幻灯片")
				}
			}
			if m.post != nil {
				m.post(func() {})
			}
		})
	}()
}

func (s *Shell) finishPPTShowMedia(v *pptDocument, show *pptShowState) {
	m := &show.media
	m.closed = true
	m.stopClips()
	m.stopTransition()
	if m.dir != "" {
		_ = os.RemoveAll(m.dir)
	}
	s.finishPPTNarration(v, m)
	times := show.state.FinishRehearsal()
	if len(times) == 0 || m.app == nil || m.tab == nil {
		return
	}
	pages := show.state.Slides
	m.app.Post(func() {
		if !slices.Contains(s.ws.Docs(), m.tab) {
			return
		}
		choice, err := dialog.Message(m.app, dialog.MessageOptions{Parent: s.pptSave.media.surface,
			Title: "保存排练计时", Message: fmt.Sprintf("将这次记录的 %d 张幻灯片时长用于自动放映和视频导出？", len(times)),
			Buttons: []string{"保存计时", "舍弃"}})
		if err != nil || choice != 0 {
			return
		}
		v.recordDeck()
		for index, duration := range times {
			page := pages[index]
			if slices.Contains(v.p.Slides, page) {
				page.SetAdvanceTime(duration)
			}
		}
		v.changed(m.tab)
		widget.Toast("排练计时已保存到演示文稿")
	})
}
