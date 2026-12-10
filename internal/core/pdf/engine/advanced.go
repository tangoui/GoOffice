package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

type HeaderFooter struct {
	Header, Footer, Number string
	Start                  int
}

type TextEdit struct {
	Text     string
	FontSize float64
	Color    [3]uint8
}

func withEditableCopy(ctx context.Context, doc Doc, edit func(*pdfDoc) error) ([]byte, error) {
	src, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: editing requires a PDFium document")
	}
	dup, err := src.engine.OpenBytes(ctx, src.source, src.password)
	if err != nil {
		return nil, err
	}
	defer dup.Close()
	d := dup.(*pdfDoc)
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := edit(d); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var raw bytes.Buffer
	if _, err := d.worker.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{
		Flags: requests.SaveFlagNoIncremental, Document: d.ref, FileWriter: &raw,
	}); err != nil {
		return nil, err
	}
	return raw.Bytes(), ctx.Err()
}

const (
	pageMarginsMark     = "OnePageMargins"
	pageNumberMark      = "OnePageNumber"
	combinedMarginsMark = "OnePageHeaderFooter"
)

// WriteHeaderFooter replaces headers, footers and page numbers together.
func WriteHeaderFooter(ctx context.Context, doc Doc, opt HeaderFooter) ([]byte, error) {
	return writePageMargins(ctx, doc, opt, true, true)
}

// WritePageNumbers replaces or removes page numbers and preserves the header and footer.
func WritePageNumbers(ctx context.Context, doc Doc, format string, start int) ([]byte, error) {
	return writePageMargins(ctx, doc, HeaderFooter{Number: format, Start: start}, false, true)
}

// WriteMarginText replaces or removes the header and footer and preserves page numbers.
func WriteMarginText(ctx context.Context, doc Doc, header, footer string) ([]byte, error) {
	return writePageMargins(ctx, doc, HeaderFooter{Header: header, Footer: footer}, true, false)
}

func writePageMargins(ctx context.Context, doc Doc, opt HeaderFooter, margins, numbers bool) ([]byte, error) {
	if opt.Start < 0 || opt.Start > math.MaxInt-doc.PageCount() {
		return nil, errors.New("pdf: invalid starting page number")
	}
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		font, err := d.loadFallbackFont(opt.Header + opt.Footer + opt.Number)
		if err != nil {
			return err
		}
		defer d.worker.FPDFFont_Close(&requests.FPDFFont_Close{Font: font})
		for i := range d.count {
			if err := ctx.Err(); err != nil {
				return err
			}
			g, err := d.geometry(i)
			if err != nil {
				return err
			}
			err = d.removeMatchingPageMarks(d.page(i), func(ref references.FPDF_PAGEOBJECT, mark string) (bool, error) {
				switch mark {
				case pageMarginsMark:
					return margins, nil
				case pageNumberMark:
					return numbers, nil
				case combinedMarginsMark, legacyMark(combinedMarginsMark):
					if margins && numbers {
						return true, nil
					}
					isNumber, err := d.legacyPageNumber(ref, g)
					return isNumber && numbers || !isNumber && margins, err
				}
				return false, nil
			})
			if err != nil {
				return err
			}
			formatted := strings.NewReplacer("{n}", strconv.Itoa(i+opt.Start), "{N}", strconv.Itoa(d.count+opt.Start-1)).Replace(opt.Number)
			for _, f := range []struct {
				text  string
				x, y  float64
				right bool
			}{{opt.Header, 30, 25, false}, {opt.Footer, 30, g.height - 20, false}, {formatted, g.width - 30, g.height - 20, true}} {
				if f.text == "" {
					continue
				}
				if f.right && !numbers || !f.right && !margins {
					continue
				}
				if err := d.appendMarginText(d.page(i), g, font, f.text, f.x, f.y, f.right); err != nil {
					return err
				}
			}
			if _, err := d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: d.page(i)}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Older files used the same mark for all three objects. The writer positioned
// the footer at x=30 and right-aligned page numbers at the opposite margin.
func (d *pdfDoc) legacyPageNumber(ref references.FPDF_PAGEOBJECT, g pageGeometry) (bool, error) {
	matrix, err := d.worker.FPDFPageObj_GetMatrix(&requests.FPDFPageObj_GetMatrix{PageObject: ref})
	if err != nil {
		return false, err
	}
	origin := g.fromPDF(float64(matrix.Matrix.E), float64(matrix.Matrix.F))
	return math.Abs(origin.Y-(g.height-20)) < .25 && math.Abs(origin.X-30) > .25, nil
}

func (d *pdfDoc) appendMarginText(page requests.Page, g pageGeometry, font references.FPDF_FONT, text string, x, y float64, right bool) error {
	obj, err := d.worker.FPDFPageObj_CreateTextObj(&requests.FPDFPageObj_CreateTextObj{Document: d.ref, Font: font, FontSize: 10})
	if err != nil {
		return err
	}
	ref := obj.PageObject
	inserted := false
	defer func() {
		if !inserted {
			d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: ref})
		}
	}()
	if _, err := d.worker.FPDFText_SetText(&requests.FPDFText_SetText{PageObject: ref, Text: text}); err != nil {
		return err
	}
	if right {
		b, err := d.worker.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: ref})
		if err != nil {
			return err
		}
		x -= float64(b.Right)
	}
	base, rightward, up := g.toPDF(Point{x, y}), g.toPDF(Point{x + 1, y}), g.toPDF(Point{x, y - 1})
	transform := structs.FPDF_FS_MATRIX{
		A: float32(rightward.X - base.X), B: float32(rightward.Y - base.Y),
		C: float32(up.X - base.X), D: float32(up.Y - base.Y),
		E: float32(base.X), F: float32(base.Y),
	}
	if _, err := d.worker.FPDFPageObj_SetMatrix(&requests.FPDFPageObj_SetMatrix{PageObject: ref, Transform: transform}); err != nil {
		return err
	}
	mark := pageMarginsMark
	if right {
		mark = pageNumberMark
	}
	if _, err := d.worker.FPDFPageObj_AddMark(&requests.FPDFPageObj_AddMark{PageObject: ref, Name: mark}); err != nil {
		return err
	}
	_, err = d.worker.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: ref})
	inserted = err == nil
	return err
}

// EditOriginalText replaces the text-showing object closest to point.
func EditOriginalText(ctx context.Context, doc Doc, index int, point Point, change TextEdit) ([]byte, bool, error) {
	size := change.FontSize
	if size < 0 || size > 512 || math.IsNaN(size) {
		return nil, false, errors.New("pdf: invalid font size")
	}
	var usedFallback bool
	data, err := withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		g, err := d.geometry(index)
		if err != nil {
			return err
		}
		page := d.page(index)
		ref, position, err := d.textObjectAt(page, g.toPDF(point))
		if err != nil {
			return err
		}
		if change.Text == "" {
			if _, err := d.worker.FPDFPage_RemoveObject(&requests.FPDFPage_RemoveObject{Page: page, PageObject: ref}); err != nil {
				return err
			}
			if _, err := d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: ref}); err != nil {
				return err
			}
		} else {
			ref, usedFallback, err = d.setOriginalText(page, ref, position, change.Text, float32(size))
			if err != nil {
				return err
			}
			if _, err := d.worker.FPDFPageObj_SetFillColor(&requests.FPDFPageObj_SetFillColor{PageObject: ref,
				FillColor: structs.FPDF_COLOR{R: uint(change.Color[0]), G: uint(change.Color[1]), B: uint(change.Color[2]), A: 255}}); err != nil {
				return err
			}
		}
		_, err = d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page})
		return err
	})
	return data, usedFallback, err
}

func (d *pdfDoc) textObjectAt(page requests.Page, point Point) (references.FPDF_PAGEOBJECT, int, error) {
	objects, err := d.worker.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return "", 0, err
	}
	dist, best, position := 5.0, references.FPDF_PAGEOBJECT(""), 0
	for i := range objects.Count {
		object, err := d.worker.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return "", 0, err
		}
		t, err := d.worker.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: object.PageObject})
		if err != nil {
			return "", 0, err
		}
		if t.Type != enums.FPDF_PAGEOBJ_TEXT {
			continue
		}
		b, err := d.worker.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: object.PageObject})
		if err != nil {
			return "", 0, err
		}
		x := max(float64(b.Left)-point.X, point.X-float64(b.Right), 0)
		y := max(float64(b.Bottom)-point.Y, point.Y-float64(b.Top), 0)
		if gap := math.Hypot(x, y); gap <= dist {
			dist, best, position = gap, object.PageObject, i
		}
	}
	if best == "" {
		return "", 0, errors.New("pdf: no original text at this location")
	}
	return best, position, nil
}

func (d *pdfDoc) setOriginalText(page requests.Page, ref references.FPDF_PAGEOBJECT, index int, text string, size float32) (references.FPDF_PAGEOBJECT, bool, error) {
	if size == 0 {
		r, err := d.worker.FPDFTextObj_GetFontSize(&requests.FPDFTextObj_GetFontSize{PageObject: ref})
		if err != nil {
			return "", false, err
		}
		size = r.FontSize
	}
	if d.tryOriginalFont(page, ref, text) {
		if _, err := d.worker.FPDFTextObj_SetFontSize(&requests.FPDFTextObj_SetFontSize{PageObject: ref, FontSize: size}); err != nil {
			return "", false, err
		}
		return ref, false, nil
	}
	font, err := d.loadFallbackFont(text)
	if err != nil {
		return "", false, err
	}
	defer d.worker.FPDFFont_Close(&requests.FPDFFont_Close{Font: font})
	matrix, err := d.worker.FPDFPageObj_GetMatrix(&requests.FPDFPageObj_GetMatrix{PageObject: ref})
	if err != nil {
		return "", false, err
	}
	replacement, err := d.worker.FPDFPageObj_CreateTextObj(&requests.FPDFPageObj_CreateTextObj{Document: d.ref, Font: font, FontSize: size})
	if err != nil {
		return "", false, err
	}
	obj := replacement.PageObject
	inserted := false
	defer func() {
		if !inserted {
			d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: obj})
		}
	}()
	if _, err := d.worker.FPDFText_SetText(&requests.FPDFText_SetText{PageObject: obj, Text: text}); err != nil {
		return "", false, fmt.Errorf("pdf: fallback font cannot encode the replacement: %w", err)
	}
	if _, err := d.worker.FPDFPageObj_SetMatrix(&requests.FPDFPageObj_SetMatrix{PageObject: obj, Transform: matrix.Matrix}); err != nil {
		return "", false, err
	}
	if _, err := d.worker.FPDFPage_InsertObjectAtIndex(&requests.FPDFPage_InsertObjectAtIndex{Page: page, PageObject: obj, Index: index}); err != nil {
		return "", false, err
	}
	inserted = true
	if _, err := d.worker.FPDFPage_RemoveObject(&requests.FPDFPage_RemoveObject{Page: page, PageObject: ref}); err != nil {
		return "", false, err
	}
	_, err = d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: ref})
	return obj, true, err
}

// OriginalTextAt returns the starting values for the text object under point.
func OriginalTextAt(ctx context.Context, doc Doc, index int, point Point) (TextEdit, error) {
	d, ok := doc.(*pdfDoc)
	if !ok {
		return TextEdit{}, errors.New("pdf: text editing requires a PDFium document")
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return TextEdit{}, err
	}
	defer release()
	g, err := d.geometry(index)
	if err != nil {
		return TextEdit{}, err
	}
	page := d.page(index)
	object, _, err := d.textObjectAt(page, g.toPDF(point))
	if err != nil {
		return TextEdit{}, err
	}
	tp, err := d.worker.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: page})
	if err != nil {
		return TextEdit{}, err
	}
	defer d.worker.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage})
	value, err := d.worker.FPDFTextObj_GetText(&requests.FPDFTextObj_GetText{PageObject: object, TextPage: tp.TextPage})
	if err != nil {
		return TextEdit{}, err
	}
	size, err := d.worker.FPDFTextObj_GetFontSize(&requests.FPDFTextObj_GetFontSize{PageObject: object})
	if err != nil {
		return TextEdit{}, err
	}
	fill, err := d.worker.FPDFPageObj_GetFillColor(&requests.FPDFPageObj_GetFillColor{PageObject: object})
	if err != nil {
		return TextEdit{}, err
	}
	c := fill.FillColor
	return TextEdit{value.Text, float64(size.FontSize), [3]uint8{uint8(c.R), uint8(c.G), uint8(c.B)}}, ctx.Err()
}

func (d *pdfDoc) tryOriginalFont(page requests.Page, ref references.FPDF_PAGEOBJECT, text string) bool {
	if _, err := d.worker.FPDFText_SetText(&requests.FPDFText_SetText{PageObject: ref, Text: text}); err != nil {
		return false
	}
	tp, err := d.worker.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: page})
	if err != nil {
		return false
	}
	defer d.worker.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage})
	encoded, err := d.worker.FPDFTextObj_GetText(&requests.FPDFTextObj_GetText{PageObject: ref, TextPage: tp.TextPage})
	return err == nil && encoded.Text == text
}
