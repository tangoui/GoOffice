package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

const (
	catalogMark   = "OnePageCatalog"
	catalogWidth  = 595.28
	catalogHeight = 841.89
	catalogRows   = 33
)

type pdfCatalogEntry struct {
	title string
	page  int
	depth int
}

// WritePDFCatalog generates, refreshes or removes linked contents pages.
func WritePDFCatalog(ctx context.Context, doc Doc, operation, title, pageLabel string) ([]byte, error) {
	src, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: catalog requires a PDFium document")
	}
	marked, err := src.catalogPages(ctx)
	if err != nil {
		return nil, err
	}
	switch operation {
	case "generate":
		if len(marked) != 0 {
			return nil, errors.New("pdf: catalog already exists")
		}
	case "update", "delete":
		if len(marked) == 0 {
			return nil, errors.New("pdf: catalog not found")
		}
	default:
		return nil, errors.New("pdf: invalid catalog operation")
	}
	if len(marked) >= doc.PageCount() {
		return nil, errors.New("pdf: catalog would remove every page")
	}
	var entries []pdfCatalogEntry
	if operation != "delete" {
		title = limitCatalogText(title)
		if title == "" {
			return nil, errors.New("pdf: catalog title is empty")
		}
		entries, err = collectCatalogEntries(ctx, doc, marked, pageLabel)
		if err != nil {
			return nil, err
		}
	}
	pages := (len(entries) + catalogRows - 1) / catalogRows
	data, err := withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		for i := len(marked) - 1; i >= 0; i-- {
			if _, err := d.worker.FPDFPage_Delete(&requests.FPDFPage_Delete{Document: d.ref, PageIndex: marked[i]}); err != nil {
				return err
			}
		}
		if pages == 0 {
			return nil
		}
		var fontText strings.Builder
		fontText.WriteString(title)
		fontText.WriteString("0123456789")
		for _, entry := range entries {
			fontText.WriteString(entry.title)
		}
		font, err := d.loadFallbackFont(fontText.String())
		if err != nil {
			return err
		}
		defer d.worker.FPDFFont_Close(&requests.FPDFFont_Close{Font: font})
		for i := range pages {
			rows := entries[i*catalogRows : min((i+1)*catalogRows, len(entries))]
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := d.insertCatalogPage(i, pages, font, title, rows); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || pages == 0 {
		return data, err
	}
	return linkCatalog(ctx, src.password, data, pages, entries)
}

func (d *pdfDoc) catalogPages(ctx context.Context) ([]int, error) {
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	var out []int
	for i := range d.count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page := d.page(i)
		count, err := d.worker.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
		if err != nil {
			return nil, err
		}
		if count.Count == 0 {
			continue
		}
		first, err := d.worker.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: 0})
		if err != nil {
			return nil, err
		}
		marks, err := d.worker.FPDFPageObj_CountMarks(&requests.FPDFPageObj_CountMarks{PageObject: first.PageObject})
		if err != nil {
			return nil, err
		}
		for j := range marks.Count {
			mark, err := d.worker.FPDFPageObj_GetMark(&requests.FPDFPageObj_GetMark{PageObject: first.PageObject, Index: uint64(j)})
			if err != nil {
				return nil, err
			}
			name, err := d.worker.FPDFPageObjMark_GetName(&requests.FPDFPageObjMark_GetName{PageObjectMark: mark.Mark})
			if err != nil {
				return nil, err
			}
			if name.Name == catalogMark {
				out = append(out, i)
				break
			}
		}
	}
	return out, nil
}

func collectCatalogEntries(ctx context.Context, doc Doc, marked []int, pageLabel string) ([]pdfCatalogEntry, error) {
	var out []pdfCatalogEntry
	var appendOutline func([]OutlineItem, int)
	appendOutline = func(items []OutlineItem, depth int) {
		for _, item := range items {
			idx, generated := slices.BinarySearch(marked, item.Page)
			if name := limitCatalogText(item.Title); name != "" && !generated && item.Page >= 0 && item.Page < doc.PageCount() {
				out = append(out, pdfCatalogEntry{title: name, page: item.Page - idx, depth: depth})
			}
			appendOutline(item.Children, depth+1)
		}
	}
	appendOutline(doc.Outline(), 0)
	if len(out) != 0 {
		return out, nil
	}
	for i := range doc.PageCount() {
		idx, generated := slices.BinarySearch(marked, i)
		if generated {
			continue
		}
		page, err := doc.Text(ctx, i)
		if err != nil {
			return nil, err
		}
		name := ""
		for line := range strings.SplitSeq(string(page.Runes), "\n") {
			if name = limitCatalogText(line); name != "" {
				break
			}
		}
		if name == "" {
			name = fmt.Sprintf(pageLabel, i-idx+1)
		}
		out = append(out, pdfCatalogEntry{title: name, page: i - idx})
	}
	return out, nil
}

func limitCatalogText(value string) string {
	text := []rune(strings.Join(strings.Fields(strings.ReplaceAll(value, "\x00", "")), " "))
	if len(text) > 160 {
		return string(text[:159]) + "…"
	}
	return string(text)
}

func (d *pdfDoc) insertCatalogPage(index, pages int, font references.FPDF_FONT, title string, rows []pdfCatalogEntry) error {
	p, err := d.worker.FPDFPage_New(&requests.FPDFPage_New{Document: d.ref, PageIndex: index, Width: catalogWidth, Height: catalogHeight})
	if err != nil {
		return err
	}
	defer d.worker.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: p.Page})
	page := requests.Page{ByReference: &p.Page}
	geom := pageGeometry{width: catalogWidth, height: catalogHeight, right: catalogWidth, top: catalogHeight}
	put := func(text string, bounds Rect) error {
		return d.appendTextRun(page, geom, font, text, bounds, enums.FPDF_TEXTRENDERMODE_FILL)
	}
	if err := put(title, Rect{Min: Point{44, 40}, Max: Point{550, 67}}); err != nil {
		return err
	}
	first, err := d.worker.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: 0})
	if err != nil {
		return err
	}
	if _, err := d.worker.FPDFPageObj_AddMark(&requests.FPDFPageObj_AddMark{PageObject: first.PageObject, Name: catalogMark}); err != nil {
		return err
	}
	for i, entry := range rows {
		top := catalogRowTop(i)
		start := 44 + float64(min(entry.depth, 6))*14
		if err := put(entry.title, Rect{Min: Point{start, top}, Max: Point{490, top + 13}}); err != nil {
			return err
		}
		if err := put(fmt.Sprint(pages+entry.page+1), Rect{Min: Point{514, top}, Max: Point{552, top + 13}}); err != nil {
			return err
		}
	}
	_, err = d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page})
	return err
}

func catalogRowTop(i int) float64 {
	return 91 + 22*float64(i)
}

func linkCatalog(ctx context.Context, password string, content []byte, pages int, rows []pdfCatalogEntry) ([]byte, error) {
	conf := model.NewStatelessConfiguration()
	conf.OwnerPW, conf.UserPW = password, password
	pdf, err := api.ReadContext(ctx, bytes.NewReader(content), conf)
	if err != nil {
		return nil, err
	}
	if err := pdf.EnsurePageCount(); err != nil {
		return nil, err
	}
	for page := range pages {
		group := rows[page*catalogRows : min((page+1)*catalogRows, len(rows))]
		dict, source, _, err := pdf.PageDict(ctx, page+1, false)
		if err != nil {
			return nil, err
		}
		annots := make(types.Array, 0, len(group))
		for i, row := range group {
			_, dest, _, err := pdf.PageDict(ctx, pages+row.page+1, false)
			if err != nil {
				return nil, err
			}
			top := catalogRowTop(i)
			link, err := pdf.IndRefForNewObject(types.Dict{
				"Type": types.Name("Annot"), "Subtype": types.Name("Link"), "P": *source,
				"Rect":   pdfArray(42, catalogHeight-top-18, 553, catalogHeight-top+3),
				"Border": pdfArray(0, 0, 0), "Dest": types.Array{*dest, types.Name("Fit")},
			})
			if err != nil {
				return nil, err
			}
			annots = append(annots, *link)
		}
		dict["Annots"] = annots
	}
	var out bytes.Buffer
	err = api.WriteContext(ctx, pdf, &out)
	return out.Bytes(), err
}
