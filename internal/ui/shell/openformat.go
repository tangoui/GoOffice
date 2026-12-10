package shell

import (
	"context"

	"io"
	"os"
	"path/filepath"
	"strings"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/legacydoc"
	"onepage-office/internal/core/odf"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/textformat"
)

var openFormatPasswordError = i18n.Error("shell.openformat.thisFormatCanTRetainThePasswordTo")

func loadWordFile(ctx context.Context, path string) (*docx.Document, textformat.Format, textformat.Encoding, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, textformat.Unknown, "", err
	}
	head, err := io.ReadAll(io.LimitReader(file, 8192))
	file.Close()
	if err != nil {
		return nil, textformat.Unknown, "", err
	}
	if textformat.Sniff(path, head) != textformat.Unknown {
		return textformat.Open(path)
	}
	switch extension(path) {
	case ".odt":
		doc, err := odf.OpenText(ctx, path)
		return doc, textformat.Unknown, "", err
	case ".docx", ".docm":
		doc, err := docx.Open(ctx, path)
		return doc, textformat.Unknown, "", err
	default:
		return nil, textformat.Unknown, "", i18n.Error("shell.openformat.thisDocumentFormatIsnTSupportedYet")
	}
}

func wordTextExtension(format textformat.Format) string {
	switch format {
	case textformat.RTF:
		return ".rtf"
	case textformat.TXT:
		return ".txt"
	case textformat.HTML:
		return ".html"
	}
	return ""
}

func writableWordExtension(ext string) bool {
	switch ext {
	case ".docx", ".docm", ".doc", ".odt", ".rtf", ".txt", ".html", ".htm":
		return true
	}
	return false
}

func writeWordFile(ctx context.Context, path string, doc *docx.Document, encoding textformat.Encoding, password string) error {
	if err := checkMacroSave(path, wordMacroExtension(doc)); err != nil {
		return err
	}
	switch extension(path) {
	case ".doc":
		if password != "" {
			return openFormatPasswordError
		}
		return legacydoc.Save(ctx, path, doc)
	case ".odt":
		if password != "" {
			return openFormatPasswordError
		}
		return odf.SaveText(ctx, path, doc)
	case ".rtf", ".txt", ".html", ".htm":
		if password != "" {
			return openFormatPasswordError
		}
		return textformat.Save(ctx, path, doc, encoding)
	default:
		return doc.SaveWithPassword(ctx, path, password)
	}
}

func loadSheetFile(ctx context.Context, path string) (*sheet.Workbook, error) {
	if extension(path) == ".ods" {
		return odf.OpenSheet(ctx, path)
	}
	return sheet.Open(ctx, path)
}

func writeSheetFile(ctx context.Context, path string, book *sheet.Workbook, password string) error {
	if err := checkMacroSave(path, sheetMacroExtension(book)); err != nil {
		return err
	}
	switch extension(path) {
	case ".xls":
		if password != "" {
			return openFormatPasswordError
		}
		return book.SaveBIFF8(ctx, path)
	case ".ods":
		if password != "" {
			return openFormatPasswordError
		}
		if err := odf.SaveSheet(ctx, path, book); err != nil {
			return err
		}
		book.MarkSaved()
		return nil
	default:
		return book.SaveWithPassword(ctx, path, password)
	}
}

func loadPresentationFile(ctx context.Context, path string) (*pptx.Presentation, error) {
	if extension(path) == ".odp" {
		return odf.OpenPresentation(ctx, path)
	}
	return pptx.Open(ctx, path)
}

func writePresentationFile(ctx context.Context, path string, deck *pptx.Presentation, password string) error {
	if err := checkMacroSave(path, slideMacroExtension(deck)); err != nil {
		return err
	}
	if extension(path) == ".odp" {
		if password != "" {
			return openFormatPasswordError
		}
		return odf.SavePresentation(ctx, path, deck)
	}
	return deck.SaveWithPassword(ctx, path, password)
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
