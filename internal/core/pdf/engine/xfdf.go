package engine

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"image/color"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

type xfdfAnnotation struct {
	XMLName           xml.Name
	Page              int      `xml:"page,attr"`
	Rect              string   `xml:"rect,attr"`
	Name              string   `xml:"name,attr"`
	Parent            string   `xml:"inreplyto,attr"`
	Title             string   `xml:"title,attr"`
	Date              string   `xml:"date,attr"`
	State             string   `xml:"state,attr"`
	Color             string   `xml:"color,attr"`
	Interior          string   `xml:"interior-color,attr"`
	Opacity           string   `xml:"opacity,attr"`
	Width             string   `xml:"width,attr"`
	Coords            string   `xml:"coords,attr"`
	Start             string   `xml:"start,attr"`
	End               string   `xml:"end,attr"`
	Head              string   `xml:"head,attr"`
	Tail              string   `xml:"tail,attr"`
	Contents          string   `xml:"contents"`
	Gestures          []string `xml:"inklist>gesture"`
	DefaultAppearance string   `xml:"defaultappearance"`
	Rich              struct {
		XML string `xml:",innerxml"`
	} `xml:"contents-richtext"`
}

func ImportXFDF(ctx context.Context, doc Doc, r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, annotationFileLimit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > annotationFileLimit {
		return nil, errors.New("pdf: XFDF annotation file is too large")
	}
	var packet struct {
		XMLName xml.Name `xml:"xfdf"`
		Annots  struct {
			Items []xfdfAnnotation `xml:",any"`
		} `xml:"annots"`
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	if err := xml.Unmarshal(raw, &packet); err != nil {
		return nil, err
	}
	d, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: XFDF import requires a PDFium document")
	}
	table, err := model.NewContext(bytes.NewReader(raw), model.NewStatelessConfiguration())
	if err != nil {
		return nil, err
	}
	var comments []interchangeComment
	err = func() error {
		release, err := d.acquire(ctx)
		if err != nil {
			return err
		}
		defer release()
		for _, item := range packet.Annots.Items {
			if err := ctx.Err(); err != nil {
				return err
			}
			subtype := types.Name("")
			for _, name := range annotSubtypes {
				if strings.EqualFold(item.XMLName.Local, name) {
					subtype = types.Name(name)
					break
				}
			}
			if subtype == "" {
				continue
			}
			g, err := d.geometry(item.Page)
			if err != nil {
				return err
			}
			p := annotPage{doc: table, g: g}
			a, ok := p.read(item.pdfDict(subtype), item.Name)
			if !ok {
				continue
			}
			a.Color, a.Fill = xfdfColor(item.Color), xfdfColor(item.Interior)
			if opacity, err := strconv.ParseFloat(item.Opacity, 64); err == nil {
				a.Opacity = opacity
			}
			a.Width, _ = strconv.ParseFloat(item.Width, 64)
			a.FontSize = freeTextFontSize(item.DefaultAppearance)
			a.Author, a.Contents = item.Title, item.Contents
			if a.Contents == "" {
				a.Contents = xfdfRichText(item.Rich.XML)
			}
			a.Modified = parsePDFDate(item.Date)
			if a.Modified.IsZero() {
				a.Modified, _ = time.Parse(time.RFC3339, item.Date)
			}
			a.Resolved = strings.EqualFold(item.State, "completed")
			comments = append(comments, interchangeComment{item.Page, item.Name, item.Parent, a, item.State})
		}
		return nil
	}()
	if err != nil {
		return nil, err
	}
	return importInterchange(ctx, doc, comments)
}

func (a xfdfAnnotation) pdfDict(subtype types.Name) types.Dict {
	dict := types.Dict{"Subtype": subtype, "Rect": xfdfPoints(a.Rect)}
	if a.Coords != "" {
		dict["QuadPoints"] = xfdfPoints(a.Coords)
	}
	if a.Start != "" && a.End != "" {
		dict["L"] = append(xfdfPoints(a.Start), xfdfPoints(a.End)...)
		dict["LE"] = types.Array{types.Name(a.Head), types.Name(a.Tail)}
	}
	if len(a.Gestures) != 0 {
		list := make(types.Array, 0, len(a.Gestures))
		for _, gesture := range a.Gestures {
			list = append(list, xfdfPoints(gesture))
		}
		dict["InkList"] = list
	}
	return dict
}

func xfdfPoints(s string) types.Array {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) })
	out := make(types.Array, 0, len(parts))
	for _, part := range parts {
		v, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return nil
		}
		out = append(out, types.Float(v))
	}
	return out
}

func xfdfColor(value string) color.NRGBA {
	if b, err := hex.DecodeString(strings.TrimPrefix(value, "#")); err == nil && len(b) == 3 {
		return color.NRGBA{R: b[0], G: b[1], B: b[2], A: 255}
	}
	return color.NRGBA{}
}

func xfdfRichText(raw string) string {
	decoder := xml.NewDecoder(strings.NewReader(raw))
	var result strings.Builder
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := token.(type) {
		case xml.CharData:
			result.Write(t)
		case xml.EndElement:
			if t.Name.Local == "p" || t.Name.Local == "br" {
				result.WriteByte('\n')
			}
		}
	}
	return strings.TrimSpace(result.String())
}
