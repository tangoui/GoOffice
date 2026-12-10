package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// CropPDFPages sets each requested page's crop box to the same displayed margins.
func CropPDFPages(ctx context.Context, doc Doc, pages []int, rect Rect) ([]byte, error) {
	if len(pages) == 0 || rect.empty() {
		return nil, errors.New("pdf: select a crop region and page")
	}
	w, h := doc.PageSize(pages[0])
	if w <= 0 || h <= 0 || !encloses(Rect{Max: Point{w, h}}, rect) {
		return nil, errors.New("pdf: crop must be within the page")
	}
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		for _, page := range pages {
			if err := ctx.Err(); err != nil {
				return err
			}
			g, err := d.geometry(page)
			if err != nil {
				return err
			}
			a := g.toPDF(Point{rect.Min.X / w * g.width, rect.Min.Y / h * g.height})
			b := g.toPDF(Point{rect.Max.X / w * g.width, rect.Max.Y / h * g.height})
			r := normalizedRect(a, b)
			if _, err := d.worker.FPDFPage_SetCropBox(&requests.FPDFPage_SetCropBox{
				Page: d.page(page), Left: float32(r.Min.X), Bottom: float32(r.Min.Y),
				Right: float32(r.Max.X), Top: float32(r.Max.Y),
			}); err != nil {
				return fmt.Errorf("pdf: crop page %d: %w", page+1, err)
			}
		}
		return nil
	})
}

// SetPDFBackground places a solid color behind the existing page content.
func SetPDFBackground(ctx context.Context, doc Doc, rgb [3]uint8) ([]byte, error) {
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		for page := range d.count {
			if err := ctx.Err(); err != nil {
				return err
			}
			g, err := d.geometry(page)
			if err != nil {
				return err
			}
			p := d.page(page)
			if err := d.removePageMarks(p, "OnePageBackground"); err != nil {
				return err
			}
			if rgb != [3]uint8{255, 255, 255} {
				err = d.insertRedactPath(p, 0, enums.FPDF_FILLMODE_WINDING, structs.FPDF_COLOR{
					R: uint(rgb[0]), G: uint(rgb[1]), B: uint(rgb[2]), A: 255,
				}, [][]Point{{{g.left, g.bottom}, {g.right, g.bottom}, {g.right, g.top}, {g.left, g.top}}})
				if err != nil {
					return err
				}
				obj, err := d.worker.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: p, Index: 0})
				if err != nil {
					return err
				}
				if _, err := d.worker.FPDFPageObj_AddMark(&requests.FPDFPageObj_AddMark{PageObject: obj.PageObject, Name: "OnePageBackground"}); err != nil {
					return err
				}
			}
			if _, err := d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: d.page(page)}); err != nil {
				return err
			}
		}
		return nil
	})
}

type Watermark struct {
	Text     string
	Color    [3]uint8
	Diagonal bool
	Pages    []int
}

const watermarkMark = "OnePageWatermark"

func SetPDFWatermark(ctx context.Context, doc Doc, opt Watermark) ([]byte, error) {
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		var font references.FPDF_FONT
		if opt.Text != "" {
			var err error
			font, err = d.loadFallbackFont(opt.Text)
			if err != nil {
				return err
			}
			defer d.worker.FPDFFont_Close(&requests.FPDFFont_Close{Font: font})
		}
		pages := opt.Pages
		if len(pages) == 0 {
			pages = make([]int, d.count)
			for i := range pages {
				pages[i] = i
			}
		}
		for _, i := range pages {
			if err := ctx.Err(); err != nil {
				return err
			}
			g, err := d.geometry(i)
			if err != nil {
				return err
			}
			page := d.page(i)
			if err := d.removePageMarks(page, watermarkMark); err != nil {
				return err
			}
			if opt.Text != "" {
				if err := d.addWatermark(page, g, font, opt); err != nil {
					return err
				}
			}
			if _, err := d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (d *pdfDoc) removePageMarks(page requests.Page, name string) error {
	return d.removeMatchingPageMarks(page, func(_ references.FPDF_PAGEOBJECT, tag string) (bool, error) {
		return tag == name || tag == legacyMark(name), nil
	})
}

func (d *pdfDoc) removeMatchingPageMarks(page requests.Page, match func(references.FPDF_PAGEOBJECT, string) (bool, error)) error {
	count, err := d.worker.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return err
	}
	for i := count.Count - 1; i >= 0; i-- {
		obj, err := d.worker.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return err
		}
		ref := obj.PageObject
		marks, err := d.worker.FPDFPageObj_CountMarks(&requests.FPDFPageObj_CountMarks{PageObject: ref})
		if err != nil {
			return err
		}
		for j := range marks.Count {
			mark, err := d.worker.FPDFPageObj_GetMark(&requests.FPDFPageObj_GetMark{PageObject: ref, Index: uint64(j)})
			if err != nil {
				return err
			}
			tag, err := d.worker.FPDFPageObjMark_GetName(&requests.FPDFPageObjMark_GetName{PageObjectMark: mark.Mark})
			if err != nil {
				return err
			}
			remove, err := match(ref, tag.Name)
			if err != nil {
				return err
			}
			if !remove {
				continue
			}
			if _, err := d.worker.FPDFPage_RemoveObject(&requests.FPDFPage_RemoveObject{Page: page, PageObject: ref}); err != nil {
				return err
			}
			if _, err := d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: ref}); err != nil {
				return err
			}
			break
		}
	}
	return nil
}

func (d *pdfDoc) addWatermark(page requests.Page, g pageGeometry, font references.FPDF_FONT, opt Watermark) error {
	obj, err := d.worker.FPDFPageObj_CreateTextObj(&requests.FPDFPageObj_CreateTextObj{
		Document: d.ref, Font: font, FontSize: float32(min(42, g.width/12)),
	})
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
	if _, err := d.worker.FPDFText_SetText(&requests.FPDFText_SetText{PageObject: ref, Text: opt.Text}); err != nil {
		return err
	}
	b, err := d.worker.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: ref})
	if err != nil {
		return err
	}
	angle := 0.0
	if opt.Diagonal {
		angle = -math.Pi / 7
	}
	cs, sn := math.Cos(angle), math.Sin(angle)
	x, y := g.width/2, g.height/2
	x -= float64(b.Right+b.Left) / 2 * cs
	y -= float64(b.Right+b.Left) / 2 * sn
	base := g.toPDF(Point{x, y})
	u := g.toPDF(Point{x + cs, y + sn})
	v := g.toPDF(Point{x + sn, y - cs})
	if _, err := d.worker.FPDFPageObj_SetMatrix(&requests.FPDFPageObj_SetMatrix{PageObject: ref,
		Transform: structs.FPDF_FS_MATRIX{A: float32(u.X - base.X), B: float32(u.Y - base.Y),
			C: float32(v.X - base.X), D: float32(v.Y - base.Y), E: float32(base.X), F: float32(base.Y)},
	}); err != nil {
		return err
	}
	if _, err := d.worker.FPDFPageObj_SetFillColor(&requests.FPDFPageObj_SetFillColor{PageObject: ref,
		FillColor: structs.FPDF_COLOR{R: uint(opt.Color[0]), G: uint(opt.Color[1]), B: uint(opt.Color[2]), A: 33},
	}); err != nil {
		return err
	}
	if _, err := d.worker.FPDFPageObj_AddMark(&requests.FPDFPageObj_AddMark{PageObject: ref, Name: watermarkMark}); err != nil {
		return err
	}
	_, err = d.worker.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: ref})
	inserted = err == nil
	return err
}

// legacyMark 是改名前（GoOffice）写入同一页面标记时用的名字，删除时一并清掉。
func legacyMark(name string) string {
	return strings.Replace(name, "OnePage", "GoOffice", 1)
}
