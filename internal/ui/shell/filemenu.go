package shell

import (
	"path/filepath"

	"gooffice/internal/core/kind"
	"gooffice/internal/ui/widget"
)

func (s *Shell) newMenuItems() []widget.MenuItem {
	return []widget.MenuItem{
		{Label: "文字文档", Icon: "text", Shortcut: "⌘N", Run: func() { s.ws.New(kind.DOC) }},
		{Label: "表格", Icon: "grid", Run: func() { s.ws.New(kind.XLS) }},
		{Label: "演示", Icon: "layout", Run: func() { s.ws.New(kind.PPT) }},
		{Separator: true},
		{Label: "从模板新建…", Icon: "box", Run: s.openTemplates},
	}
}

func (s *Shell) fileMenuItems() []widget.MenuItem {
	doc := s.ws.Active()
	stage := stageForKind(doc.Kind)
	items := []widget.MenuItem{
		{Label: "新建", Icon: "new", Sub: s.newMenuItems},
		{Label: "打开…", Icon: "open", Shortcut: "⌘O", Run: func() { s.chooseFiles(kind.Home) }},
		{Label: "最近使用", Icon: "clock", Sub: s.recentMenuItems},
		{Separator: true},
		{Label: "保存", Icon: "save", Shortcut: "⌘S", Stage: stage},
		{Label: "另存为…", Icon: "saveas", Shortcut: "⌘⇧S", Stage: stage},
		{Label: "导出", Icon: "share", Stage: stage, Sub: func() []widget.MenuItem {
			items := []widget.MenuItem{
				{Label: "导出为 PDF", Stage: stage},
				{Label: "导出为图片", Stage: stage},
				{Label: "导出为 Markdown（给 AI）", Stage: "M1"},
			}
			if doc.Kind == kind.PPT {
				items = append(items, s.pptVideoMenu())
			}
			return items
		}},
		{Separator: true},
		{Label: "打印预览", Icon: "eye", Stage: stage},
		{Label: "打印…", Icon: "print", Shortcut: "⌘P", Stage: stage},
		{Label: "页面设置…", Icon: "margin", Stage: stage},
		{Separator: true},
		{Label: "历史版本", Icon: "clock", Disabled: doc.Path == "" || !s.canSaveDocument(), Run: s.openHistory},
		{Label: "文档加密…", Icon: "lock", Disabled: !s.canProtectActive(), Run: func() { s.openDocumentProtection(false) }},
		{Label: "文档属性", Icon: "info", Disabled: !s.canSaveDocument(), Run: s.openDocumentProperties},
		{Separator: true},
		{Label: "设置", Icon: "gear", Shortcut: "⌘,", Run: func() { s.openSettings(0) }},
		{Label: "关闭", Icon: "close", Shortcut: "⌘W", Run: func() { s.close(doc.ID) }},
	}
	if view := s.activePDF(); view != nil {
		for _, i := range []int{5, 6, 8, 9, 14} {
			items[i].Stage = ""
		}
		if view.fixed == nil {
			items[4].Stage = ""
			items[4].Run = func() { s.saveActivePDF(false) }
			items[6].Sub = func() []widget.MenuItem {
				return []widget.MenuItem{
					{Label: "导出为 OFD", Run: func() { s.exportPDFAsOFD(view) }},
					{Label: "导出批注", Run: func() { _ = s.reg.Run("pd:export") }},
				}
			}
		} else {
			items[14].Disabled = false
			items[14].Run = func() { view.infoOpen = true }
			items[6].Sub = func() []widget.MenuItem {
				return []widget.MenuItem{{Label: "导出为 PDF", Run: func() { s.exportOFDAsPDF(view) }}}
			}
		}
		items[5].Run = func() { s.saveActiveDocument(true) }
		items[8].Run = func() { s.openPDFPrint(view, nil) }
		items[9].Run = items[8].Run
	}
	if view := s.activeDocument(); view != nil && view.editor != nil {
		for _, i := range []int{4, 5, 6, 8, 9, 10} {
			items[i].Stage = ""
		}
		items[4].Run = func() { s.saveActiveDocument(false) }
		items[5].Run = func() { s.saveActiveDocument(true) }
		items[6].Sub = func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: "导出为 PDF", Run: s.exportWordPDF},
				{Label: "导出为 Markdown（给 AI）", Run: s.openAI},
			}
		}
		items[8].Run = s.printActiveDocument
		items[9].Run = s.printActiveDocument
		items[10].Run = func() { s.openWordPageSettings(view, 0) }
	}
	if x := s.activeXLS(); x != nil && x.book != nil {
		for index, action := range map[int]string{4: "save", 5: "saveas", 8: "print", 9: "print"} {
			items[index].Stage = ""
			items[index].Run = func() { _ = s.reg.Run(action) }
		}
		items[6].Stage = ""
		items[6].Sub = func() []widget.MenuItem {
			return []widget.MenuItem{{Label: "导出为 PDF", Run: func() { s.exportSheetPDF(x) }}}
		}
	}
	if v := s.activePPT(); v != nil {
		for index, action := range map[int]string{4: "save", 5: "saveas", 8: "print", 9: "print"} {
			items[index].Stage = ""
			items[index].Run = func() { _ = s.reg.Run(action) }
		}
		items[6].Stage = ""
		items[6].Sub = func() []widget.MenuItem {
			return append([]widget.MenuItem{{Label: "导出为 PDF", Run: func() { s.exportSlidesPDF(v) }}}, s.pptVideoMenu())
		}
	}
	return items
}

func (s *Shell) recentMenuItems() []widget.MenuItem {
	recents := s.st.Recents(kind.Home)
	var items []widget.MenuItem
	for _, recent := range recents[:min(10, len(recents))] {
		items = append(items, widget.MenuItem{
			Label: filepath.Base(recent.Path), Run: func() { s.openRecent(recent.Path, recent.Missing) },
		})
	}
	if len(items) == 0 {
		items = append(items, widget.MenuItem{Label: "没有找到匹配的文件", Disabled: true})
	}
	return items
}
