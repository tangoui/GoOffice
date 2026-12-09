package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/pptmedia"
	"gooffice/internal/ui/slideview"
	"gooffice/internal/ui/widget"
)

type pptMediaWindow struct {
	app          *tango.App
	surface      *tango.Surface
	exportCancel context.CancelFunc
}

func (s *Shell) pptVideoMenu() widget.MenuItem {
	id, caption := "p:export:video", "导出为视频"
	if s.pptSave.media.exportCancel != nil {
		id, caption = "p:export:video:cancel", "取消视频导出"
	}
	return widget.MenuItem{Label: caption, Run: func() { _ = s.reg.Run(id) }}
}

func (s *Shell) registerPPTMedia(register func(string, string, func(*pptDocument))) {
	register("ins:audio", "音频", func(v *pptDocument) { s.insertPPTMedia(v, pptx.AudioMedia) })
	register("ins:video", "视频", func(v *pptDocument) { s.insertPPTMedia(v, pptx.VideoMedia) })
	register("transsound", "声音", s.pptTransitionSound)
	register("record", "录制旁白", func(v *pptDocument) { s.startPPTShowMode(v, v.index, true, pptShowNarration) })
	register("rehearse:start", "排练计时", func(v *pptDocument) { s.startPPTShowMode(v, 0, true, pptShowRehearsal) })
	register("export:video", "导出为视频", s.exportPPTVideo)
	register("export:video:cancel", "取消视频导出", func(*pptDocument) {
		if cancel := s.pptSave.media.exportCancel; cancel != nil {
			cancel()
		}
	})
}

var pptAudioFiles = []string{"*.wav", "*.mp3", "*.m4a", "*.aac", "*.aiff", "*.aif", "*.flac", "*.ogg", "*.opus", "*.wma"}
var pptVideoFiles = []string{"*.mp4", "*.mov", "*.m4v", "*.avi", "*.mkv", "*.webm", "*.mpg", "*.mpeg", "*.wmv"}

func (w *pptMediaWindow) pick(title string, patterns []string) (string, []byte, error) {
	if w.app == nil {
		return "", nil, dialog.ErrCanceled
	}
	paths, err := dialog.Open(w.app, dialog.FileOptions{Parent: w.surface, Title: title,
		Filters: []dialog.FileFilter{{Name: title, Patterns: patterns}}})
	if err != nil {
		return "", nil, err
	}
	if len(paths) != 1 {
		return "", nil, dialog.ErrCanceled
	}
	info, err := os.Stat(paths[0])
	if err != nil {
		return "", nil, err
	}
	if info.Size() > 240<<20 {
		return "", nil, errors.New("媒体文件不能超过 240 MB")
	}
	data, err := os.ReadFile(paths[0])
	return filepath.Base(paths[0]), data, err
}

func (s *Shell) insertPPTMedia(v *pptDocument, kind pptx.MediaKind) {
	title, patterns := "插入音频", pptAudioFiles
	if kind == pptx.VideoMedia {
		title, patterns = "插入视频", pptVideoFiles
	}
	name, data, err := s.pptSave.media.pick(title, patterns)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	w, h := v.p.SlideWEMU/2, v.p.SlideHEMU/2
	if kind == pptx.AudioMedia {
		w, h = v.p.SlideWEMU/7, v.p.SlideHEMU/7
	}
	x := dml.Xfrm{OffX: (v.p.SlideWEMU - w) / 2, OffY: (v.p.SlideHEMU - h) / 2, ExtCX: w, ExtCY: h}
	v.view().Checkpoint()
	pic, err := v.current().AddMedia(kind, name, data, nil, x)
	if err != nil {
		widget.Toast(title + "失败：" + err.Error())
		return
	}
	v.view().Selected = []int{pic.ID}
	v.changed(s.ws.Active())
}

func (s *Shell) pptTransitionSound(v *pptDocument) {
	w := &s.pptSave.media
	if w.app == nil {
		return
	}
	button, err := dialog.Message(w.app, dialog.MessageOptions{Parent: w.surface, Title: "切换声音",
		Message: "选择切换到这张幻灯片时播放的声音。", Buttons: []string{"选择音频…", "移除声音", "取消"}})
	if err != nil || button < 0 || button > 1 {
		s.pdfDialogError(err)
		return
	}
	var name string
	var data []byte
	if button == 0 {
		name, data, err = w.pick("选取切换声音", []string{"*.wav"})
		if err != nil {
			s.pdfDialogError(err)
			return
		}
	}
	v.view().Checkpoint()
	if err := v.current().SetTransitionSound(name, data); err != nil {
		widget.Toast("设置切换声音失败：" + err.Error())
		return
	}
	v.changed(s.ws.Active())
}

func (s *Shell) exportPPTVideo(v *pptDocument) {
	w := &s.pptSave.media
	if w.app == nil || w.exportCancel != nil {
		return
	}
	tab := s.ws.Active()
	name := strings.TrimSuffix(tab.Title, filepath.Ext(tab.Title)) + ".mp4"
	path, err := dialog.Save(w.app, dialog.FileOptions{Parent: w.surface, Title: "导出为视频",
		Filename: name, CanCreateDirs: true, Filters: []dialog.FileFilter{{Name: "MP4", Patterns: []string{"*.mp4"}}}})
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if !strings.EqualFold(filepath.Ext(path), ".mp4") {
		path += ".mp4"
	}
	dir, err := os.MkdirTemp("", "gooffice-ppt-export-")
	if err != nil {
		widget.Toast("导出视频失败：" + err.Error())
		return
	}
	snapshot := filepath.Join(dir, "snapshot.pptx")
	if err := v.p.Save(context.Background(), snapshot); err != nil {
		os.RemoveAll(dir)
		widget.Toast("导出视频失败：" + err.Error())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.exportCancel = cancel
	widget.Toast("正在导出 MP4，可用“取消视频导出”停止。")
	go func() {
		defer os.RemoveAll(dir)
		bundle, err := pptMediaBundle()
		if err == nil {
			err = exportPPTSnapshot(ctx, bundle, snapshot, path, dir, func(done int) {
				w.app.Post(func() { widget.Toast(fmt.Sprintf("正在导出视频，已完成 %d 张", done)) })
			})
		}
		w.app.Post(func() {
			cancel()
			w.exportCancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				widget.Toast("已取消视频导出")
			case err != nil:
				widget.Toast("导出视频失败：" + err.Error())
			default:
				widget.Toast("MP4 已导出")
			}
		})
	}()
}

func exportPPTSnapshot(ctx context.Context, bundle pptmedia.Bundle, snapshot, target, dir string, progress func(int)) error {
	p, err := pptx.Open(ctx, snapshot)
	if err != nil {
		return err
	}
	v := newPPTDocument(p)
	const width, height, fps = 1280, 720, 24
	area := geom.R(0, 0, width, height)
	bounds, scale := fitShow(area, p)
	var pages []pptmedia.VideoSlide
	var slides []*pptx.Slide
	var transitionLoop string
	for i, page := range p.Slides {
		if page.Hidden {
			continue
		}
		d, stored := page.AdvanceTime()
		if !stored {
			d = 5 * time.Second
		}
		part := pptmedia.VideoSlide{Duration: d}
		perSlide := func(id int, asset pptx.MediaAsset) (string, error) {
			return stagePPTMedia(dir, fmt.Sprintf("page-%d-media-%d", i, id), asset)
		}
		if t := page.Transition; t != nil && t.Sound != nil {
			transitionLoop = ""
			if asset := page.TransitionAudio(); len(asset.Data()) > 0 {
				path, err := perSlide(0, asset)
				if err != nil {
					return err
				}
				if t.Sound.Loop {
					transitionLoop = path
				} else {
					part.Tracks = append(part.Tracks, pptmedia.VideoTrack{Path: path})
				}
			}
		}
		if transitionLoop != "" {
			part.Tracks = append(part.Tracks, pptmedia.VideoTrack{Path: transitionLoop, Loop: true})
		}
		for _, media := range page.Media() {
			path, err := perSlide(media.Picture.ID, media.Asset)
			if err != nil {
				return err
			}
			track := pptmedia.VideoTrack{Path: path}
			if media.Kind == pptx.VideoMedia {
				rect := objectBounds(page.Shapes, media.Picture.ID, scale, p, page)
				track.Rect = image.Rect(int(bounds.X+rect.X), int(bounds.Y+rect.Y), int(bounds.X+rect.X+rect.W), int(bounds.Y+rect.Y+rect.H))
				if track.Rect.Empty() {
					continue
				}
			}
			part.Tracks = append(part.Tracks, track)
		}
		pages = append(pages, part)
		slides = append(slides, page)
	}
	v.p.Slides = slides
	cpu := &paint.CPU{}
	var list paint.List
	var now time.Time
	render := func(_ context.Context, index int, at time.Duration) (image.Image, error) {
		now = time.Unix(1, 0)
		show := slideview.NewShow(slides, index, func() time.Time { return now })
		show.SetExportTime(at, pages[index].Duration)
		list.Reset()
		paintShowFrame(&list, v, show, area)
		err := cpu.Render(&list, geom.Size{W: width, H: height}, 1)
		return cpu.Image(), err
	}
	return bundle.Export(ctx, target, width, height, fps, pages, render, progress)
}

func stagePPTMedia(dir, file string, asset pptx.MediaAsset) (string, error) {
	ext := asset.Extension
	if len(ext) > 8 || len(ext) < 2 || ext[0] != '.' || strings.ContainsAny(ext, "/\\:") {
		return "", errors.New("无法识别媒体文件类型")
	}
	path := filepath.Join(dir, file+ext)
	return path, os.WriteFile(path, asset.Data(), 0600)
}
