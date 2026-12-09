package shell

import (
	"github.com/tangoui/tango/ui/text"
	"gooffice/internal/core/fontfallback"
	"gooffice/internal/core/i18n"
	"gooffice/internal/core/kind"
	"gooffice/internal/core/sheet"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/documentfont"
)

func documentFontStatus(doc *workspace.Doc) string {
	replaced := false
	switch doc.Kind {
	case kind.DOC:
		view, _ := doc.Payload.(*wordDocument)
		replaced = view != nil && view.fontsReplaced.Load()
	case kind.XLS:
		view, _ := doc.Payload.(*xlsDocument)
		replaced = view != nil && view.fontsReplaced
	case kind.PPT:
		view, _ := doc.Payload.(*pptDocument)
		replaced = view != nil && view.fontsReplaced
	}
	if replaced {
		return i18n.T("word.font.missingFontsReplaced")
	}
	return ""
}

func xlsDocumentFont(style text.Style, requested sheet.Font, value string) (text.Style, bool) {
	style.Italic = requested.Italic
	script := fontfallback.ScriptFor([]rune(value), requested.Name)
	if requested.Name == "" && script == fontfallback.Western {
		return style, false
	}
	style.FontFamily = requested.Name
	return documentfont.Resolve(style, script, false)
}
