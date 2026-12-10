package kind

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"onepage-office/internal/core/cfb"
)

type Format uint8

const (
	FormatUnknown Format = iota
	FormatCFB
	FormatZIP
	FormatEncryptedOOXML
	FormatPDF
	FormatDOC
	FormatXLS
	FormatPPT
	FormatDOCX
	FormatXLSX
	FormatPPTX
	FormatODT
	FormatODS
	FormatODP
	FormatOFD
	FormatRTF
	FormatHTML
	FormatText
	FormatCSV
)

func (f Format) Kind() Kind {
	switch f {
	case FormatPDF, FormatOFD:
		return PDF
	case FormatDOC, FormatDOCX, FormatODT, FormatRTF, FormatHTML, FormatText:
		return DOC
	case FormatXLS, FormatXLSX, FormatODS, FormatCSV:
		return XLS
	case FormatPPT, FormatPPTX, FormatODP:
		return PPT
	default:
		return Home
	}
}

// Sniff identifies an Office container by its contents. path disambiguates
// plain text from CSV, which share an encoding and have no file signature.
func Sniff(source io.ReaderAt, size int64, path string) (Format, error) {
	if size < 0 {
		return FormatUnknown, fmt.Errorf("invalid document size %d", size)
	}
	prefix := make([]byte, min(size, 4096))
	if _, err := source.ReadAt(prefix, 0); err != nil && len(prefix) > 0 {
		return FormatUnknown, err
	}
	switch {
	case bytes.HasPrefix(prefix, []byte(cfb.Signature)):
		doc, err := cfb.Open(source, size)
		if err != nil {
			return FormatCFB, err
		}
		switch {
		case doc.HasStream("WordDocument"):
			return FormatDOC, nil
		case doc.HasStream("Workbook"), doc.HasStream("Book"):
			return FormatXLS, nil
		case doc.HasStream("PowerPoint Document"):
			return FormatPPT, nil
		case doc.HasStream("EncryptionInfo") && doc.HasStream("EncryptedPackage"):
			return FormatEncryptedOOXML, nil
		default:
			return FormatCFB, nil
		}
	case bytes.HasPrefix(prefix, []byte("PK\x03\x04")), bytes.HasPrefix(prefix, []byte("PK\x05\x06")),
		bytes.HasPrefix(prefix, []byte("PK\x07\x08")):
		return sniffZIP(source, size)
	case bytes.Contains(prefix[:min(len(prefix), 1024)], []byte("%PDF-")):
		return FormatPDF, nil
	}

	decoded := textPrefix(prefix, size > int64(len(prefix)))
	value := strings.ToLower(strings.TrimSpace(decoded))
	if strings.HasPrefix(value, "{\\rtf") {
		return FormatRTF, nil
	}
	if looksLikeHTML(value) {
		return FormatHTML, nil
	}
	if decoded != "" || strings.EqualFold(filepath.Ext(path), ".txt") && size == 0 ||
		strings.EqualFold(filepath.Ext(path), ".csv") && size == 0 {
		if strings.EqualFold(filepath.Ext(path), ".csv") {
			return FormatCSV, nil
		}
		return FormatText, nil
	}
	return FormatUnknown, nil
}

func sniffZIP(source io.ReaderAt, size int64) (Format, error) {
	r, err := zip.NewReader(source, size)
	if err != nil {
		return FormatZIP, err
	}
	var types *zip.File
	var named Format
	for _, file := range r.File {
		switch file.Name {
		case "[Content_Types].xml":
			types = file
		case "word/document.xml":
			named = FormatDOCX
		case "xl/workbook.xml":
			named = FormatXLSX
		case "ppt/presentation.xml":
			named = FormatPPTX
		case "OFD.xml":
			return FormatOFD, nil
		case "mimetype":
			if mime := sniffODF(file); mime != FormatUnknown {
				return mime, nil
			}
		}
	}
	if types != nil {
		if format := sniffContentTypes(types); format != FormatUnknown {
			return format, nil
		}
	}
	if named != FormatUnknown {
		return named, nil
	}
	return FormatZIP, nil
}

func sniffContentTypes(file *zip.File) Format {
	r, err := file.Open()
	if err != nil {
		return FormatUnknown
	}
	defer r.Close()
	decoder := xml.NewDecoder(io.LimitReader(r, 256<<10))
	for {
		token, err := decoder.Token()
		if err != nil {
			return FormatUnknown
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "Override" {
			for _, attr := range start.Attr {
				if attr.Name.Local != "ContentType" {
					continue
				}
				switch attr.Value {
				case "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml", "application/vnd.ms-word.document.macroEnabled.main+xml":
					return FormatDOCX
				case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml", "application/vnd.ms-excel.sheet.macroEnabled.main+xml":
					return FormatXLSX
				case "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml", "application/vnd.ms-powerpoint.presentation.macroEnabled.main+xml":
					return FormatPPTX
				}
			}
		}
	}
}

func sniffODF(file *zip.File) Format {
	r, err := file.Open()
	if err != nil {
		return FormatUnknown
	}
	defer r.Close()
	mime, err := io.ReadAll(io.LimitReader(r, 128))
	if err != nil {
		return FormatUnknown
	}
	switch strings.TrimSpace(string(mime)) {
	case "application/vnd.oasis.opendocument.text":
		return FormatODT
	case "application/vnd.oasis.opendocument.spreadsheet":
		return FormatODS
	case "application/vnd.oasis.opendocument.presentation":
		return FormatODP
	default:
		return FormatUnknown
	}
}

func textPrefix(prefix []byte, truncated bool) string {
	switch {
	case bytes.HasPrefix(prefix, []byte{0xff, 0xfe}), bytes.HasPrefix(prefix, []byte{0xfe, 0xff}):
		var order binary.ByteOrder = binary.BigEndian
		if prefix[0] == 0xff {
			order = binary.LittleEndian
		}
		units := make([]uint16, 0, len(prefix)/2-1)
		for i := 2; i+1 < len(prefix); i += 2 {
			units = append(units, order.Uint16(prefix[i:]))
		}
		prefix = []byte(string(utf16.Decode(units)))
	default:
		prefix = bytes.TrimPrefix(prefix, []byte("\xef\xbb\xbf"))
		if truncated {
			// The end of the prefix can fall inside a UTF-8 code point.
			for i := max(0, len(prefix)-3); i < len(prefix); i++ {
				if utf8.RuneStart(prefix[i]) && !utf8.FullRune(prefix[i:]) {
					prefix = prefix[:i]
					break
				}
			}
		}
		if !utf8.Valid(prefix) {
			return ""
		}
	}
	value := string(prefix)
	for _, ch := range value {
		if unicode.IsControl(ch) && !strings.ContainsRune("\t\n\r\f", ch) {
			return ""
		}
	}
	return value
}

func looksLikeHTML(value string) bool {
	for {
		switch {
		case strings.HasPrefix(value, "<!--"):
			_, after, ok := strings.Cut(value, "-->")
			if !ok {
				return false
			}
			value = strings.TrimSpace(after)
		case strings.HasPrefix(value, "<?xml"):
			_, after, ok := strings.Cut(value, "?>")
			if !ok {
				return false
			}
			value = strings.TrimSpace(after)
		default:
			for _, tag := range []string{
				"<!doctype html", "<html", "<head", "<body", "<meta", "<title", "<table", "<div", "<p",
				"<h1", "<h2", "<h3", "<h4", "<h5", "<h6", "<ol", "<ul", "<pre", "<span",
			} {
				if after, ok := strings.CutPrefix(value, tag); ok && len(after) > 0 && strings.ContainsRune(" >\r\n\t/", rune(after[0])) {
					return true
				}
			}
			return false
		}
	}
}
