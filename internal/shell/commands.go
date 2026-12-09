package shell

import (
	"strconv"
	"strings"

	"gooffice/internal/command"
	"gooffice/internal/kind"
	"gooffice/internal/ribbon"
)

func RegisterCommands(reg *command.Registry, s *Shell) {
	add := func(c command.Command) {
		if _, exists := reg.Lookup(c.ID); !exists {
			reg.Register(c)
		}
	}
	canSaveOrPrint := func() bool {
		x := s.activeXLS()
		return s.activePDF() != nil || x != nil && x.book != nil
	}
	add(command.Command{ID: "save", Label: "保存", Shortcut: "⌘S", Enabled: canSaveOrPrint, Run: func(string) {
		if x := s.activeXLS(); x != nil {
			s.saveXLS(x, false, false)
		} else {
			s.saveActivePDF(false)
		}
	}})
	add(command.Command{ID: "saveas", Label: "另存为…", Shortcut: "⌘⇧S", Enabled: canSaveOrPrint, Run: func(string) {
		if x := s.activeXLS(); x != nil {
			s.saveXLS(x, true, false)
		} else {
			s.saveActivePDF(true)
		}
	}})
	add(command.Command{ID: "print", Label: "打印", Shortcut: "⌘P", Enabled: canSaveOrPrint, Run: func(string) {
		if x := s.activeXLS(); x != nil {
			if x.commitBeforeSave() {
				x.openPrint()
			}
		} else {
			s.openPDFPrint(s.activePDF(), nil)
		}
	}})
	add(command.Command{ID: "undo", Label: "撤销", Shortcut: "⌘Z", Enabled: func() bool {
		x := s.activeXLS()
		return s.activePDF() != nil || x != nil && x.book != nil && !x.calculating && x.book.CanUndo()
	}, Run: func(string) {
		if x := s.activeXLS(); x != nil {
			x.travel(false)
		} else {
			s.travelPDF(s.activePDF(), false)
		}
	}})
	add(command.Command{ID: "redo", Label: "恢复", Shortcut: "⌘⇧Z", Enabled: func() bool {
		x := s.activeXLS()
		return s.activePDF() != nil || x != nil && x.book != nil && !x.calculating && x.book.CanRedo()
	}, Run: func(string) {
		if x := s.activeXLS(); x != nil {
			x.travel(true)
		} else {
			s.travelPDF(s.activePDF(), true)
		}
	}})
	add(command.Command{ID: "ai", Label: "转给 AI", Keywords: "Markdown", Run: func(string) {
		if x := s.activeXLS(); x != nil && x.book != nil {
			s.openXLSAI(x)
		} else {
			s.openAI()
		}
	}})
	add(command.Command{ID: "share", Label: "分享", Stage: "M5"})
	add(command.Command{ID: "open", Label: "打开…", Shortcut: "⌘O", Run: func(string) { s.chooseFiles(kind.Home) }})
	add(command.Command{ID: "settings", Label: "设置", Shortcut: "⌘,", Keywords: "偏好 外观", Run: func(string) { s.openSettings(0) }})
	add(command.Command{ID: "close", Label: "关闭", Shortcut: "⌘W", Run: func(string) { s.close(s.ws.Active().ID) }})
	add(command.Command{ID: "new", Label: "文字文档", Shortcut: "⌘N", Keywords: "新建", Run: func(string) { s.ws.New(kind.DOC) }})
	add(command.Command{ID: "palette", Label: "查找命令", Shortcut: "⌘K", Run: func(string) { s.openPalette() }})
	add(command.Command{ID: "theme", Label: "切换深色模式", Keywords: "dark 深色 主题", Run: func(string) { s.toggleTheme() }})
	add(command.Command{ID: "pd:dual", Label: "双页", Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		view := s.activePDF()
		view.Dual = !view.Dual
	}, Checked: func() bool { return s.activePDF() != nil && s.activePDF().Dual }})
	add(command.Command{ID: "pd:read", Label: "阅读模式", Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		s.activePDF().Reading = true
	}})
	add(command.Command{ID: "find", Label: "查找", Shortcut: "⌘F", Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		view := s.activePDF()
		view.FindOpen, view.findFocus = true, true
	}})
	add(command.Command{ID: "pd:export", Label: "导出批注", Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		view := s.activePDF()
		s.loadPDFAnnots(view)
		view.exportOpen = true
	}})
	add(command.Command{ID: "zoomto", Label: "显示比例", Run: func(arg string) {
		d := s.ws.Active()
		v, err := strconv.Atoi(arg)
		if arg == "fitw" {
			v, err = s.fitWidth(d), nil
		}
		if err == nil {
			s.ws.SetZoom(d.ID, v)
		}
	}})
	add(command.Command{ID: "sign", Label: "签名", Run: func(string) { s.openPDFSignature() }})
	add(command.Command{ID: "stamp", Label: "盖章", Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) { s.armPDFStamp(s.activePDF(), pdfStamps[0]) }})
	s.registerPDFTools(add)
	s.registerPDFPages(add)
	s.registerPDFToolPages(add)
	s.registerXLSCommands(add)
	for _, flag := range []struct{ id, label string }{
		{"pdfSide", "侧边栏"}, {"pdfRight", "属性栏"}, {"docSide", "导航窗格"}, {"docCmt", "批注"}, {"ruler", "标尺"},
	} {
		add(command.Command{
			ID: "flag:" + flag.id, Label: flag.label,
			Run:     func(string) { s.flags[flag.id] = !s.flags[flag.id] },
			Checked: func() bool { return s.flags[flag.id] },
		})
	}
	for _, k := range []kind.Kind{kind.PDF, kind.XLS, kind.DOC, kind.PPT} {
		var visit func([]ribbon.Item)
		visit = func(items []ribbon.Item) {
			for _, it := range items {
				if it.Action != "" {
					add(command.Command{ID: it.Action, Label: it.Label, Stage: actionStage(k, it.Action), Shortcut: prototypeTips[it.Label][0]})
				}
				for _, gallery := range it.Gallery {
					add(command.Command{ID: it.Action + ":" + gallery.Value, Label: gallery.Label, Stage: stageForKind(k)})
				}
				visit(it.Children)
			}
		}
		for _, tab := range ribbon.For(k) {
			visit(tab.Items)
		}
		for _, name := range []string{"绘图工具", "文本工具", "图片工具", "表格工具"} {
			visit(ribbon.Contextual(k, name))
		}
		for _, action := range ribbon.Actions(k) {
			add(command.Command{ID: action, Stage: actionStage(k, action)})
		}
	}
}

func stageForKind(k kind.Kind) string {
	switch k {
	case kind.XLS:
		return "M2"
	case kind.DOC:
		return "M3"
	case kind.PPT:
		return "M4"
	}
	return "M1"
}

func actionStage(k kind.Kind, action string) string {
	switch {
	case strings.HasPrefix(action, "tools:ocr"), strings.HasPrefix(action, "pd:conv"),
		strings.HasPrefix(action, "pd:hf"), action == "pd:priv", action == "pd:verify",
		action == "pd:et", action == "pd:redact":
		return "M5"
	case action == "brush":
		return "M3"
	}
	return stageForKind(k)
}
