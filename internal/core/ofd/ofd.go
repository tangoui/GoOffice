// Package ofd reads the GB/T 33190-2016 fixed-layout document container.
package ofd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"strconv"
	"strings"

	"onepage-office/internal/core/formatio"
	"onepage-office/internal/core/ooxml/xmlx"
	"onepage-office/internal/core/pdf/engine"
)

const Namespace = "http://www.ofdspec.org/2016"
const pointsPerMM = 72.0 / 25.4

var ErrReadOnly = errors.New("OFD 文件为只读")

type Document struct {
	archive    *formatio.Archive
	source     io.Closer
	pages      []page
	metadata   engine.Metadata
	signatures []Signature
}

type page struct {
	box                     box
	content, earlier, later []object
	annotations, seals      []object
	notes                   []engine.Annot
}

type box struct{ x, y, w, h float64 }

func (b box) valid() bool { return b.w > 0 && b.h > 0 }

type matrix [6]float64

var identity = matrix{1, 0, 0, 1, 0, 0}

func translation(x, y float64) matrix { return matrix{1, 0, 0, 1, x, y} }

func (a matrix) mul(b matrix) matrix {
	return matrix{
		a[0]*b[0] + a[2]*b[1], a[1]*b[0] + a[3]*b[1],
		a[0]*b[2] + a[2]*b[3], a[1]*b[2] + a[3]*b[3],
		a[0]*b[4] + a[2]*b[5] + a[4], a[1]*b[4] + a[3]*b[5] + a[5],
	}
}

func (a matrix) point(x, y float64) (float64, float64) {
	return a[0]*x + a[2]*y + a[4], a[1]*x + a[3]*y + a[5]
}

type resources struct {
	fonts  map[string]fontResource
	images map[string]string
	params map[string]*xmlx.Node
}

type parser struct {
	readStamps   bool
	doc          *Document
	ctx          context.Context
	left         int
	resourceSets []*resources
}

func Open(name string) (*Document, error) {
	return OpenContext(context.Background(), name)
}

func OpenContext(ctx context.Context, name string) (*Document, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		if err == nil {
			err = fmt.Errorf("文件不是普通 OFD 文档")
		}
		return nil, err
	}
	doc, err := read(ctx, f, info.Size(), true)
	if err != nil {
		f.Close()
		return nil, err
	}
	doc.source = f
	return doc, nil
}

func Read(data []byte) (*Document, error) {
	return read(context.Background(), bytes.NewReader(data), int64(len(data)), true)
}

func read(ctx context.Context, r io.ReaderAt, size int64, readStamps bool) (*Document, error) {
	container, err := formatio.OpenArchive(r, size)
	if err != nil {
		return nil, err
	}
	doc := &Document{archive: container}
	p := parser{doc: doc, ctx: ctx, left: 1_000_000, readStamps: readStamps}
	root, err := p.xml("OFD.xml")
	if err != nil {
		return nil, err
	}
	if !root.Is(Namespace, "OFD") {
		return nil, fmt.Errorf("无效的 OFD.xml 结构")
	}
	for _, body := range root.Elements(Namespace, "DocBody") {
		if err := p.readBody(body); err != nil {
			return nil, err
		}
	}
	if len(doc.pages) == 0 {
		return nil, fmt.Errorf("OFD 文档没有页面")
	}
	return doc, nil
}

func (p *parser) xml(name string) (*xmlx.Node, error) {
	data, err := p.doc.archive.Read(name)
	if err != nil {
		return nil, err
	}
	n, err := xmlx.ParseContext(p.ctx, data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return n, nil
}

func location(current, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.ContainsAny(ref, "\\:\x00") {
		return ""
	}
	var result string
	if strings.HasPrefix(ref, "/") {
		result = path.Clean(strings.TrimPrefix(ref, "/"))
	} else {
		result = path.Join(path.Dir(current), ref)
	}
	if !formatio.ValidMember(result) {
		return ""
	}
	return result
}

func elementText(n *xmlx.Node, name string) string {
	return strings.TrimSpace(n.Child(Namespace, name).Content())
}

func (p *parser) readBody(body *xmlx.Node) error {
	file := location("OFD.xml", elementText(body, "DocRoot"))
	n, err := p.xml(file)
	if err != nil {
		return err
	}
	if !n.Is(Namespace, "Document") {
		return fmt.Errorf("%s 不是 OFD 文档结构", file)
	}
	if len(p.doc.pages) == 0 {
		info := body.Child(Namespace, "DocInfo")
		p.doc.metadata.Title = elementText(info, "Title")
		p.doc.metadata.Author = elementText(info, "Author")
		p.doc.metadata.Subject = elementText(info, "Subject")
		p.doc.metadata.Producer = elementText(info, "Creator")
	}
	common := n.Child(Namespace, "CommonData")
	area := pageArea(common)
	files := make([]string, 0, 4)
	for _, k := range []string{"PublicRes", "DocumentRes"} {
		for _, resource := range common.Elements(Namespace, k) {
			files = append(files, location(file, resource.Content()))
		}
	}
	shared, err := p.readResources(files)
	if err != nil {
		return err
	}
	type template struct {
		objects []object
		front   bool
	}
	templates := map[string]template{}
	for _, t := range common.Elements(Namespace, "TemplatePage") {
		f := location(file, t.Get("", "BaseLoc"))
		root, err := p.xml(f)
		if err != nil {
			return err
		}
		if !root.Is(Namespace, "Page") && !root.Is(Namespace, "TemplatePage") {
			return fmt.Errorf("%s 不是 OFD 模板页", f)
		}
		p.resourceSets = []*resources{shared}
		if err := p.pageResources(f, root); err != nil {
			return err
		}
		templates[t.Get("", "ID")] = template{p.pageContent(root), t.Get("", "ZOrder") == "Foreground"}
	}
	ids := map[string]int{}
	for _, item := range n.Child(Namespace, "Pages").Elements(Namespace, "Page") {
		if len(p.doc.pages) >= 10_000 {
			return fmt.Errorf("OFD 页数超过限制")
		}
		f := location(file, item.Get("", "BaseLoc"))
		root, err := p.xml(f)
		if err != nil {
			return err
		}
		if !root.Is(Namespace, "Page") {
			return fmt.Errorf("%s 不是 OFD 页面", f)
		}
		b := pageArea(root)
		if !b.valid() {
			b = area
		}
		if !b.valid() || b.w > 3000 || b.h > 3000 {
			return fmt.Errorf("%s 的页面尺寸无效", f)
		}
		p.resourceSets = []*resources{shared}
		if err := p.pageResources(f, root); err != nil {
			return err
		}
		out := page{box: b, content: p.pageContent(root)}
		for _, t := range root.Elements(Namespace, "Template") {
			entry := templates[t.Get("", "TemplateID")]
			if t.Get("", "ZOrder") == "Foreground" || t.Get("", "ZOrder") == "" && entry.front {
				out.later = append(out.later, entry.objects...)
			} else {
				out.earlier = append(out.earlier, entry.objects...)
			}
		}
		id := item.Get("", "ID")
		if _, exists := ids[id]; exists || id == "" {
			return fmt.Errorf("无效或重复的 OFD 页面 ID %q", id)
		}
		ids[id] = len(p.doc.pages)
		p.doc.pages = append(p.doc.pages, out)
	}
	p.resourceSets = []*resources{shared}
	if f := location(file, elementText(n, "Annotations")); f != "" {
		if err := p.readAnnotations(f, ids); err != nil {
			return err
		}
	}
	if f := location("OFD.xml", elementText(body, "Signatures")); p.readStamps && f != "" {
		p.readSignatures(f, ids)
	}
	if p.left <= 0 {
		return fmt.Errorf("OFD 页面对象超过处理限制")
	}
	return p.ctx.Err()
}

func pageArea(n *xmlx.Node) box {
	area := n.Child(Namespace, "Area")
	if area == nil {
		area = n.Child(Namespace, "PageArea")
	}
	return parseBox(elementText(area, "PhysicalBox"))
}

func (p *parser) pageResources(file string, n *xmlx.Node) error {
	var files []string
	for _, res := range n.Elements(Namespace, "PageRes") {
		files = append(files, location(file, res.Content()))
	}
	if len(files) == 0 {
		return nil
	}
	r, err := p.readResources(files)
	if err == nil {
		p.resourceSets = append(p.resourceSets, r)
	}
	return err
}

func (p *parser) readResources(files []string) (*resources, error) {
	res := &resources{fonts: map[string]fontResource{}, images: map[string]string{}, params: map[string]*xmlx.Node{}}
	for _, f := range files {
		root, err := p.xml(f)
		if err != nil {
			return nil, err
		}
		base := f
		if loc := root.Get("", "BaseLoc"); loc != "" && loc != "." {
			base = location(f, loc) + "/_"
		}
		for _, n := range root.Child(Namespace, "Fonts").Elements(Namespace, "Font") {
			res.fonts[n.Get("", "ID")] = fontResource{
				family: n.Get("", "FamilyName"), name: n.Get("", "FontName"),
				file: location(base, elementText(n, "FontFile")),
			}
		}
		for _, n := range root.Child(Namespace, "MultiMedias").Elements(Namespace, "MultiMedia") {
			if media := location(base, elementText(n, "MediaFile")); media != "" {
				res.images[n.Get("", "ID")] = media
			}
		}
		for _, n := range root.Child(Namespace, "DrawParams").Elements(Namespace, "DrawParam") {
			res.params[n.Get("", "ID")] = n
		}
	}
	return res, nil
}

func (p *parser) font(id string) fontResource {
	for i := len(p.resourceSets) - 1; i >= 0; i-- {
		if font, exists := p.resourceSets[i].fonts[id]; exists {
			return font
		}
	}
	return fontResource{}
}

func (p *parser) image(id string) string {
	for i := len(p.resourceSets) - 1; i >= 0; i-- {
		if file := p.resourceSets[i].images[id]; file != "" {
			return file
		}
	}
	return ""
}

func (p *parser) drawParam(id string) *xmlx.Node {
	for i := len(p.resourceSets) - 1; i >= 0 && id != ""; i-- {
		if n := p.resourceSets[i].params[id]; n != nil {
			return n
		}
	}
	return nil
}

func parseNum(s string) float64 {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.Abs(n) > 100_000 {
		return 0
	}
	return n
}

func parseBox(s string) box {
	f := strings.Fields(s)
	if len(f) != 4 {
		return box{}
	}
	return box{parseNum(f[0]), parseNum(f[1]), parseNum(f[2]), parseNum(f[3])}
}

func parseMatrix(s string) matrix {
	f := strings.Fields(s)
	if len(f) != 6 {
		return identity
	}
	var out matrix
	for i := range out {
		out[i] = parseNum(f[i])
	}
	return out
}

func (d *Document) PageCount() int                { return len(d.pages) }
func (d *Document) PageRotation(int) int          { return 0 }
func (d *Document) Outline() []engine.OutlineItem { return nil }
func (d *Document) Metadata() engine.Metadata     { return d.metadata }

func (d *Document) PageSize(i int) (float64, float64) {
	if i < 0 || i >= len(d.pages) {
		return 0, 0
	}
	b := d.pages[i].box
	return b.w * pointsPerMM, b.h * pointsPerMM
}

func (d *Document) Annotations(ctx context.Context, i int) ([]engine.Annot, error) {
	if i < 0 || i >= len(d.pages) {
		return nil, engine.ErrPage
	}
	return append([]engine.Annot(nil), d.pages[i].notes...), ctx.Err()
}

func (d *Document) AddAnnot(context.Context, int, engine.Annot) (string, error) {
	return "", ErrReadOnly
}
func (d *Document) UpdateAnnot(context.Context, int, engine.Annot) error { return ErrReadOnly }
func (d *Document) DeleteAnnot(context.Context, int, string) error       { return ErrReadOnly }

func (d *Document) Close() error {
	if d.source == nil {
		return nil
	}
	err := d.source.Close()
	d.source = nil
	return err
}

var _ engine.Doc = (*Document)(nil)
