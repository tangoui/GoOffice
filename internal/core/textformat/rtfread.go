package textformat

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/korean"
	"onepage-office/internal/core/ooxml/docx"
)

type rtfToken struct {
	control  string
	num      int
	argument bool
	data     []byte
	group    []rtfToken
}

func lexRTF(data []byte) ([]rtfToken, error) {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if !bytes.HasPrefix(data, []byte("{\\rtf")) {
		return nil, fmt.Errorf("无效的 RTF 文件头")
	}
	var stack [][]rtfToken
	remaining := 400_000
	for i := 0; i < len(data); {
		if remaining <= 0 || len(stack) > 96 {
			return nil, fmt.Errorf("RTF 文档结构过于复杂")
		}
		remaining--
		switch data[i] {
		case '{':
			stack = append(stack, []rtfToken{})
			i++
			continue
		case '}':
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				if len(bytes.TrimSpace(data[i+1:])) != 0 {
					return nil, fmt.Errorf("RTF 根组之后存在多余内容")
				}
				return top, nil
			}
			stack[len(stack)-1] = append(stack[len(stack)-1], rtfToken{group: top})
			i++
			continue
		}
		var token rtfToken
		switch data[i] {
		case '\\':
			if i+1 >= len(data) {
				return nil, fmt.Errorf("截断的 RTF 控制符")
			}
			i++
			if !letter(data[i]) {
				symbol := data[i]
				i++
				switch symbol {
				case '\'':
					if i+2 > len(data) {
						return nil, fmt.Errorf("截断的 RTF 十六进制字符")
					}
					decoded := make([]byte, 1)
					if _, err := hex.Decode(decoded, data[i:i+2]); err != nil {
						return nil, err
					}
					token.data = decoded
					i += 2
				case '\\', '{', '}':
					token.data = []byte{symbol}
				case '\r', '\n':
					token.control = "par"
				default:
					token.control = string(symbol)
				}
				break
			}
			start := i
			for i < len(data) && letter(data[i]) {
				i++
			}
			token.control = string(data[start:i])
			start = i
			if i < len(data) && data[i] == '-' {
				i++
			}
			digits := i
			for i < len(data) && data[i] >= '0' && data[i] <= '9' {
				i++
			}
			if i > digits {
				value, err := strconv.ParseInt(string(data[start:i]), 10, 32)
				if err != nil {
					return nil, fmt.Errorf("RTF 控制数值超出范围")
				}
				token.num, token.argument = int(value), true
			} else {
				i = start
			}
			if i < len(data) && data[i] == ' ' {
				i++
			}
			if token.control == "bin" {
				if !token.argument || token.num < 0 || token.num > len(data)-i {
					return nil, fmt.Errorf("截断的 RTF 二进制数据")
				}
				token.data = data[i : i+token.num]
				i += token.num
			}
		case '\r', '\n', '\t':
			i++
			continue
		default:
			start := i
			for i < len(data) && !isRTFDelimiter(data[i]) {
				i++
			}
			token.data = data[start:i]
		}
		stack[len(stack)-1] = append(stack[len(stack)-1], token)
	}
	return nil, fmt.Errorf("RTF 组未闭合")
}

func letter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func isRTFDelimiter(b byte) bool {
	return b == '\\' || b == '{' || b == '}' || b == '\n' || b == '\r' || b == '\t'
}

type rtfFormat struct {
	run                    docx.RunProps
	para                   docx.ParaProps
	font, color, highlight int
	codepage, uc           int
}

type rtfReader struct {
	doc                *docx.Document
	fonts              map[int]string
	fontCodepages      map[int]int
	colors             []string
	defaultFont        int
	blocks, cellBlocks []docx.Block
	paragraph          *docx.Paragraph
	table              *docx.Table
	row                docx.Row
	grid               []int
	inTable            bool
	fallback           int
	surrogate          uint16
	raw                []byte
	pictureBytes       int
}

func ReadRTF(data []byte) (*docx.Document, error) {
	tokens, err := lexRTF(data)
	if err != nil {
		return nil, err
	}
	r := rtfReader{doc: docx.New(), fonts: map[int]string{}, fontCodepages: map[int]int{}, paragraph: &docx.Paragraph{}}
	for _, t := range tokens {
		if t.control == "deff" && t.argument {
			r.defaultFont = t.num
		}
		switch rtfDestination(t.group) {
		case "fonttbl":
			r.readFonts(t.group)
		case "colortbl":
			r.readColors(t.group)
		}
	}
	r.visit(tokens, rtfFormat{codepage: 1252, uc: 1, font: r.defaultFont})
	if len(r.paragraph.Inlines) != 0 {
		r.finishParagraph(false)
	}
	r.finishTable()
	r.doc.ReplaceBlocks(0, len(r.doc.Body), r.blocks)
	return r.doc, nil
}

func rtfDestination(group []rtfToken) string {
	if len(group) > 0 {
		if group[0].control == "*" && len(group) > 1 {
			return group[1].control
		}
		return group[0].control
	}
	return ""
}

func (r *rtfReader) readFonts(group []rtfToken) {
	id, cp := 0, 0
	var name strings.Builder
	for _, t := range group {
		if t.group != nil {
			r.readFonts(t.group)
			continue
		}
		switch t.control {
		case "f":
			id = t.num
		case "cpg":
			cp = t.num
		case "fcharset":
			cp = map[int]int{128: 932, 129: 949, 134: 936, 136: 950, 161: 1253, 162: 1254, 177: 1255, 178: 1256, 186: 1257, 204: 1251, 222: 874, 238: 1250}[t.num]
		}
		if t.control != "" || len(t.data) == 0 {
			continue
		}
		field, _, found := bytes.Cut(t.data, []byte{';'})
		name.Write(field)
		if found {
			fontCP := cp
			if fontCP == 0 {
				fontCP = 1252
			}
			r.fonts[id] = strings.TrimSpace(decodeRTFBytes([]byte(name.String()), fontCP))
			r.fontCodepages[id] = cp
			cp = 0
			name.Reset()
		}
	}
}

func (r *rtfReader) readColors(group []rtfToken) {
	var parts [3]int
	set := false
	for _, t := range group {
		for i, component := range []string{"red", "green", "blue"} {
			if t.control == component {
				parts[i], set = min(255, max(0, t.num)), true
			}
		}
		if t.control == "" {
			for _, b := range t.data {
				if b == ';' {
					value := ""
					if set {
						value = fmt.Sprintf("%02X%02X%02X", parts[0], parts[1], parts[2])
					}
					r.colors = append(r.colors, value)
					parts, set = [3]int{}, false
				}
			}
		}
	}
}

func decodeRTFBytes(data []byte, cp int) string {
	var code encoding.Encoding
	switch cp {
	case 65001:
		return strings.ToValidUTF8(string(data), "\ufffd")
	case 932:
		code = ShiftJIS.codec()
	case 936, 54936:
		code = GB18030.codec()
	case 950:
		code = Big5.codec()
	case 949:
		code = korean.EUCKR
	case 1250:
		code = charmap.Windows1250
	case 1251:
		code = charmap.Windows1251
	case 1253:
		code = charmap.Windows1253
	case 1254:
		code = charmap.Windows1254
	case 1255:
		code = charmap.Windows1255
	case 1256:
		code = charmap.Windows1256
	case 1257:
		code = charmap.Windows1257
	case 1258:
		code = charmap.Windows1258
	case 874:
		code = charmap.Windows874
	default:
		code = charmap.Windows1252
	}
	text, _ := code.NewDecoder().Bytes(data)
	return string(text)
}

func (r *rtfReader) props(f rtfFormat) docx.RunProps {
	p := f.run
	p.FontASCII = r.fonts[f.font]
	if f.color > 0 && f.color < len(r.colors) {
		p.Color = r.colors[f.color]
	}
	if f.highlight > 0 && f.highlight < len(r.colors) {
		p.Highlight = r.colors[f.highlight]
	}
	return p
}

func (r *rtfReader) text(s string, f rtfFormat) {
	if s != "" {
		r.paragraph.Props = f.para
		newRun(r.paragraph, s, r.props(f))
	}
}

func (r *rtfReader) flush(f rtfFormat) {
	if len(r.raw) == 0 {
		return
	}
	cp := f.codepage
	if v := r.fontCodepages[f.font]; v != 0 {
		cp = v
	}
	r.flushSurrogate(f)
	r.text(decodeRTFBytes(r.raw, cp), f)
	r.raw = r.raw[:0]
}

func (r *rtfReader) flushSurrogate(f rtfFormat) {
	if r.surrogate != 0 {
		r.text("\ufffd", f)
		r.surrogate = 0
	}
}

func (r *rtfReader) unicode(t rtfToken, f rtfFormat) {
	unit := uint16(t.num)
	switch {
	case unit >= 0xd800 && unit <= 0xdbff:
		r.flushSurrogate(f)
		r.surrogate = unit
	case unit >= 0xdc00 && unit <= 0xdfff && r.surrogate != 0:
		r.text(string(utf16.DecodeRune(rune(r.surrogate), rune(unit))), f)
		r.surrogate = 0
	default:
		r.flushSurrogate(f)
		r.text(string(rune(unit)), f)
	}
	r.fallback = f.uc
}

func (r *rtfReader) visit(tokens []rtfToken, f rtfFormat) {
	for _, t := range tokens {
		switch {
		case t.group != nil:
			r.flush(f)
			r.group(t.group, f)
		case t.control == "":
			n := min(len(t.data), r.fallback)
			r.fallback -= n
			r.raw = append(r.raw, t.data[n:]...)
		default:
			r.flush(f)
			if t.control != "u" {
				r.flushSurrogate(f)
			}
			r.control(t, &f)
		}
	}
	r.flush(f)
}

func (r *rtfReader) group(group []rtfToken, f rtfFormat) {
	switch rtfDestination(group) {
	case "pict":
		r.picture(group)
	case "fonttbl", "colortbl", "stylesheet", "info", "filetbl", "listtable", "listoverridetable",
		"header", "footer", "headerl", "headerr", "footerl", "footerr", "footnote", "annotation", "object", "objdata", "fldinst",
		"nonshppict", "themedata", "datastore", "xmlnstbl", "generator":
		return
	default:
		if len(group) != 0 && group[0].control == "*" {
			return
		}
		r.visit(group, f)
	}
}

func (r *rtfReader) control(t rtfToken, f *rtfFormat) {
	on := !t.argument || t.num != 0
	switch t.control {
	case "ansicpg":
		f.codepage = t.num
	case "uc":
		f.uc = min(max(t.num, 0), 32)
	case "u":
		r.unicode(t, *f)
	case "b":
		f.run.Bold, f.run.BoldOff = on, !on
	case "i":
		f.run.Italic, f.run.ItalicOff = on, !on
	case "strike":
		f.run.Strike = on
	case "ul":
		f.run.Underline = "single"
		if !on {
			f.run.Underline = "none"
		}
	case "ulnone":
		f.run.Underline = "none"
	case "super":
		f.run.VertAlign = "superscript"
	case "sub":
		f.run.VertAlign = "subscript"
	case "nosupersub":
		f.run.VertAlign = ""
	case "f":
		f.font = t.num
	case "fs":
		f.run.SizeHalfPt = min(max(1, t.num), 8192)
	case "cf":
		f.color = t.num
	case "highlight":
		f.highlight = t.num
	case "plain":
		f.run, f.font, f.color, f.highlight = docx.RunProps{}, r.defaultFont, 0, 0
	case "pard":
		f.para = docx.ParaProps{}
		if r.inTable && len(r.row.Cells) == 0 && len(r.cellBlocks) == 0 && len(r.paragraph.Inlines) == 0 && len(r.table.Rows) > 0 {
			r.finishTable()
		}
	case "ql":
		f.para.Align = "left"
	case "qr":
		f.para.Align = "right"
	case "qc":
		f.para.Align = "center"
	case "qj":
		f.para.Align = "both"
	case "li":
		f.para.IndentLeftTwips = t.num
	case "ri":
		f.para.IndentRightTwips = t.num
	case "fi":
		f.para.IndentFirstTwips = t.num
	case "sb":
		f.para.SpacingBeforeTwips = t.num
	case "sa":
		f.para.SpacingAfterTwips = t.num
	case "pagebb":
		f.para.PageBreakBefore = on
	case "par", "page":
		r.paragraph.Props = f.para
		r.finishParagraph(true)
		f.para.PageBreakBefore = t.control == "page"
	case "line":
		r.text("\n", *f)
	case "tab":
		r.text("\t", *f)
	case "~":
		r.text("\u00a0", *f)
	case "_":
		r.text("\u2011", *f)
	case "emdash":
		r.text("—", *f)
	case "endash":
		r.text("–", *f)
	case "bullet":
		r.text("•", *f)
	case "lquote":
		r.text("‘", *f)
	case "rquote":
		r.text("’", *f)
	case "ldblquote":
		r.text("“", *f)
	case "rdblquote":
		r.text("”", *f)
	case "trowd", "intbl":
		if !r.inTable {
			r.finishParagraph(false)
			r.inTable = true
			r.table = &docx.Table{}
		}
	case "cellx":
		if r.inTable {
			last := 0
			if len(r.grid) > 0 {
				last = r.grid[len(r.grid)-1]
			}
			if t.num > last && t.num <= 31680 {
				r.grid = append(r.grid, t.num)
			}
		}
	case "cell":
		if r.inTable {
			r.finishCell()
		}
	case "row":
		if r.inTable {
			r.finishRow()
		}
	}
}

func (r *rtfReader) finishParagraph(force bool) {
	if force || len(r.paragraph.Inlines) > 0 {
		if r.inTable {
			r.cellBlocks = append(r.cellBlocks, r.paragraph)
		} else {
			r.blocks = append(r.blocks, r.paragraph)
		}
	}
	r.paragraph = &docx.Paragraph{}
}

func (r *rtfReader) finishCell() {
	r.finishParagraph(len(r.cellBlocks) == 0)
	r.row.Cells = append(r.row.Cells, docx.TableCell{Blocks: r.cellBlocks, GridSpan: 1})
	r.cellBlocks = nil
}

func (r *rtfReader) finishRow() {
	if len(r.cellBlocks) > 0 || len(r.paragraph.Inlines) > 0 {
		r.finishCell()
	}
	if len(r.row.Cells) > 0 {
		r.table.Rows = append(r.table.Rows, r.row)
	}
	if len(r.grid) > len(r.table.Grid) {
		r.table.Grid = r.table.Grid[:0]
		before := 0
		for _, end := range r.grid {
			r.table.Grid = append(r.table.Grid, end-before)
			before = end
		}
	}
	r.row, r.grid = docx.Row{}, nil
}

func (r *rtfReader) finishTable() {
	if !r.inTable {
		return
	}
	r.finishRow()
	if len(r.table.Rows) > 0 {
		r.blocks = append(r.blocks, r.table)
	}
	r.table, r.inTable = nil, false
}

func (r *rtfReader) picture(group []rtfToken) {
	var data, encoded []byte
	var width, height int64
	for _, t := range group {
		switch t.control {
		case "picwgoal":
			width = int64(t.num) * 635
		case "pichgoal":
			height = int64(t.num) * 635
		case "bin":
			if len(t.data) > (16<<20)-len(data) {
				return
			}
			data = append(data, t.data...)
		case "":
			for _, b := range t.data {
				if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
					continue
				}
				if len(encoded) >= 32<<20 {
					return
				}
				encoded = append(encoded, b)
			}
		}
	}
	if len(data) == 0 && len(encoded) != 0 {
		data = make([]byte, hex.DecodedLen(len(encoded)))
		if _, err := hex.Decode(data, encoded); err != nil {
			return
		}
	}
	if len(data) > (64<<20)-r.pictureBytes {
		return
	}
	img := addImage(r.doc, data)
	if img.id == "" {
		return
	}
	r.pictureBytes += len(data)
	if width <= 0 {
		width = img.width
	}
	if height <= 0 {
		height = img.height
	}
	r.paragraph.Inlines = append(r.paragraph.Inlines, &docx.Image{RelID: img.id, WidthEMU: width, HeightEMU: height})
}
