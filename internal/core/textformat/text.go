// Package textformat imports and exports text documents using the editable
// Word model. HTML reads only inline assets and files beside the source.
package textformat

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	unicodeencoding "golang.org/x/text/encoding/unicode"
	"onepage-office/internal/core/formatio"
	"onepage-office/internal/core/ooxml/docx"
)

type Format uint8

const (
	Unknown Format = iota
	RTF
	TXT
	HTML
)

type Encoding string

const (
	UTF8     Encoding = "UTF-8"
	UTF16LE  Encoding = "UTF-16 LE"
	UTF16BE  Encoding = "UTF-16 BE"
	GB18030  Encoding = "GB18030"
	Big5     Encoding = "Big5"
	ShiftJIS Encoding = "Shift_JIS"
)

func (e Encoding) codec() encoding.Encoding {
	switch e {
	case UTF16LE:
		return unicodeencoding.UTF16(unicodeencoding.LittleEndian, unicodeencoding.UseBOM)
	case UTF16BE:
		return unicodeencoding.UTF16(unicodeencoding.BigEndian, unicodeencoding.UseBOM)
	case GB18030:
		return simplifiedchinese.GB18030
	case Big5:
		return traditionalchinese.Big5
	case ShiftJIS:
		return japanese.ShiftJIS
	}
	return nil
}

// Sniff gives a recognized signature priority over the filename extension.
func Sniff(name string, data []byte) Format {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if bytes.HasPrefix(data, []byte("{\\rtf")) {
		return RTF
	}
	if bom := textBOM(data); bom == UTF16LE || bom == UTF16BE {
		// UTF-16 markup is sometimes exported with a .doc extension, too.
		n := min(len(data), 8192) &^ 1
		if decoded, err := bom.codec().NewDecoder().Bytes(data[:n]); err == nil {
			data = bytes.TrimSpace(decoded)
		}
	}
	if len(data) > 0 && data[0] == '<' {
		z := html.NewTokenizer(bytes.NewReader(data))
		for range 32 {
			switch z.Next() {
			case html.CommentToken:
				continue
			case html.DoctypeToken:
				if strings.HasPrefix(strings.ToLower(string(z.Text())), "html") {
					return HTML
				}
			case html.StartTagToken, html.SelfClosingTagToken:
				name, _ := z.TagName()
				switch string(name) {
				case "html", "head", "body", "meta", "title", "p", "div", "table",
					"h1", "h2", "h3", "h4", "h5", "h6", "ol", "ul", "pre", "span":
					return HTML
				}
			case html.TextToken:
				if len(bytes.TrimSpace(z.Text())) == 0 {
					continue
				}
			}
			break
		}
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".rtf":
		return RTF
	case ".txt":
		return TXT
	case ".doc":
		// A .doc suffix is also used for text exports. Require printable
		// Unicode before claiming it, leaving binary Word to its own reader.
		if len(data) > 0 && utf8.Valid(data) && !bytes.HasPrefix(data, []byte("%PDF-")) {
			if _, _, err := usableText(string(data), UTF8); err == nil {
				return TXT
			}
		}
	case ".html", ".htm":
		return HTML
	}
	return Unknown
}

func Open(path string) (*docx.Document, Format, Encoding, error) {
	return OpenAs(path, Unknown)
}

// OpenAs decodes a text document using the format identified by its caller.
// Unknown uses the adapter's normal content and extension detection.
func OpenAs(path string, format Format) (*docx.Document, Format, Encoding, error) {
	data, err := formatio.ReadFile(path)
	if err != nil {
		return nil, Unknown, "", err
	}
	if format == Unknown {
		format = Sniff(path, data)
	}
	switch format {
	case RTF:
		doc, err := ReadRTF(data)
		return doc, format, "", err
	case HTML:
		doc, err := ReadHTML(data, filepath.Dir(path))
		return doc, format, "", err
	case TXT:
		doc, enc, err := ReadText(data)
		return doc, format, enc, err
	}
	return nil, format, "", fmt.Errorf("暂不支持此文字格式")
}

func Save(ctx context.Context, path string, doc *docx.Document, enc Encoding) error {
	var data []byte
	var err error
	switch strings.ToLower(filepath.Ext(path)) {
	case ".rtf":
		data = EncodeRTF(doc)
	case ".html", ".htm":
		data = EncodeHTML(doc)
	case ".txt":
		data, err = EncodeText(doc, enc)
	default:
		return fmt.Errorf("请选择 RTF、TXT 或 HTML 格式")
	}
	if err != nil {
		return err
	}
	return formatio.Write(ctx, path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

func textBOM(data []byte) Encoding {
	switch {
	case bytes.HasPrefix(data, []byte("\xef\xbb\xbf")):
		return UTF8
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		return UTF16LE
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		return UTF16BE
	}
	return ""
}

func ReadText(data []byte) (*docx.Document, Encoding, error) {
	text, enc, err := decodeText(data)
	if err != nil {
		return nil, enc, err
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if strings.Count(text, "\n") > 1_000_000 {
		return nil, enc, fmt.Errorf("文本行数超过限制")
	}
	lines := strings.Split(text, "\n")
	blocks := make([]docx.Block, 0, len(lines))
	for _, line := range lines {
		blocks = append(blocks, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: line}}})
	}
	doc := docx.New()
	doc.ReplaceBlocks(0, len(doc.Body), blocks)
	return doc, enc, nil
}

func decodeText(data []byte) (string, Encoding, error) {
	enc := textBOM(data)
	switch {
	case enc == UTF8:
		if data = data[3:]; !utf8.Valid(data) {
			return "", enc, fmt.Errorf("UTF-8 文本含无效字节")
		}
		return usableText(string(data), enc)
	case enc != "":
		if len(data)%2 != 0 {
			return "", enc, fmt.Errorf("UTF-16 文本字节数无效")
		}
		out, err := enc.codec().NewDecoder().Bytes(data)
		if err != nil {
			return "", enc, err
		}
		return usableText(string(out), enc)
	case utf8.Valid(data):
		return usableText(string(data), UTF8)
	}

	best, score := Encoding(""), -1
	sample := data[:min(len(data), 32768)]
	for _, candidate := range []Encoding{GB18030, Big5, ShiftJIS} {
		decoded, err := candidate.codec().NewDecoder().Bytes(sample)
		if err != nil {
			continue
		}
		value := legacyScore(string(decoded), candidate)
		if value > score {
			best, score = candidate, value
		}
	}
	if best != "" {
		if out, err := best.codec().NewDecoder().Bytes(data); err == nil && !bytes.Contains(out, []byte("\ufffd")) {
			return usableText(string(out), best)
		}
		for _, candidate := range []Encoding{GB18030, Big5, ShiftJIS} {
			if candidate == best {
				continue
			}
			if out, err := candidate.codec().NewDecoder().Bytes(data); err == nil && !bytes.Contains(out, []byte("\ufffd")) {
				return usableText(string(out), candidate)
			}
		}
	}
	return "", "", fmt.Errorf("无法识别文本编码")
}

func usableText(text string, enc Encoding) (string, Encoding, error) {
	for _, r := range text {
		if unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t' && r != '\f' {
			return "", enc, fmt.Errorf("文件含二进制数据，无法按文本打开")
		}
	}
	return text, enc, nil
}

func legacyScore(s string, enc Encoding) int {
	const common = "的一是在不了有和人這这中大為为上個个國国我以要他時时來来到說说們们生用地於于出就分對对成會会可主發发年動动同工也能下過过子產产種种面而方後后多定行學学法所民得經经十三之進进著等部度家電电力里如水化高自二理起小物現现实經经些情兩两把性明看問问题業业系相長长事文與与體体辦办臺台灣湾銀银區区網网發发處处開开關关氣气記记報报條条畫画當当頁页計计點点區区漢汉寫写讀读親亲歡欢總总間间標标資资讯數数据據机機別别頭头聲声實实識识務务識识件新代關室公票今很天好語语日東京"
	var score int
	for _, r := range s {
		switch {
		case r == utf8.RuneError:
			score -= 24
		case r < utf8.RuneSelf:
		case strings.ContainsRune("，。！？；：、（）《》「」『』", r):
			score += 4
		case enc == ShiftJIS && unicode.In(r, unicode.Hiragana, unicode.Katakana) && r < 0xff00:
			score += 5
		case unicode.Is(unicode.Han, r):
			score++
			if strings.ContainsRune(common, r) {
				score += 3
			}
		default:
			score -= 3
		}
	}
	if score < 0 {
		return -1
	}
	return score
}

func EncodeText(doc *docx.Document, enc Encoding) ([]byte, error) {
	var lines []string
	collectText(doc.Body, &lines)
	data := []byte(strings.Join(lines, "\r\n"))
	if enc == "" || enc == UTF8 {
		return data, nil
	}
	codec := enc.codec()
	if codec == nil {
		return nil, fmt.Errorf("不支持的文本编码 %q", enc)
	}
	out, err := codec.NewEncoder().Bytes(data)
	if err != nil {
		return nil, fmt.Errorf("%s 无法保存文档中的部分字符：%w", enc, err)
	}
	return out, nil
}

func collectText(blocks []docx.Block, lines *[]string) {
	for _, block := range blocks {
		switch b := block.(type) {
		case *docx.Paragraph:
			*lines = append(*lines, b.Text())
		case *docx.Table:
			for _, row := range b.Rows {
				cells := make([]string, 0, len(row.Cells))
				for _, cell := range row.Cells {
					var inner []string
					collectText(cell.Blocks, &inner)
					cells = append(cells, strings.Join(inner, " "))
				}
				*lines = append(*lines, strings.Join(cells, "\t"))
			}
		case *docx.SDT:
			collectText(b.Blocks, lines)
		}
	}
}
