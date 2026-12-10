package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"io"
	"math"
	"slices"
	"time"

	"onepage-office/internal/core/pdf/atomicfile"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

var (
	ErrAnnot      = errors.New("pdf: annotation not found")
	annotSubtypes = map[string]string{
		"highlight": "Highlight", "underline": "Underline", "strike": "StrikeOut",
		"note": "Text", "ink": "Ink", "rect": "Square", "ellipse": "Circle",
		"line": "Line", "arrow": "Line", "text": "FreeText", "link": "Link", "image": "Stamp", "stamp": "Stamp",
	}
)

func (g pageGeometry) toPDF(p Point) Point {
	switch g.rotation {
	case 90:
		return Point{g.left + p.Y, g.bottom + p.X}
	case 180:
		return Point{g.right - p.X, g.bottom + p.Y}
	case 270:
		return Point{g.right - p.Y, g.top - p.X}
	default:
		return Point{g.left + p.X, g.top - p.Y}
	}
}

type annotPage struct {
	doc  *model.Context
	page types.Dict
	ref  types.IndirectRef
	list types.Array
	g    pageGeometry
}

func (d *pdfDoc) annotPage(ctx context.Context, page int) (*annotPage, error) {
	g, err := d.geometry(page)
	if err != nil {
		return nil, err
	}
	conf := model.NewStatelessConfiguration()
	conf.UserPW, conf.OwnerPW = d.password, d.password
	pdf, err := api.ReadContext(ctx, bytes.NewReader(d.source), conf)
	if err != nil {
		return nil, err
	}
	pdf.PageCount = d.count
	dict, ref, _, err := pdf.PageDict(ctx, page+1, false)
	if err != nil {
		return nil, err
	}
	list, err := pdf.DereferenceArray(dict["Annots"])
	if err != nil {
		return nil, err
	}
	return &annotPage{pdf, dict, *ref, list, g}, nil
}

func (d *pdfDoc) Annotations(ctx context.Context, i int) ([]Annot, error) {
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	// Avoid parsing the PDF object table on pages with no annotations.
	if err := d.validatePage(i); err != nil {
		return nil, err
	}
	count, err := d.worker.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: d.page(i)})
	if err != nil || count.Count == 0 {
		return nil, err
	}
	p, err := d.annotPage(ctx, i)
	if err != nil {
		return nil, err
	}
	var out []Annot
	parents := make(map[types.IndirectRef]int)
	replies := make(map[types.IndirectRef][]AnnotReply)
	states := make(map[types.IndirectRef]string)
	explicitStates := make(map[types.IndirectRef]bool)
	for index := range p.list {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		dict, id, err := p.entry(index)
		if err != nil {
			return nil, err
		}
		if parent, ok := dict["IRT"].(types.IndirectRef); ok {
			state := p.text(dict["State"])
			if state != "" && p.text(dict["StateModel"]) == "Review" {
				states[parent] = state
			}
			if value := p.text(dict["Contents"]); value != "" || state == "" {
				replies[parent] = append(replies[parent], AnnotReply{
					ID: id, Author: p.text(dict["T"]), Text: value,
					Modified: parsePDFDate(p.text(dict["M"])),
				})
			}
			continue
		}
		if a, ok := p.read(dict, id); ok {
			if ref, ok := p.list[index].(types.IndirectRef); ok {
				parents[ref] = len(out)
				explicitStates[ref] = p.text(dict["StateModel"]) == "Review"
			}
			out = append(out, a)
		}
	}
	for ref, i := range parents {
		out[i].Replies = replies[ref]
		out[i].ReplyCount = len(replies[ref])
		if state, ok := states[ref]; ok && !explicitStates[ref] {
			out[i].Resolved = state == "Completed"
		}
	}
	return out, nil
}

func (p *annotPage) entry(index int) (types.Dict, string, error) {
	obj := p.list[index]
	dict, err := p.doc.DereferenceDict(obj)
	if err != nil {
		return nil, "", err
	}
	id := p.text(dict["NM"])
	if id == "" {
		if ref, ok := obj.(types.IndirectRef); ok {
			id = fmt.Sprintf("object-%d-%d", ref.ObjectNumber, ref.GenerationNumber)
		} else {
			id = fmt.Sprintf("page-%d-annot-%d", p.ref.ObjectNumber, index)
		}
	}
	return dict, id, nil
}

func (p *annotPage) read(dict types.Dict, id string) (Annot, bool) {
	subtype, _ := p.object(dict["Subtype"]).(types.Name)
	var kind string
	if subtype == "Line" {
		kind = "line"
		ends, _ := p.doc.DereferenceArray(dict["LE"])
		for _, end := range ends {
			if name, _ := p.object(end).(types.Name); name == "OpenArrow" || name == "ClosedArrow" || name == "ROpenArrow" || name == "RClosedArrow" {
				kind = "arrow"
			}
		}
	} else if subtype == "Stamp" {
		kind = "stamp"
		if customKey(dict, "Image") != nil {
			kind = "image"
		}
	} else if subtype == "Redact" || subtype == "Square" && customKey(dict, "Redaction") == types.Boolean(true) {
		kind = "redact"
	} else {
		for k, v := range annotSubtypes {
			if types.Name(v) == subtype {
				kind = k
				break
			}
		}
	}
	if kind == "" {
		return Annot{}, false
	}
	a := Annot{ID: id, Type: kind, Author: p.text(dict["T"]), Contents: p.text(dict["Contents"]),
		Modified: parsePDFDate(p.text(dict["M"])), Opacity: 1}
	a.Resolved = p.text(dict["State"]) == "Completed"
	if a.Rect, _ = p.bounds(p.numbers(dict["Rect"])); a.Rect.empty() {
		return Annot{}, false
	}
	if v := p.numbers(dict["C"]); len(v) == 3 {
		a.Color = color.NRGBA{R: byteColor(v[0]), G: byteColor(v[1]), B: byteColor(v[2]), A: 255}
	} else if len(v) == 1 {
		c := byteColor(v[0])
		a.Color = color.NRGBA{R: c, G: c, B: c, A: 255}
	}
	if opacity, ok := number(p.object(dict["CA"])); ok {
		a.Opacity = opacity
	}
	if alpha, ok := number(p.object(customKey(dict, "ColorAlpha"))); ok {
		a.Color.A = byteColor(alpha)
	}
	if fill := p.numbers(dict["IC"]); len(fill) == 3 {
		a.Fill = color.NRGBA{R: byteColor(fill[0]), G: byteColor(fill[1]), B: byteColor(fill[2]), A: 255}
		if alpha, ok := number(p.object(customKey(dict, "FillAlpha"))); ok {
			a.Fill.A = byteColor(alpha)
		}
	}
	a.FontSize, _ = number(p.object(customKey(dict, "FontSize")))
	a.Comment = p.text(customKey(dict, "Comment"))
	if line := p.numbers(dict["L"]); len(line) == 4 {
		a.Line = [2]Point{p.g.fromPDF(line[0], line[1]), p.g.fromPDF(line[2], line[3])}
	}
	border, _ := p.doc.DereferenceDict(dict["BS"])
	if w, ok := number(p.object(border["W"])); ok {
		a.Width = w
	} else if values := p.numbers(dict["Border"]); len(values) >= 3 {
		a.Width = values[2]
	}
	quad := p.numbers(dict["QuadPoints"])
	for len(quad) >= 8 {
		r, _ := p.bounds(quad[:8])
		a.QuadRects = append(a.QuadRects, r)
		quad = quad[8:]
	}
	ink, _ := p.doc.DereferenceArray(dict["InkList"])
	for _, path := range ink {
		values := p.numbers(path)
		var stroke []Point
		for len(values) >= 2 {
			stroke = append(stroke, p.g.fromPDF(values[0], values[1]))
			values = values[2:]
		}
		a.Ink = append(a.Ink, stroke)
	}
	action, _ := p.doc.DereferenceDict(dict["A"])
	a.URI = p.text(action["URI"])
	if dest, _ := p.doc.DereferenceArray(dict["Dest"]); len(dest) > 0 {
		if ref, ok := dest[0].(types.IndirectRef); ok {
			a.Destination, _ = p.doc.PageNumber(context.Background(), ref.ObjectNumber.Value())
		}
	}
	if stream, _, err := p.doc.DereferenceStreamDict(customKey(dict, "Image")); err == nil && stream != nil {
		if err := stream.DecodeWithLimit(32 << 20); err == nil {
			a.Image = bytes.Clone(stream.Content)
		}
	}
	return a, true
}

func (p *annotPage) object(obj types.Object) types.Object {
	o, _ := p.doc.Dereference(obj)
	return o
}

func (p *annotPage) text(obj types.Object) string {
	switch o := p.object(obj).(type) {
	case types.StringLiteral:
		s, _ := types.StringLiteralToString(o)
		return s
	case types.HexLiteral:
		s, _ := types.HexLiteralToString(o)
		return s
	default:
		return ""
	}
}

func number(o types.Object) (float64, bool) {
	switch v := o.(type) {
	case types.Integer:
		return float64(v), true
	case types.Float:
		return float64(v), true
	default:
		return 0, false
	}
}

func (p *annotPage) numbers(obj types.Object) []float64 {
	list, _ := p.doc.DereferenceArray(obj)
	out := make([]float64, 0, len(list))
	for _, v := range list {
		n, ok := number(p.object(v))
		if !ok {
			return nil
		}
		out = append(out, n)
	}
	return out
}

func (p *annotPage) bounds(coords []float64) (Rect, bool) {
	if len(coords) < 4 || len(coords)%2 != 0 {
		return Rect{}, false
	}
	first := p.g.fromPDF(coords[0], coords[1])
	bounds := Rect{first, first}
	for j := 2; j < len(coords); j += 2 {
		point := p.g.fromPDF(coords[j], coords[j+1])
		bounds.Min = Point{min(bounds.Min.X, point.X), min(bounds.Min.Y, point.Y)}
		bounds.Max = Point{max(bounds.Max.X, point.X), max(bounds.Max.Y, point.Y)}
	}
	return bounds, true
}

func byteColor(v float64) uint8 { return uint8(math.Round(min(1, max(0, v)) * 255)) }

func (d *pdfDoc) AddAnnot(ctx context.Context, i int, a Annot) (string, error) {
	if a.ID == "" {
		var id [16]byte
		rand.Read(id[:])
		a.ID = hex.EncodeToString(id[:])
	}
	if err := d.changeAnnot(ctx, i, a, true, false); err != nil {
		return "", err
	}
	return a.ID, nil
}

func (d *pdfDoc) UpdateAnnot(ctx context.Context, i int, a Annot) error {
	return d.changeAnnot(ctx, i, a, false, false)
}

func (d *pdfDoc) DeleteAnnot(ctx context.Context, i int, id string) error {
	return d.changeAnnot(ctx, i, Annot{ID: id}, false, true)
}

func (d *pdfDoc) changeAnnot(ctx context.Context, page int, a Annot, add, remove bool) error {
	release, err := d.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	if !remove {
		if err := validateAnnot(a); err != nil {
			return err
		}
	}
	p, err := d.annotPage(ctx, page)
	if err != nil {
		return err
	}
	index := -1
	var dict types.Dict
	for i := range p.list {
		entry, id, err := p.entry(i)
		if err != nil {
			return err
		}
		if id == a.ID {
			index, dict = i, entry
			break
		}
	}
	switch {
	case add && index >= 0:
		return fmt.Errorf("pdf: duplicate annotation ID %q", a.ID)
	case !add && index < 0:
		return fmt.Errorf("%w: %q", ErrAnnot, a.ID)
	case remove:
		p.list = slices.Delete(p.list, index, index+1)
	default:
		if dict == nil {
			dict = types.Dict{}
		} else if old, ok := p.read(dict, a.ID); !ok || old.Type != a.Type {
			return errors.New("pdf: annotation type cannot be changed")
		}
		if a.ReplyTo != "" {
			var found bool
			for i, object := range p.list {
				_, id, err := p.entry(i)
				if err != nil {
					return err
				}
				if ref, ok := object.(types.IndirectRef); ok && id == a.ReplyTo {
					dict["IRT"], dict["RT"], dict["F"] = ref, types.Name("R"), types.Integer(2)
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("reply parent: %w", ErrAnnot)
			}
		}
		if !add && !a.Resolved {
			if ref, ok := p.list[index].(types.IndirectRef); ok {
				for i := range p.list {
					reply, _, err := p.entry(i)
					if err != nil {
						return err
					}
					if reply["IRT"] == ref && p.text(reply["StateModel"]) == "Review" {
						dict["StateModel"] = types.StringLiteral("Review")
						break
					}
				}
			}
		}
		if err := p.writeAnnot(dict, a); err != nil {
			return err
		}
		if index < 0 {
			ref, err := p.addObject(dict)
			if err != nil {
				return err
			}
			p.list = append(p.list, *ref)
		} else if ref, ok := p.list[index].(types.IndirectRef); ok {
			p.doc.Write.ObjNrs = append(p.doc.Write.ObjNrs, ref.ObjectNumber.Value())
		}
	}
	p.page["Annots"] = p.list
	p.doc.Write.ObjNrs = append(p.doc.Write.ObjNrs, p.ref.ObjectNumber.Value())
	// Match the source cross-reference format. Older readers reject a
	// classic PDF whose first xref stream only appears in an increment.
	p.doc.WriteXRefStream = p.doc.Read.UsingXRefStreams
	p.doc.Write.Increment = true
	var updated bytes.Buffer
	updated.Write(d.source)
	if last := d.source[len(d.source)-1]; last != '\n' && last != '\r' {
		updated.WriteByte('\n')
	}
	p.doc.Write.Offset = int64(updated.Len())
	if err := api.WriteIncrement(ctx, p.doc, &updated); err != nil {
		return err
	}
	data := updated.Bytes()
	opened, err := d.worker.OpenDocument(&requests.OpenDocument{File: &data, Password: &d.password})
	if err != nil {
		return fmt.Errorf("verify annotation edit: %w", err)
	}
	if err := ctx.Err(); err != nil {
		d.worker.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: opened.Document})
		return err
	}
	d.engine.images.Purge(string(d.ref))
	d.worker.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.ref})
	d.source, d.ref = data, opened.Document
	d.revision++
	return nil
}

func (p *annotPage) addObject(obj types.Object) (*types.IndirectRef, error) {
	ref, err := p.doc.IndRefForNewObject(obj)
	if err == nil {
		p.doc.Write.ObjNrs = append(p.doc.Write.ObjNrs, ref.ObjectNumber.Value())
	}
	return ref, err
}

func validateAnnot(a Annot) error {
	if _, ok := annotSubtypes[a.Type]; !ok && a.Type != "redact" {
		return fmt.Errorf("pdf: unsupported annotation %q", a.Type)
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	validPoint := func(p Point) bool { return finite(p.X) && finite(p.Y) }
	validRect := func(r Rect) bool { return !r.empty() && validPoint(r.Min) && validPoint(r.Max) }
	if !validRect(a.Rect) || !finite(a.Width) || a.Width < 0 || !finite(a.Opacity) || a.Opacity < 0 || a.Opacity > 1 {
		return errors.New("pdf: invalid annotation rectangle, width, or opacity")
	}
	if !validPoint(a.Line[0]) || !validPoint(a.Line[1]) || !finite(a.FontSize) || a.FontSize < 0 || a.Destination < 0 {
		return errors.New("pdf: invalid annotation line, font size, or destination")
	}
	for _, quad := range a.QuadRects {
		if !validRect(quad) {
			return errors.New("pdf: invalid annotation quad")
		}
	}
	for _, stroke := range a.Ink {
		for _, point := range stroke {
			if !validPoint(point) {
				return errors.New("pdf: invalid ink point")
			}
		}
	}
	if a.Type == "image" && (len(a.Image) == 0 || len(a.Image) > 32<<20) {
		return errors.New("pdf: image stamp requires up to 32 MiB of image data")
	}
	return nil
}

func (d *pdfDoc) Save(ctx context.Context, path string) error {
	release, err := d.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return atomicfile.Write(ctx, path, func(w io.Writer) error {
		r := bytes.NewReader(d.source)
		for r.Len() != 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			if _, err := io.CopyN(w, r, int64(min(r.Len(), 1<<20))); err != nil {
				return err
			}
		}
		return nil
	})
}

func pdfString(s string) types.HexLiteral {
	return types.HexLiteral(hex.EncodeToString([]byte(types.EncodeUTF16String(s))))
}

func pdfArray(numbers ...float64) types.Array {
	a := make(types.Array, len(numbers))
	for i, n := range numbers {
		a[i] = types.Float(n)
	}
	return a
}

func (p *annotPage) writeAnnot(dict types.Dict, a Annot) error {
	if a.Modified.IsZero() {
		a.Modified = time.Now()
	}
	r := normalizedRect(p.g.toPDF(a.Rect.Min), p.g.toPDF(a.Rect.Max))
	dict["Type"], dict["Subtype"] = types.Name("Annot"), types.Name(annotSubtypes[a.Type])
	if a.Type == "redact" {
		if p.doc.XRefTable.Version() >= model.V17 {
			dict["Subtype"] = types.Name("Redact")
		} else {
			dict["Subtype"], dict["OnePageRedaction"] = types.Name("Square"), types.Boolean(true)
		}
	}
	dict["P"], dict["NM"], dict["T"], dict["Contents"] = p.ref, pdfString(a.ID), pdfString(a.Author), pdfString(a.Contents)
	dict["M"] = types.StringLiteral(types.DateString(a.Modified.UTC()))
	if a.Resolved {
		dict["StateModel"], dict["State"] = types.StringLiteral("Review"), types.StringLiteral("Completed")
	} else if dict["StateModel"] != nil && p.text(dict["StateModel"]) == "Review" {
		dict["State"] = types.StringLiteral("None")
	}
	dict["Rect"] = pdfArray(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y)
	dict["C"] = pdfArray(float64(a.Color.R)/255, float64(a.Color.G)/255, float64(a.Color.B)/255)
	dict["CA"], dict["OnePageColorAlpha"] = types.Float(a.Opacity), types.Float(float64(a.Color.A)/255)
	if a.Type == "rect" || a.Type == "ellipse" {
		if a.Fill.A == 0 {
			delete(dict, "IC")
			delete(dict, "OnePageFillAlpha")
		} else {
			dict["IC"] = pdfArray(float64(a.Fill.R)/255, float64(a.Fill.G)/255, float64(a.Fill.B)/255)
			dict["OnePageFillAlpha"] = types.Float(float64(a.Fill.A) / 255)
		}
	}
	dict["OnePageComment"] = pdfString(a.Comment)
	border, _ := p.doc.DereferenceDict(dict["BS"])
	if border == nil {
		border = types.Dict{"S": types.Name("S")}
	} else {
		border = border.Clone().(types.Dict)
	}
	border["W"] = types.Float(a.Width)
	if a.Type != "text" || p.doc.XRefTable.Version() >= model.V16 {
		dict["BS"] = border
	}
	dict["Border"] = pdfArray(0, 0, a.Width)
	if dict["F"] == nil {
		dict["F"] = types.Integer(4) // Print
	}

	switch a.Type {
	case "highlight", "underline", "strike":
		if len(a.QuadRects) == 0 {
			a.QuadRects = []Rect{a.Rect}
		}
		var points types.Array
		for _, b := range a.QuadRects {
			tl, tr := p.g.toPDF(b.Min), p.g.toPDF(Point{b.Max.X, b.Min.Y})
			bl, br := p.g.toPDF(Point{b.Min.X, b.Max.Y}), p.g.toPDF(b.Max)
			points = append(points, pdfArray(tl.X, tl.Y, tr.X, tr.Y, bl.X, bl.Y, br.X, br.Y)...)
		}
		dict["QuadPoints"] = points
	case "ink":
		strokes := types.Array{}
		for _, path := range a.Ink {
			coords := types.Array{}
			for _, point := range path {
				pos := p.g.toPDF(point)
				coords = append(coords, types.Float(pos.X), types.Float(pos.Y))
			}
			strokes = append(strokes, coords)
		}
		dict["InkList"] = strokes
	case "line", "arrow":
		line := annotLine(a)
		start, end := p.g.toPDF(line[0]), p.g.toPDF(line[1])
		dict["L"] = pdfArray(start.X, start.Y, end.X, end.Y)
		if a.Type == "arrow" {
			dict["LE"] = types.Array{types.Name("None"), types.Name("OpenArrow")}
		}
	case "link":
		if a.Destination != 0 {
			_, ref, _, err := p.doc.PageDict(context.Background(), a.Destination, false)
			if err != nil {
				return err
			}
			dict["Dest"] = types.Array{*ref, types.Name("Fit")}
			delete(dict, "A")
		} else if a.URI != "" {
			delete(dict, "Dest")
			dict["A"] = types.Dict{"S": types.Name("URI"), "URI": types.HexLiteral(hex.EncodeToString([]byte(a.URI)))}
		}
	case "stamp":
		dict["Name"] = types.Name("Approved")
	case "text":
		dict["DA"] = types.StringLiteral(fmt.Sprintf("/Helv %.3f Tf 0 g", annotFontSize(a)))
		dict["OnePageFontSize"] = types.Float(a.FontSize)
	}
	return p.setAppearance(dict, a, r)
}

// customKey 读取本应用写入批注的自定义字段。改名前（GoOffice）写入的是
// GoOfficeXxx，改名后写 OnePageXxx；读取时两者都认，新字段优先。
func customKey(dict types.Dict, name string) types.Object {
	if v, ok := dict["OnePage"+name]; ok {
		return v
	}
	return dict["GoOffice"+name]
}
