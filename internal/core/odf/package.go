// Package odf converts packaged OpenDocument files to and from OnePage Office models.
package odf

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"onepage-office/internal/core/formatio"
	"onepage-office/internal/core/ooxml/xmlx"
)

const (
	office       = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	textNS       = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	tableNS      = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	draw         = "urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
	style        = "urn:oasis:names:tc:opendocument:xmlns:style:1.0"
	fo           = "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
	svg          = "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
	xlink        = "http://www.w3.org/1999/xlink"
	presentation = "urn:oasis:names:tc:opendocument:xmlns:presentation:1.0"
	formulaNS    = "urn:oasis:names:tc:opendocument:xmlns:of:1.2"
	manifest     = "urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"
)

const mediaPrefix = "application/vnd.oasis.opendocument."

type styleKey struct{ family, name string }

type archive struct {
	*formatio.Archive
	content, styles *xmlx.Node
	defs            map[styleKey]*xmlx.Node
	fonts           map[string]string
	wordImages      map[string]string
}

func readArchive(ctx context.Context, reader io.ReaderAt, size int64) (*archive, error) {
	pkg, err := formatio.OpenArchive(reader, size)
	if err != nil {
		return nil, err
	}
	a := &archive{Archive: pkg, defs: map[styleKey]*xmlx.Node{}, fonts: map[string]string{}}
	a.content, err = a.readXML(ctx, "content.xml")
	if err != nil {
		return nil, err
	}
	if !a.content.Is(office, "document-content") {
		return nil, fmt.Errorf("无效的 OpenDocument 正文")
	}
	if a.Has("styles.xml") {
		a.styles, err = a.readXML(ctx, "styles.xml")
		if err != nil {
			return nil, err
		}
	}
	for _, root := range []*xmlx.Node{a.styles, a.content} {
		for _, group := range []string{"styles", "automatic-styles"} {
			for _, n := range root.Child(office, group).Elements(style, "default-style") {
				a.defs[styleKey{n.Get(style, "family"), ""}] = n
			}
			for _, n := range root.Child(office, group).Elements(style, "style") {
				if name := n.Get(style, "name"); name != "" {
					a.defs[styleKey{n.Get(style, "family"), name}] = n
				}
			}
		}
		for _, n := range root.Child(office, "font-face-decls").Elements(style, "font-face") {
			a.fonts[n.Get(style, "name")] = strings.Trim(n.Get(svg, "font-family"), "'\"")
		}
	}
	return a, nil
}

func open[T any](ctx context.Context, name string, convert func(*archive) (T, error)) (T, error) {
	var out T
	err := formatio.ReadArchive(name, func(r io.ReaderAt, size int64) error {
		pkg, err := readArchive(ctx, r, size)
		if err != nil {
			return err
		}
		out, err = convert(pkg)
		return err
	})
	return out, err
}

func (a *archive) readXML(ctx context.Context, name string) (*xmlx.Node, error) {
	data, err := a.Read(name)
	if err != nil {
		return nil, err
	}
	n, err := xmlx.ParseContext(ctx, data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return n, nil
}

func (a *archive) body(kind string) *xmlx.Node {
	return a.content.Child(office, "body").Child(office, kind)
}

func (a *archive) properties(family, name, properties string, use func(*xmlx.Node)) {
	var chain []*xmlx.Node
	for len(chain) < 64 && name != "" {
		n := a.defs[styleKey{family, name}]
		if n == nil {
			break
		}
		chain = append(chain, n)
		parent := n.Get(style, "parent-style-name")
		if parent == name {
			break
		}
		name = parent
	}
	use(a.defs[styleKey{family, ""}].Child(style, properties))
	for i := len(chain) - 1; i >= 0; i-- {
		use(chain[i].Child(style, properties))
	}
}

func (a *archive) picture(href string) ([]byte, string, error) {
	name, err := url.PathUnescape(strings.TrimPrefix(href, "./"))
	if err != nil || !formatio.ValidMember(name) {
		return nil, "", fmt.Errorf("无效的内嵌图片路径")
	}
	data, err := a.Read(name)
	return data, strings.TrimPrefix(strings.ToLower(path.Ext(name)), "."), err
}

func length(s string) int64 {
	if len(s) < 3 {
		return 0
	}
	factor, ok := map[string]float64{"mm": 36000, "cm": 360000, "in": 914400, "pt": 12700, "pc": 152400, "px": 9525}[s[len(s)-2:]]
	if !ok {
		return 0
	}
	n, err := strconv.ParseFloat(s[:len(s)-2], 64)
	if err != nil || math.IsNaN(n) || math.Abs(n*factor) > 1e10 {
		return 0
	}
	return int64(math.Round(n * factor))
}

func emu(n int64) string       { return decimal(float64(n)/36000) + "mm" }
func pt(n float64) string      { return decimal(n) + "pt" }
func decimal(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func attr(name, value string) string {
	if value == "" {
		return ""
	}
	return " " + name + "=\"" + esc(value) + "\""
}

func documentRoot(local string) string {
	return "<office:" + local + ` xmlns:office="` + office + `" xmlns:text="` + textNS + `" xmlns:table="` + tableNS +
		`" xmlns:draw="` + draw + `" xmlns:style="` + style + `" xmlns:fo="` + fo + `" xmlns:svg="` + svg +
		`" xmlns:xlink="` + xlink + `" xmlns:presentation="` + presentation + `" xmlns:of="` + formulaNS + `" office:version="1.3">`
}

type output struct {
	auto, named, body strings.Builder
	pictures          map[string][]byte
}

func (o *output) picture(data []byte, ext string) string {
	if len(data) == 0 {
		return ""
	}
	if o.pictures == nil {
		o.pictures = map[string][]byte{}
	}
	name := fmt.Sprintf("Pictures/image%d.%s", len(o.pictures)+1, ext)
	o.pictures[name] = data
	return name
}

func (o *output) save(ctx context.Context, name, kind, master string) error {
	mime := mediaPrefix + kind
	content := documentRoot("document-content") + "<office:automatic-styles>" + o.auto.String() +
		"</office:automatic-styles><office:body><office:" + kind + ">" + o.body.String() +
		"</office:" + kind + "></office:body></office:document-content>"
	styles := documentRoot("document-styles") + "<office:styles>" + o.named.String() + "</office:styles>" + master + "</office:document-styles>"
	var members []string
	for name := range o.pictures {
		members = append(members, name)
	}
	sort.Strings(members)
	entry := func(name, media string) string {
		return "<manifest:file-entry" + attr("manifest:full-path", name) + " manifest:media-type=\"" + esc(media) + "\"/>"
	}
	var list strings.Builder
	list.WriteString(`<manifest:manifest xmlns:manifest="` + manifest + `" manifest:version="1.3">`)
	list.WriteString(entry("/", mime) + entry("content.xml", "text/xml") + entry("styles.xml", "text/xml"))
	for _, member := range members {
		list.WriteString(entry(member, imageMIME(path.Ext(member))))
	}
	list.WriteString("</manifest:manifest>")
	return formatio.Write(ctx, name, func(out io.Writer) error {
		z := zip.NewWriter(out)
		write := func(member string, method uint16, data []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			w, err := z.CreateHeader(&zip.FileHeader{Name: member, Method: method})
			if err != nil {
				return err
			}
			_, err = w.Write(data)
			return err
		}
		// ODF type detection reads the leading local header directly.
		// Write the stored MIME entry with the CRC and lengths in that header.
		entry, err := z.CreateRaw(&zip.FileHeader{
			Name: "mimetype", Method: zip.Store, CRC32: crc32.ChecksumIEEE([]byte(mime)),
			CompressedSize64: uint64(len(mime)), UncompressedSize64: uint64(len(mime)),
		})
		if err != nil {
			return err
		}
		if _, err := io.WriteString(entry, mime); err != nil {
			return err
		}
		for _, member := range []struct{ name, data string }{
			{"content.xml", content}, {"styles.xml", styles}, {"META-INF/manifest.xml", list.String()},
		} {
			if err := write(member.name, zip.Deflate, []byte(member.data)); err != nil {
				return err
			}
		}
		for _, member := range members {
			if err := write(member, zip.Deflate, o.pictures[member]); err != nil {
				return err
			}
		}
		return z.Close()
	})
}

func imageMIME(ext string) string {
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".svg":
		return "image/svg+xml"
	case ".tif", ".tiff":
		return "image/tiff"
	}
	return "image/" + strings.TrimPrefix(ext, ".")
}

func imageExt(data []byte) string {
	switch {
	case strings.HasPrefix(string(data[:min(len(data), 8)]), "\x89PNG"):
		return "png"
	case len(data) >= 3 && data[0] == 255 && data[1] == 216 && data[2] == 255:
		return "jpg"
	case len(data) >= 4 && string(data[:4]) == "GIF8":
		return "gif"
	case len(data) >= 12 && string(data[8:12]) == "WEBP":
		return "webp"
	case len(data) >= 2 && string(data[:2]) == "BM":
		return "bmp"
	case len(data) >= 4 && (string(data[:4]) == "II*\x00" || string(data[:4]) == "MM\x00*"):
		return "tiff"
	case strings.Contains(string(data[:min(len(data), 512)]), "<svg"):
		return "svg"
	}
	return "bin"
}
