package textformat

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"onepage-office/internal/core/formatio"
	"onepage-office/internal/core/ooxml/docx"
)

func ReadHTML(data []byte, directory string) (*docx.Document, error) {
	if enc, _, certain := charset.DetermineEncoding(data, ""); certain {
		var err error
		data, err = enc.NewDecoder().Bytes(data)
		if err != nil {
			return nil, err
		}
	} else if !utf8.Valid(data) {
		text, _, err := decodeText(data)
		if err != nil {
			return nil, err
		}
		data = []byte(text)
	}
	root, err := html.Parse(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	if err != nil {
		return nil, err
	}
	reader := htmlReader{doc: docx.New(), directory: directory, pictures: map[string]inlineImage{}, budget: 500_000}
	nodes := reader.blocks(root, 0)
	if reader.budget <= 0 {
		return nil, fmt.Errorf("HTML 文档结构过于复杂")
	}
	reader.doc.ReplaceBlocks(0, len(reader.doc.Body), nodes)
	return reader.doc, nil
}

type htmlReader struct {
	doc                *docx.Document
	directory          string
	pictures           map[string]inlineImage
	imageBytes, budget int
}

type inlineImage struct {
	id            string
	width, height int64
}

func htmlAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key && a.Namespace == "" {
			return a.Val
		}
	}
	return ""
}

func htmlOmit(n *html.Node) bool {
	switch n.Data {
	case "head", "script", "style", "template", "iframe", "noscript", "object", "svg", "math":
		return n.Type == html.ElementNode
	default:
		return n.Type == html.CommentNode || n.Type == html.DoctypeNode
	}
}

func htmlBlock(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	switch n.Data {
	case "p", "div", "section", "article", "main", "header", "footer", "address", "aside", "figure", "figcaption",
		"blockquote", "pre", "h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "li", "dl", "dt", "dd", "table":
		return true
	}
	return false
}

func (r *htmlReader) enter(depth int) bool {
	r.budget--
	if depth > 96 {
		r.budget = 0
	}
	return r.budget > 0
}

func (r *htmlReader) blocks(root *html.Node, depth int) []docx.Block {
	if !r.enter(depth) {
		return nil
	}
	para := r.newParagraph(root)
	base := applyHTMLStyle(root, docx.RunProps{})
	var out []docx.Block
	flush := func(force bool) {
		if len(para.Inlines) != 0 || force {
			if !preserveHTMLSpace(root) {
				trimHTMLRight(para)
			}
			out = append(out, para)
		}
		para = r.newParagraph(root)
	}
	for child := root.FirstChild; child != nil && r.budget > 0; child = child.NextSibling {
		if htmlOmit(child) {
			continue
		}
		switch {
		case child.Type == html.ElementNode && child.Data == "table":
			flush(false)
			out = append(out, r.table(child, depth+1))
		case htmlBlock(child), child.Type == html.ElementNode && (child.Data == "html" || child.Data == "body"):
			flush(false)
			out = append(out, r.blocks(child, depth+1)...)
		default:
			r.inlines(child, para, base, preserveHTMLSpace(root), depth+1)
		}
	}
	flush(htmlBlock(root) && len(out) == 0 && root.Data != "table")
	return out
}

func (r *htmlReader) newParagraph(n *html.Node) *docx.Paragraph {
	p := &docx.Paragraph{}
	if n.Type == html.ElementNode && len(n.Data) == 2 && n.Data[0] == 'h' && n.Data[1] >= '1' && n.Data[1] <= '6' {
		p.Props.OutlineSet, p.Props.OutlineLevel = true, int(n.Data[1]-'1')
	}
	align := htmlAttr(n, "align")
	if v := css(n)["text-align"]; v != "" {
		align = v
	}
	if align == "justify" {
		align = "both"
	}
	switch align {
	case "left", "center", "right", "both":
		p.Props.Align = docx.Align(align)
	}
	return p
}

func (r *htmlReader) table(n *html.Node, depth int) *docx.Table {
	out := &docx.Table{}
	var visit func(*html.Node, int)
	visit = func(parent *html.Node, depth int) {
		if !r.enter(depth) {
			return
		}
		for c := parent.FirstChild; c != nil && r.budget > 0; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			switch c.Data {
			case "thead", "tbody", "tfoot":
				visit(c, depth+1)
			case "tr":
				row := docx.Row{Header: parent.Data == "thead"}
				for field := c.FirstChild; field != nil && r.budget > 0; field = field.NextSibling {
					if field.Type != html.ElementNode || (field.Data != "td" && field.Data != "th") {
						continue
					}
					span, _ := strconv.Atoi(htmlAttr(field, "colspan"))
					cell := docx.TableCell{GridSpan: min(max(span, 1), 1024), Blocks: r.blocks(field, depth+1)}
					if len(cell.Blocks) == 0 {
						cell.Blocks = []docx.Block{&docx.Paragraph{}}
					}
					row.Cells = append(row.Cells, cell)
				}
				if len(row.Cells) != 0 {
					out.Rows = append(out.Rows, row)
				}
			}
		}
	}
	visit(n, depth)
	return out
}

func (r *htmlReader) inlines(n *html.Node, p *docx.Paragraph, props docx.RunProps, pre bool, depth int) {
	if !r.enter(depth) || htmlOmit(n) {
		return
	}
	if n.Type == html.TextNode {
		s := n.Data
		if !pre {
			s = collapseHTML(s)
			if len(p.Inlines) == 0 {
				s = strings.TrimLeft(s, " ")
			} else if previous, ok := p.Inlines[len(p.Inlines)-1].(*docx.Run); ok && strings.HasSuffix(previous.Text, " ") {
				s = strings.TrimLeft(s, " ")
			}
		}
		newRun(p, s, props)
		return
	}
	props = applyHTMLStyle(n, props)
	pre = pre || preserveHTMLSpace(n)
	switch n.Data {
	case "br":
		if !pre {
			trimHTMLRight(p)
		}
		newRun(p, "\n", props)
	case "img":
		src := htmlAttr(n, "src")
		if len(src) > formatio.MaxPart {
			return
		}
		img, seen := r.pictures[src]
		if !seen {
			data := readHTMLImage(src, r.directory)
			if len(data) <= (64<<20)-r.imageBytes {
				img = addImage(r.doc, data)
			}
			if img.id != "" {
				r.imageBytes += len(data)
			}
			r.pictures[src] = img
		}
		if img.id == "" {
			return
		}
		width, height := img.width, img.height
		if value := htmlLength(htmlAttr(n, "width"), 9525); value > 0 {
			width = value
		}
		if value := htmlLength(htmlAttr(n, "height"), 9525); value > 0 {
			height = value
		}
		p.Inlines = append(p.Inlines, &docx.Image{RelID: img.id, WidthEMU: width, HeightEMU: height})
	default:
		for c := n.FirstChild; c != nil && r.budget > 0; c = c.NextSibling {
			r.inlines(c, p, props, pre, depth+1)
		}
	}
}

func preserveHTMLSpace(n *html.Node) bool {
	v := css(n)["white-space"]
	return n.Data == "pre" || v == "pre" || v == "pre-wrap" || v == "break-spaces"
}

func css(n *html.Node) map[string]string {
	values := map[string]string{}
	for _, field := range strings.Split(htmlAttr(n, "style"), ";") {
		if key, value, ok := strings.Cut(field, ":"); ok {
			values[strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(value)
		}
	}
	return values
}

func applyHTMLStyle(n *html.Node, p docx.RunProps) docx.RunProps {
	switch n.Data {
	case "strong", "b", "th", "h1", "h2", "h3", "h4", "h5", "h6":
		p.Bold = true
	case "em", "i":
		p.Italic = true
	case "u", "a":
		p.Underline = "single"
	case "s", "strike", "del":
		p.Strike = true
	case "sup":
		p.VertAlign = "superscript"
	case "sub":
		p.VertAlign = "subscript"
	case "code", "pre":
		p.FontASCII = "monospace"
	case "font":
		p.FontASCII = htmlAttr(n, "face")
		p.Color = htmlColor(htmlAttr(n, "color"))
	}
	style := css(n)
	if font := strings.Trim(strings.TrimSpace(strings.SplitN(style["font-family"], ",", 2)[0]), "'\""); font != "" {
		p.FontASCII = font
	}
	if size := htmlLength(style["font-size"], 0); size > 0 {
		p.SizeHalfPt = int((size + 3175) / 6350)
	}
	if v := strings.ToLower(style["font-weight"]); v != "" {
		weight, _ := strconv.Atoi(v)
		p.Bold, p.BoldOff = v == "bold" || v == "bolder" || weight >= 600, v == "normal" || weight == 400
	}
	if v := strings.ToLower(style["font-style"]); v != "" {
		p.Italic, p.ItalicOff = v == "italic" || v == "oblique", v == "normal"
	}
	if v := style["text-decoration"]; v != "" {
		if strings.Contains(v, "underline") {
			p.Underline = "single"
		}
		p.Strike = strings.Contains(v, "line-through")
	}
	if v := htmlColor(style["color"]); v != "" {
		p.Color = v
	}
	if v := htmlColor(style["background-color"]); v != "" {
		p.Highlight = v
	}
	return p
}

func htmlColor(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if !strings.HasPrefix(s, "#") {
		return map[string]string{"black": "000000", "white": "FFFFFF", "red": "FF0000", "blue": "0000FF", "green": "008000", "gray": "808080", "yellow": "FFFF00"}[s]
	}
	s = s[1:]
	if _, err := strconv.ParseUint(s, 16, 24); err != nil {
		return ""
	}
	if len(s) == 3 {
		s = strings.Repeat(s[:1], 2) + strings.Repeat(s[1:2], 2) + strings.Repeat(s[2:], 2)
	}
	if len(s) == 6 {
		return strings.ToUpper(s)
	}
	return ""
}

func htmlLength(s string, factor float64) int64 {
	switch {
	case strings.HasSuffix(s, "pt"):
		factor, s = 12700, s[:len(s)-2]
	case strings.HasSuffix(s, "px"):
		factor, s = 9525, s[:len(s)-2]
	}
	value, err := strconv.ParseFloat(s, 64)
	if err != nil || !(value > 0 && value <= 100_000) {
		return 0
	}
	return int64(value * factor)
}

func trimHTMLRight(p *docx.Paragraph) {
	if n := len(p.Inlines); n > 0 {
		if last, ok := p.Inlines[n-1].(*docx.Run); ok {
			last.Text = strings.TrimRight(last.Text, " ")
			if last.Text == "" {
				p.Inlines = p.Inlines[:n-1]
			}
		}
	}
}

func collapseHTML(s string) string {
	var out strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\r' || r == '\n' || r == '\t' || r == '\f' {
			if !space {
				out.WriteByte(' ')
			}
			space = true
		} else {
			out.WriteRune(r)
			space = false
		}
	}
	return out.String()
}

func newRun(p *docx.Paragraph, text string, props docx.RunProps) {
	if text == "" {
		return
	}
	if n := len(p.Inlines); n != 0 {
		if before, ok := p.Inlines[n-1].(*docx.Run); ok && before.Props == props && len(before.Text) < 4096 {
			before.Text += text
			return
		}
	}
	p.Inlines = append(p.Inlines, &docx.Run{Text: text, Props: props})
}

func readHTMLImage(s, dir string) []byte {
	if strings.HasPrefix(s, "data:") {
		h, b64, ok := strings.Cut(s[5:], ",")
		if !ok || !strings.HasSuffix(h, ";base64") || !strings.HasPrefix(h, "image/") || len(b64) > 24<<20 {
			return nil
		}
		data, _ := base64.StdEncoding.DecodeString(b64)
		return data
	}
	if dir == "" {
		return nil
	}
	ref, err := url.Parse(s)
	if err != nil || ref.IsAbs() || ref.Host != "" || ref.Path == "" {
		return nil
	}
	name := filepath.FromSlash(ref.Path)
	if filepath.IsAbs(name) {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return nil
	}
	data, _ := root.ReadFile(name)
	return data
}

func addImage(doc *docx.Document, data []byte) inlineImage {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 32_768 || config.Height > 32_768 || int64(config.Width)*int64(config.Height) > 24_000_000 {
		return inlineImage{}
	}
	id := doc.AddImage(data, format)
	return inlineImage{id, int64(config.Width) * 9525, int64(config.Height) * 9525}
}

func EncodeHTML(doc *docx.Document) []byte {
	var out strings.Builder
	out.WriteString(`<!doctype html><html><head><meta charset="utf-8"><style>body{font-family:sans-serif}p{white-space:pre-wrap}table{border-collapse:collapse}td{border:1px solid #ccc;padding:.25em}</style></head><body>`)
	writeHTMLBlocks(&out, doc, doc.Body)
	out.WriteString("</body></html>\n")
	return []byte(out.String())
}

func writeHTMLBlocks(out *strings.Builder, doc *docx.Document, blocks []docx.Block) {
	for _, block := range blocks {
		switch b := block.(type) {
		case *docx.Paragraph:
			tag := "p"
			if b.Props.OutlineSet {
				tag = "h" + strconv.Itoa(min(6, max(1, b.Props.OutlineLevel+1)))
			}
			align := string(b.Props.Align)
			if align == "both" {
				align = "justify"
			}
			fmt.Fprintf(out, "<%s", tag)
			out.WriteString(` style="white-space:pre-wrap`)
			if align != "" {
				fmt.Fprintf(out, ";text-align:%s", html.EscapeString(align))
			}
			out.WriteByte('"')
			out.WriteByte('>')
			writeHTMLInlines(out, doc, b.Inlines)
			fmt.Fprintf(out, "</%s>\n", tag)
		case *docx.Table:
			out.WriteString("<table>")
			for _, row := range b.Rows {
				out.WriteString("<tr>")
				for _, cell := range row.Cells {
					fmt.Fprintf(out, `<td colspan="%d">`, max(1, cell.GridSpan))
					writeHTMLBlocks(out, doc, cell.Blocks)
					out.WriteString("</td>")
				}
				out.WriteString("</tr>")
			}
			out.WriteString("</table>\n")
		case *docx.SDT:
			writeHTMLBlocks(out, doc, b.Blocks)
		}
	}
}

func writeHTMLInlines(out *strings.Builder, doc *docx.Document, items []docx.Inline) {
	for _, item := range items {
		switch v := item.(type) {
		case *docx.Run:
			text := strings.ReplaceAll(html.EscapeString(v.VisibleText()), "\n", "<br>")
			var css []string
			p := v.Props
			if p.Bold {
				css = append(css, "font-weight:bold")
			}
			if p.Italic {
				css = append(css, "font-style:italic")
			}
			var decoration []string
			if p.Underline != "" && p.Underline != "none" {
				decoration = append(decoration, "underline")
			}
			if p.Strike {
				decoration = append(decoration, "line-through")
			}
			if len(decoration) != 0 {
				css = append(css, "text-decoration:"+strings.Join(decoration, " "))
			}
			if p.SizeHalfPt > 0 {
				css = append(css, fmt.Sprintf("font-size:%gpt", float64(p.SizeHalfPt)/2))
			}
			if p.FontASCII != "" {
				font := strings.Map(func(r rune) rune {
					if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' {
						return r
					}
					return -1
				}, p.FontASCII)
				css = append(css, "font-family:'"+font+"'")
			}
			if c := htmlColor("#" + p.Color); c != "" {
				css = append(css, "color:#"+c)
			}
			if c := htmlColor("#" + p.Highlight); c != "" {
				css = append(css, "background-color:#"+c)
			}
			if len(css) > 0 {
				fmt.Fprintf(out, `<span style="%s">%s</span>`, html.EscapeString(strings.Join(css, ";")), text)
			} else {
				out.WriteString(text)
			}
		case *docx.Image:
			data := doc.ImageData(v)
			if _, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
				media := mime.TypeByExtension("." + format)
				if media != "" {
					fmt.Fprintf(out, `<img src="data:%s;base64,%s" width="%d" height="%d" alt="">`, media,
						base64.StdEncoding.EncodeToString(data), max(1, v.WidthEMU/9525), max(1, v.HeightEMU/9525))
				}
			}
		case *docx.Hyperlink:
			writeHTMLInlines(out, doc, v.Inlines)
		case *docx.Ins:
			writeHTMLInlines(out, doc, v.Inlines)
		case *docx.Field:
			writeHTMLInlines(out, doc, v.Inlines)
		}
	}
}
