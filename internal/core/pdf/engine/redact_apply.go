package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// ApplyRedactions returns a full rewrite of doc with the supplied displayed-page
// regions removed. Editing a separate copy keeps doc usable if a rewrite fails.
func ApplyRedactions(ctx context.Context, doc Doc, regions map[int][]Rect) ([]byte, error) {
	src, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: redaction requires a PDFium document")
	}
	if len(regions) == 0 {
		return nil, errors.New("pdf: no redaction regions")
	}
	copyDoc, err := src.engine.OpenBytes(ctx, src.source, src.password)
	if err != nil {
		return nil, err
	}
	defer copyDoc.Close()
	d := copyDoc.(*pdfDoc)
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	for page := range regions {
		if err := d.validatePage(page); err != nil {
			return nil, err
		}
	}
	for page := range d.count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if rects := regions[page]; len(rects) != 0 {
			if err := d.redactPage(ctx, page, rects); err != nil {
				return nil, fmt.Errorf("pdf: redact page %d: %w", page+1, err)
			}
		}
	}
	var raw bytes.Buffer
	if _, err := d.worker.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{
		Flags: requests.SaveFlagNoIncremental, Document: d.ref, FileWriter: &raw,
	}); err != nil {
		return nil, err
	}

	conf := model.NewStatelessConfiguration()
	conf.UserPW, conf.OwnerPW = d.password, d.password
	parsed, err := api.ReadContext(ctx, bytes.NewReader(raw.Bytes()), conf)
	if err != nil {
		return nil, err
	}
	if err := parsed.EnsurePageCount(); err != nil {
		return nil, err
	}
	// Prune unused page resources before the writer walks reachable objects.
	if err := parsed.ConsolidatePageResources(); err != nil {
		return nil, err
	}
	var result bytes.Buffer
	if err := api.WriteContext(ctx, parsed, &result); err != nil {
		return nil, err
	}
	return result.Bytes(), ctx.Err()
}

func overlaps(a, b Rect) bool {
	return a.Min.X < b.Max.X && a.Max.X > b.Min.X && a.Min.Y < b.Max.Y && a.Max.Y > b.Min.Y
}

func encloses(outer, inner Rect) bool {
	return outer.Min.X <= inner.Min.X && outer.Max.X >= inner.Max.X &&
		outer.Min.Y <= inner.Min.Y && outer.Max.Y >= inner.Max.Y
}

func (d *pdfDoc) redactPage(ctx context.Context, index int, displayRects []Rect) error {
	g, err := d.geometry(index)
	if err != nil {
		return err
	}
	rects := make([]Rect, 0, len(displayRects))
	for _, r := range displayRects {
		if r.empty() || math.IsNaN(r.Min.X+r.Min.Y+r.Max.X+r.Max.Y) ||
			math.IsInf(r.Min.X+r.Min.Y+r.Max.X+r.Max.Y, 0) {
			return errors.New("invalid redaction rectangle")
		}
		rects = append(rects, normalizedRect(g.toPDF(r.Min), g.toPDF(r.Max)))
	}
	page := d.page(index)
	objectCount, err := d.worker.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return err
	}
	for i := objectCount.Count - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := d.redactPageObject(ctx, page, i, rects); err != nil {
			return err
		}
	}
	if err := d.redactPageAnnots(page, rects); err != nil {
		return err
	}
	for _, r := range rects {
		if err := d.insertRedactionCover(page, r); err != nil {
			return err
		}
	}
	_, err = d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page})
	return err
}

func (d *pdfDoc) redactPageObject(ctx context.Context, page requests.Page, index int, rects []Rect) error {
	obj, err := d.worker.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: index})
	if err != nil {
		return err
	}
	bounds, err := d.worker.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: obj.PageObject})
	if err != nil {
		return err
	}
	r := normalizedRect(Point{float64(bounds.Left), float64(bounds.Bottom)}, Point{float64(bounds.Right), float64(bounds.Top)})
	if !slices.ContainsFunc(rects, func(mark Rect) bool { return overlaps(mark, r) }) {
		return nil
	}
	typ, err := d.worker.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: obj.PageObject})
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(rects, func(mark Rect) bool { return encloses(mark, r) }) {
		switch typ.Type {
		case enums.FPDF_PAGEOBJ_IMAGE:
			return d.redactImage(ctx, obj.PageObject, rects)
		case enums.FPDF_PAGEOBJ_PATH:
			if err := d.clipRedactPath(page, index, obj.PageObject, r, rects); err != nil {
				return err
			}
		case enums.FPDF_PAGEOBJ_TEXT:
			// A text-showing operation can cover multiple characters.
		default:
			return fmt.Errorf("a complex graphic crosses the redaction boundary (object type %d)", typ.Type)
		}
	}
	if _, err := d.worker.FPDFPage_RemoveObject(&requests.FPDFPage_RemoveObject{Page: page, PageObject: obj.PageObject}); err != nil {
		return err
	}
	_, err = d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: obj.PageObject})
	return err
}

func (d *pdfDoc) redactPageAnnots(page requests.Page, rects []Rect) error {
	count, err := d.worker.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: page})
	if err != nil {
		return err
	}
	for i := count.Count - 1; i >= 0; i-- {
		annot, err := d.worker.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: page, Index: i})
		if err != nil {
			return err
		}
		b, err := d.worker.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: annot.Annotation})
		d.worker.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: annot.Annotation})
		if err != nil {
			return err
		}
		r := normalizedRect(Point{float64(b.Rect.Left), float64(b.Rect.Bottom)}, Point{float64(b.Rect.Right), float64(b.Rect.Top)})
		if slices.ContainsFunc(rects, func(mark Rect) bool { return overlaps(mark, r) }) {
			if _, err := d.worker.FPDFPage_RemoveAnnot(&requests.FPDFPage_RemoveAnnot{Page: page, Index: i}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *pdfDoc) insertRedactionCover(page requests.Page, r Rect) error {
	return d.insertPDFCover(page, r, structs.FPDF_COLOR{A: 255})
}

func (d *pdfDoc) insertPDFCover(page requests.Page, r Rect, color structs.FPDF_COLOR) error {
	cover, err := d.worker.FPDFPageObj_CreateNewRect(&requests.FPDFPageObj_CreateNewRect{
		X: float32(r.Min.X), Y: float32(r.Min.Y),
		W: float32(r.Max.X - r.Min.X), H: float32(r.Max.Y - r.Min.Y),
	})
	if err != nil {
		return err
	}
	transferred := false
	defer func() {
		if !transferred {
			d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: cover.PageObject})
		}
	}()
	if _, err := d.worker.FPDFPageObj_SetFillColor(&requests.FPDFPageObj_SetFillColor{
		PageObject: cover.PageObject, FillColor: color,
	}); err != nil {
		return err
	}
	if _, err := d.worker.FPDFPath_SetDrawMode(&requests.FPDFPath_SetDrawMode{
		PageObject: cover.PageObject, FillMode: enums.FPDF_FILLMODE_WINDING,
	}); err != nil {
		return err
	}
	_, err = d.worker.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: cover.PageObject})
	transferred = err == nil
	return err
}
