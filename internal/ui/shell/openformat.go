package shell

import (
	"context"
	"path/filepath"
	"strings"

	"gooffice/internal/core/odf"
	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/sheet"
)

func loadWordFile(ctx context.Context, path string) (*docx.Document, error) {
	if extension(path) == ".odt" {
		return odf.OpenText(ctx, path)
	}
	return docx.Open(ctx, path)
}

func writeWordFile(ctx context.Context, path string, doc *docx.Document) error {
	if extension(path) == ".odt" {
		return odf.SaveText(ctx, path, doc)
	}
	return doc.Save(ctx, path)
}

func loadSheetFile(ctx context.Context, path string) (*sheet.Workbook, error) {
	if extension(path) == ".ods" {
		return odf.OpenSheet(ctx, path)
	}
	return sheet.Open(ctx, path)
}

func writeSheetFile(ctx context.Context, path string, book *sheet.Workbook) error {
	if extension(path) != ".ods" {
		return book.Save(ctx, path)
	}
	if err := odf.SaveSheet(ctx, path, book); err != nil {
		return err
	}
	book.MarkSaved()
	return nil
}

func loadPresentationFile(ctx context.Context, path string) (*pptx.Presentation, error) {
	if extension(path) == ".odp" {
		return odf.OpenPresentation(ctx, path)
	}
	return pptx.Open(ctx, path)
}

func writePresentationFile(ctx context.Context, path string, deck *pptx.Presentation) error {
	if extension(path) == ".odp" {
		return odf.SavePresentation(ctx, path, deck)
	}
	return deck.Save(ctx, path)
}

func extension(name string) string {
	return strings.ToLower(filepath.Ext(name))
}

func formatDefaultName(title, current, standard, open string) string {
	ext := standard
	if extension(current) == open {
		ext = open
	}
	if extension(title) == standard || extension(title) == open {
		title = strings.TrimSuffix(title, filepath.Ext(title))
	}
	return title + ext
}
