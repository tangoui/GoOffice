package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

const annotationFileLimit = 32 << 20

type interchangeComment struct {
	page         int
	name, parent string
	annot        Annot
	state        string
}

func importInterchange(ctx context.Context, doc Doc, comments []interchangeComment) ([]byte, error) {
	type key struct {
		page int
		name string
	}
	names := make(map[key]int)
	for i, c := range comments {
		if c.name != "" {
			names[key{c.page, c.name}] = i
		}
	}
	rootOf := func(i int) int {
		for range len(comments) {
			c := comments[i]
			if c.parent == "" {
				return i
			}
			parent, ok := names[key{c.page, c.parent}]
			if !ok {
				return i
			}
			i = parent
		}
		return -1
	}
	for i, c := range comments {
		root := rootOf(i)
		if root < 0 || root == i {
			continue
		}
		p := &comments[root].annot
		if c.state != "" {
			p.Resolved = strings.EqualFold(c.state, "completed")
		}
		if c.annot.Contents != "" || c.state == "" {
			p.Replies = append(p.Replies, AnnotReply{Text: c.annot.Contents, Author: c.annot.Author, Modified: c.annot.Modified})
		}
	}
	pages := make(map[int][]Annot)
	for i, c := range comments {
		if rootOf(i) == i {
			pages[c.page] = append(pages[c.page], c.annot)
		}
	}
	return importAnnotations(ctx, doc, pages)
}

func ImportFDF(ctx context.Context, doc Doc, r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, annotationFileLimit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > annotationFileLimit || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("%FDF-")) {
		return nil, errors.New("pdf: invalid FDF file")
	}
	table, annots, err := fdfObjects(ctx, raw)
	if err != nil {
		return nil, err
	}
	d, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: FDF import requires a PDFium document")
	}
	var comments []interchangeComment
	err = func() error {
		release, err := d.acquire(ctx)
		if err != nil {
			return err
		}
		defer release()
		for _, entry := range annots {
			item, err := table.DereferenceDict(entry)
			if err != nil || item == nil {
				return errors.New("pdf: invalid FDF annotation")
			}
			page, err := table.DereferenceInteger(item["Page"])
			if err != nil || page == nil {
				return errors.New("pdf: missing FDF annotation page")
			}
			g, err := d.geometry(page.Value())
			if err != nil {
				return err
			}
			p := annotPage{doc: table, g: g}
			name, parent := p.text(item["NM"]), p.text(item["IRT"])
			if ref, ok := entry.(types.IndirectRef); ok {
				name = fdfRefName(ref)
			}
			if ref, ok := item["IRT"].(types.IndirectRef); ok {
				parent = fdfRefName(ref)
			}
			a, ok := p.read(item, name)
			if ok {
				if a.Type == "text" && a.FontSize == 0 {
					a.FontSize = freeTextFontSize(p.text(item["DA"]))
				}
				comments = append(comments, interchangeComment{page.Value(), name, parent, a, p.text(item["State"])})
			}
		}
		return nil
	}()
	if err != nil {
		return nil, err
	}
	return importInterchange(ctx, doc, comments)
}

func fdfRefName(ref types.IndirectRef) string {
	return fmt.Sprintf("@%d:%d", ref.ObjectNumber, ref.GenerationNumber)
}

func freeTextFontSize(appearance string) float64 {
	tokens := strings.Fields(appearance)
	for i, token := range tokens {
		if token == "Tf" && i >= 2 {
			points, _ := strconv.ParseFloat(tokens[i-1], 64)
			return points
		}
	}
	return 0
}

// FDF uses PDF object syntax, but a valid FDF need not contain a cross-reference
// table. Read its sequential objects into pdfcpu's dereferencer.
func fdfObjects(ctx context.Context, raw []byte) (*model.Context, types.Array, error) {
	pdf, err := model.NewContext(bytes.NewReader(raw), model.NewStatelessConfiguration())
	if err != nil {
		return nil, nil, err
	}
	input := string(raw)
	var root types.Dict
	for {
		input = skipFDFSpace(input)
		if input == "" || strings.HasPrefix(input, "xref") || strings.HasPrefix(input, "trailer") {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		var tokens [3]string
		for i := range tokens {
			at := strings.IndexAny(input, " \t\r\n\x00\f<[/")
			if at <= 0 {
				return nil, nil, errors.New("pdf: invalid FDF object header")
			}
			tokens[i], input = input[:at], skipFDFSpace(input[at:])
		}
		number, nerr := strconv.Atoi(tokens[0])
		generation, gerr := strconv.Atoi(tokens[1])
		if nerr != nil || gerr != nil || number <= 0 || generation < 0 || tokens[2] != "obj" {
			return nil, nil, errors.New("pdf: invalid FDF object header")
		}
		value, err := model.ParseObject(ctx, &input, 0, 32)
		if err != nil {
			return nil, nil, err
		}
		input = skipFDFSpace(input)
		if dict, ok := value.(types.Dict); ok {
			if dict["FDF"] != nil {
				root = dict
			}
			if strings.HasPrefix(input, "stream") {
				// Appearance streams are regenerated from portable attributes.
				start := strings.IndexAny(input, "\r\n")
				if start < 0 {
					return nil, nil, errors.New("pdf: invalid FDF stream")
				}
				stream := strings.TrimPrefix(input[start:], "\r")
				stream = strings.TrimPrefix(stream, "\n")
				if length := dict.IntEntry("Length"); length != nil && *length >= 0 && *length <= len(stream) {
					input = skipFDFSpace(stream[*length:])
				} else if end := strings.Index(stream, "endstream"); end >= 0 {
					input = stream[end:]
				}
				if !strings.HasPrefix(input, "endstream") {
					return nil, nil, errors.New("pdf: invalid FDF stream")
				}
				input = skipFDFSpace(input[len("endstream"):])
			}
		}
		if !strings.HasPrefix(input, "endobj") {
			return nil, nil, errors.New("pdf: unterminated FDF object")
		}
		input = input[len("endobj"):]
		pdf.Table[number] = &model.XRefTableEntry{Generation: &generation, Object: value}
	}
	fdf, err := pdf.DereferenceDict(root["FDF"])
	if err != nil || fdf == nil {
		return nil, nil, errors.New("pdf: missing annotation FDF dictionary")
	}
	annots, err := pdf.DereferenceArray(fdf["Annots"])
	return pdf, annots, err
}

func skipFDFSpace(input string) string {
	for {
		input = strings.TrimLeft(input, " \x00\t\r\n\f")
		if !strings.HasPrefix(input, "%") {
			return input
		}
		end := strings.IndexAny(input, "\r\n")
		if end < 0 {
			return ""
		}
		input = input[end:]
	}
}
