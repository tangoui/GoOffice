package shell

import (
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
)

func wordMacroExtension(doc *docx.Document) string {
	if doc.HasVBAProject() {
		return ".docm"
	}
	if doc.HasMacroData() {
		return ".docx"
	}
	return ""
}

func sheetMacroExtension(book *sheet.Workbook) string {
	if book.HasVBAProject() {
		return ".xlsm"
	}
	if book.HasMacroData() {
		return ".xlsx"
	}
	return ""
}

func slideMacroExtension(deck *pptx.Presentation) string {
	if deck.HasMacroData() {
		return ".pptx"
	}
	return ""
}

func checkMacroSave(path, required string) error {
	actual := extension(path)
	if actual == required || required == "" || required == ".xlsx" && actual == ".xlsm" || required == ".docx" && actual == ".docm" {
		return nil
	}
	return i18n.Error("macro.saveFormat")
}
