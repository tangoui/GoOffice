package shell

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"time"
	"unicode/utf8"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/service/updater"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"gooffice/internal/core/appinfo"
	"gooffice/internal/core/update"
	"gooffice/internal/ui/widget"
)

type aboutState struct {
	ctx     context.Context
	post    func(func())
	restart func()
	source  *updater.Updater
	busy    bool
	status  string
	release *updater.Release
}

func (s *Shell) StartUpdates(ctx context.Context, app *tango.App, runner *ui.Runner, manifestURL, publicKey string) {
	source, err := update.NewSource(manifestURL, publicKey, "")
	state := aboutState{ctx: ctx, post: runner.Post, restart: app.Quit, source: source}
	if err == nil {
		outcome, err := source.Confirm()
		switch {
		case err != nil:
			state.status = "无法确认更新：" + err.Error()
		case outcome.Status == updater.StatusRolledBack:
			state.status = "更新失败，已恢复到版本 " + outcome.From
			widget.Toast(state.status)
		}
	}
	runner.Post(func() { s.about = state })
	if source == nil {
		return
	}
	go func() {
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				runner.Post(func() { s.checkForUpdates(false) })
				timer.Reset(24 * time.Hour)
			}
		}
	}()
}

func (s *Shell) checkForUpdates(manual bool) {
	a := &s.about
	if a.busy {
		return
	}
	if a.source == nil {
		widget.Toast("更新源尚未配置")
		return
	}
	a.busy, a.status = true, "正在检查更新…"
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()
		release, err := a.source.Check(ctx)
		a.post(func() {
			a.busy, a.release = false, release
			switch {
			case err != nil:
				a.status = "检查更新失败：" + err.Error()
			case release == nil:
				a.status = "已是最新版本"
			default:
				a.status = "发现新版本 " + release.Version
				if !update.CanInstall(release.Format, runtime.GOOS, os.Getenv("APPIMAGE")) {
					a.status += "，请通过系统软件包管理器更新"
				}
			}
			if manual || release != nil {
				widget.Toast(a.status)
			}
		})
	}()
}

func (s *Shell) canRestartForUpdate() bool {
	for _, doc := range s.ws.Docs() {
		if doc.Dirty {
			return false
		}
		if x, ok := doc.Payload.(*xlsDocument); ok && x.edit != nil {
			return false
		}
		if pdf, ok := doc.Payload.(*pdfDocument); ok && pdf.inlineText != nil {
			return false
		}
	}
	return true
}

func (s *Shell) installUpdate() {
	a := &s.about
	release := a.release
	if a.busy || release == nil || !update.CanInstall(release.Format, runtime.GOOS, os.Getenv("APPIMAGE")) {
		return
	}
	if !s.canRestartForUpdate() {
		widget.Toast("请先保存打开的文档，再安装更新")
		return
	}
	a.busy, a.status = true, "正在下载更新…"
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Minute)
		defer cancel()
		dir, err := os.MkdirTemp("", "gooffice-update-")
		var payload *updater.Payload
		if err == nil {
			payload, err = a.source.Download(ctx, release, dir)
		}
		if err != nil {
			if dir != "" {
				_ = os.RemoveAll(dir)
			}
			a.post(func() { a.updateFailed(err) })
			return
		}
		stopCleanup := context.AfterFunc(a.ctx, func() { _ = os.RemoveAll(dir) })
		// Apply stages the replacement synchronously. Recheck for edits on
		// the UI thread immediately before staging and quitting.
		a.post(func() {
			stopCleanup()
			defer os.RemoveAll(dir)
			if !s.canRestartForUpdate() {
				a.busy, a.status = false, "请先保存打开的文档，再安装更新"
				widget.Toast(a.status)
				return
			}
			if err := a.source.Apply(payload); err != nil {
				a.updateFailed(err)
				return
			}
			a.restart()
		})
	}()
}

func (a *aboutState) updateFailed(err error) {
	a.busy, a.status = false, fmt.Sprintf("更新失败：%v", err)
	widget.Toast(a.status)
}

func (s *Shell) drawAbout(c *ui.Context) {
	p := s.palette()
	a := &s.about
	ui.Column(c, func() {
		initial, _ := utf8.DecodeRuneInString(appinfo.Name)
		ui.Row(c, func() { label(c, string(initial), 24, p.OnAccent).Weight(text.Weight(700)) },
			layout.Size(56, 56), layout.Center(), layout.Middle(), layout.Margin(geom.Insets{Bottom: 12})).Bg(p.Accent).Radius(14)
		label(c, appinfo.Name, 16, p.Ink).Weight(text.Weight(700))
		label(c, "版本 "+appinfo.Version+" · 开源软件", 12.5, p.Ink3).
			Layout(layout.Margin(geom.Insets{Top: 4, Bottom: 14}))
		if s.aboutButton(c, "检查更新", a.busy) {
			s.checkForUpdates(true)
			c.Invalidate()
		}
		if a.status != "" {
			ui.Text(c, a.status).Color(p.Ink3).Size(12.5).Layout(layout.Margin(geom.Insets{Top: 8}))
		}
		if a.release != nil && update.CanInstall(a.release.Format, runtime.GOOS, os.Getenv("APPIMAGE")) {
			if s.aboutButton(c, "下载并重启", a.busy) {
				s.installUpdate()
				c.Invalidate()
			}
		}
	}, layout.AlignItems(layout.AlignCenter), layout.Margin(geom.Insets{Top: 24, Bottom: 10}))
	s.settingRow(c, "许可证", "", func() { label(c, "待定", 12.5, p.Ink3) })
	s.stagedSetting(c, "第三方组件", "PDF 渲染、表格读写等开源库", "查看", "M5")
}

func (s *Shell) aboutButton(c *ui.Context, title string, disabled bool) bool {
	p := s.palette()
	box := ui.Row(c, func() { label(c, title, 13, p.Ink2) },
		layout.H(30), layout.PadVH(0, 12), layout.Middle()).Bg(p.Panel).Border(1, p.Line).Radius(6)
	return buttonHit(c, box, title, disabled, p.Hover).Clicked && !disabled
}
