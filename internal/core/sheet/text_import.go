package sheet

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"

	"onepage-office/internal/core/i18n"
)

type TextColumnFormat string

const (
	TextColumnGeneral TextColumnFormat = "general"
	TextColumnText    TextColumnFormat = "text"
	TextColumnNumber  TextColumnFormat = "number"
	TextColumnDate    TextColumnFormat = "date"
	TextColumnSkip    TextColumnFormat = "skip"
)

type TextImportOptions struct {
	Encoding  string
	Delimiter rune  // Zero detects a comma, semicolon or tab.
	Widths    []int // Widths in Unicode characters, followed by a remainder column.
	Columns   []TextColumnFormat
}

const maxTextImportBytes = 64 << 20

// ReadTextTable returns typed cells. A positive limit reads at most that many
// records for a preview. Zero imports all records.
func ReadTextTable(ctx context.Context, input io.Reader, options TextImportOptions, limit int) ([][]Cell, error) {
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx, input}, maxTextImportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxTextImportBytes {
		return nil, i18n.Error("sheet.m6.importTooLarge")
	}
	data, err = decodeImportText(data, options.Encoding)
	if err != nil {
		return nil, err
	}
	var read func() ([]string, error)
	if len(options.Widths) != 0 {
		for _, size := range options.Widths {
			if size < 1 || size > maxTextImportBytes {
				return nil, i18n.Error("sheet.m6.invalidWidths")
			}
		}
		scanner := bufio.NewScanner(bytes.NewReader(data))
		scanner.Buffer(make([]byte, 64<<10), maxTextImportBytes)
		read = func() ([]string, error) {
			if !scanner.Scan() {
				if err := scanner.Err(); err != nil {
					return nil, err
				}
				return nil, io.EOF
			}
			return splitFixedWidth(scanner.Text(), options.Widths), nil
		}
	} else {
		delimiter := options.Delimiter
		if delimiter == 0 {
			delimiter = detectDelimiter(data)
		}
		read = csvReader(bytes.NewReader(data), delimiter).Read
	}
	var rows [][]Cell
	cells := 0
	for limit <= 0 || len(rows) < limit {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fields, err := read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, i18n.Error("sheet.m6.invalidText")
		}
		cells += len(fields)
		if len(rows) >= MaxRows || len(fields) > MaxCols || cells > maxArrayCells {
			return nil, i18n.Error("sheet.m6.importTooLarge")
		}
		row := make([]Cell, 0, len(fields))
		for col, field := range fields {
			format := TextColumnGeneral
			if col < len(options.Columns) {
				format = options.Columns[col]
			}
			if format != TextColumnSkip {
				value, err := textImportValue(field, format)
				if err != nil {
					return nil, err
				}
				row = append(row, Cell{Value: value})
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func decodeImportText(data []byte, name string) ([]byte, error) {
	var codec encoding.Encoding
	switch name {
	case "", "auto":
		switch {
		case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
			codec = unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM)
		case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
			codec = unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM)
		case !utf8.Valid(data):
			codec = simplifiedchinese.GB18030
		}
	case "UTF-8":
		if !utf8.Valid(data) {
			return nil, i18n.Error("sheet.m6.invalidText")
		}
	case "UTF-16LE":
		codec = unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)
	case "UTF-16BE":
		codec = unicode.UTF16(unicode.BigEndian, unicode.UseBOM)
	case "GB18030":
		codec = simplifiedchinese.GB18030
	case "Big5":
		codec = traditionalchinese.Big5
	case "Shift_JIS":
		codec = japanese.ShiftJIS
	case "EUC-KR":
		codec = korean.EUCKR
	case "Windows-1252":
		codec = charmap.Windows1252
	default:
		return nil, i18n.Error("sheet.m6.invalidText")
	}
	if codec != nil {
		return codec.NewDecoder().Bytes(data)
	}
	return bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), nil
}

// SplitTextFields splits one cell without interpreting the resulting field types.
func SplitTextFields(text string, delimiter rune, widths []int) ([]string, error) {
	if len(widths) != 0 {
		for _, width := range widths {
			if width < 1 {
				return nil, i18n.Error("sheet.m6.invalidWidths")
			}
		}
		return splitFixedWidth(text, widths), nil
	}
	if delimiter == 0 {
		delimiter = detectDelimiter([]byte(text))
	}
	records, err := csvReader(strings.NewReader(text), delimiter).ReadAll()
	if err != nil || len(records) != 1 {
		return nil, i18n.Error("sheet.m6.invalidText")
	}
	return records[0], nil
}

func splitFixedWidth(text string, widths []int) []string {
	runes := []rune(text)
	out := make([]string, 0, len(widths)+1)
	for _, width := range widths {
		count := min(width, len(runes))
		out = append(out, string(runes[:count]))
		runes = runes[count:]
	}
	return append(out, string(runes))
}

func textImportValue(field string, format TextColumnFormat) (Value, error) {
	if field == "" {
		return Value{}, nil
	}
	trimmed := strings.TrimSpace(field)
	switch format {
	case TextColumnGeneral, TextColumnNumber:
		if n, ok := numberValue(trimmed); ok && (format == TextColumnNumber || len(trimmed) < 2 || trimmed[0] != '0' || trimmed[1] < '0' || trimmed[1] > '9') {
			return n, nil
		}
		if format == TextColumnNumber && trimmed != "" {
			return Value{}, i18n.Error("sheet.m6.invalidTextNumber")
		}
	case TextColumnDate:
		if date, err := time.Parse(time.DateOnly, trimmed); err == nil && date.Year() >= 1900 {
			serial := date.Unix()/86400 + 25569
			if date.Year() == 1900 && date.Month() < time.March {
				serial--
			}
			return Value{Kind: Number, Num: float64(serial)}, nil
		}
		return Value{}, i18n.Error("sheet.m6.invalidTextDate")
	}
	return Value{Kind: String, Str: field}, nil
}
