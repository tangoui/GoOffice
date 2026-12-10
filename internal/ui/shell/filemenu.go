package shell

import (
	"path/filepath"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) newMenuItems() []widget.MenuItem {
	items := []widget.MenuItem{
		{Label: i18n.T("shell.commands.wordDocument"), Icon: "text", Shortcut: "⌘N", Run: func() { s.ws.New(kind.DOC) }},
		{Label: i18n.T("ribbon.toolbar.table"), Icon: "grid", Run: func() { s.ws.New(kind.XLS) }},
		{Label: i18n.T("shell.filemenu.presentation"), Icon: "layout", Run: func() { s.ws.New(kind.PPT) }},
		{Separator: true},
		{Label: i18n.T("shell.filemenu.newFromTemplate"), Icon: "box", Run: s.openTemplates},
	}
	return append(items, s.diagramNewItems()...)
}

func (s *Shell) fileMenuItems() []widget.MenuItem {
	doc := s.ws.Active()
	stage := stageForKind(doc.Kind)
	items := []widget.MenuItem{
		{Label: i18n.T("shell.commands.new"), Icon: "new", Sub: s.newMenuItems},
		{Label: i18n.T("shell.commands.open"), Icon: "open", Shortcut: "⌘O", Run: func() { s.chooseFiles(kind.Home) }},
		{Label: i18n.T("shell.filemenu.recent"), Icon: "clock", Sub: s.recentMenuItems},
		{Separator: true},
		{Label: i18n.T("shell.commands.save"), Icon: "save", Shortcut: "⌘S", Stage: stage},
		{Label: i18n.T("shell.commands.saveAs"), Icon: "saveas", Shortcut: "⌘⇧S", Stage: stage},
		{Label: i18n.T("shell.filemenu.export"), Icon: "share", Stage: stage, Sub: func() []widget.MenuItem {
			items := []widget.MenuItem{
				{Label: i18n.T("shell.filemenu.exportAsPdf"), Stage: stage},
				{Label: i18n.T("shell.filemenu.exportAsImages"), Stage: stage},
				{Label: i18n.T("shell.filemenu.exportAsMarkdownForAi"), Stage: "M1"},
			}
			if s.xlsReady() || s.activePPT() != nil {
				items[0].Run, items[0].Stage = s.exportOfficePDF, ""
			}
			if doc.Kind == kind.PPT {
				items = append(items, s.pptVideoMenu())
				if v := s.activePPT(); v != nil && v.poster {
					items[1] = widget.MenuItem{Label: i18n.T("addons.exportPng"), Run: func() { s.exportPosterPNG(doc, v) }}
				}
			}
			return items
		}},
		{Separator: true},
		{Label: i18n.T("ribbon.toolbar.printPreview"), Icon: "eye", Stage: stage},
		{Label: i18n.T("shell.filemenu.print"), Icon: "print", Shortcut: "⌘P", Stage: stage},
		{Label: i18n.T("word.view.pageSetup"), Icon: "margin", Stage: stage},
		{Separator: true},
		{Label: i18n.T("shell.filemenu.versionHistory"), Icon: "clock", Disabled: doc.Path == "" || !s.canSaveDocument(), Run: s.openHistory},
		{Label: i18n.T("shell.filemenu.encryptDocument"), Icon: "lock", Disabled: !s.canProtectActive(), Run: func() { s.openDocumentProtection(false) }},
		{Label: i18n.T("shell.properties.documentProperties"), Icon: "info", Disabled: !s.canSaveDocument(), Run: s.openDocumentProperties},
		{Separator: true},
		{Label: i18n.T("shell.commands.settings"), Icon: "gear", Shortcut: "⌘,", Run: func() { s.openSettings(0) }},
		{Label: i18n.T("capture.title"), Icon: "crop", Disabled: s.capture.source == nil, Run: s.openCapture},
		{Label: i18n.T("shell.commands.close"), Icon: "close", Shortcut: "⌘W", Run: func() { s.close(doc.ID) }},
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
					{Label: i18n.T("shell.filemenu.exportAsOfd"), Run: func() { s.exportPDFAsOFD(view) }},
					{Label: i18n.T("ribbon.toolbar.exportComments"), Run: func() { _ = s.reg.Run("pd:export") }},
				}
			}
		} else {
			items[14].Disabled = false
			items[14].Run = func() { view.infoOpen = true }
			items[6].Sub = func() []widget.MenuItem {
				return []widget.MenuItem{{Label: i18n.T("shell.filemenu.exportAsPdf"), Run: s.exportOfficePDF}}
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
				{Label: i18n.T("shell.filemenu.exportAsPdf"), Run: s.exportOfficePDF},
				{Label: i18n.T("shell.filemenu.exportAsMarkdownForAi"), Run: s.openAI},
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
	}
	if s.activePPT() != nil {
		for index, action := range map[int]string{4: "save", 5: "saveas", 8: "print", 9: "print"} {
			items[index].Stage = ""
			items[index].Run = func() { _ = s.reg.Run(action) }
		}
		items[6].Stage = ""
	}
	if v := s.activeDiagram(); v != nil {
		s.diagramFileMenu(items, v)
	}
	items = s.appendMacroMenu(items)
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
		items = append(items, widget.MenuItem{Label: i18n.T("shell.filemenu.noMatchingFiles"), Disabled: true})
	}
	return items
}
