package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/form"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func ReadFillableForm(ctx context.Context, doc Doc) (*form.FormGroup, error) {
	d, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: AcroForm requires a PDFium document")
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return api.ExportForm(ctx, bytes.NewReader(d.source), "", formConfig(d.password))
}

func FillPDFForm(ctx context.Context, doc Doc, values *form.FormGroup) ([]byte, error) {
	d, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: AcroForm requires a PDFium document")
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	data, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = api.FillForm(ctx, bytes.NewReader(d.source), bytes.NewReader(data), &out, formConfig(d.password))
	return out.Bytes(), err
}

func formConfig(password string) *model.Configuration {
	conf := model.NewStatelessConfiguration()
	conf.UserPW, conf.OwnerPW = password, password
	return conf
}

func PDFFormBounds(ctx context.Context, doc Doc) ([][]Rect, error) {
	d, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: AcroForm requires a PDFium document")
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	conf := formConfig(d.password)
	raw, err := api.ReadContext(ctx, bytes.NewReader(d.source), conf)
	if err != nil {
		return nil, err
	}
	raw.PageCount = d.count
	out := make([][]Rect, d.count)
	for i := range out {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page, _, _, err := raw.PageDict(ctx, i+1, false)
		if err != nil {
			return nil, err
		}
		items, err := raw.DereferenceArray(page["Annots"])
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			continue
		}
		g, err := d.geometry(i)
		if err != nil {
			return nil, err
		}
		p := annotPage{doc: raw, g: g}
		for _, item := range items {
			a, err := raw.DereferenceDict(item)
			if err != nil {
				return nil, err
			}
			if p.object(a["Subtype"]) != types.Name("Widget") {
				continue
			}
			if r, ok := p.bounds(p.numbers(a["Rect"])); ok && !r.empty() {
				out[i] = append(out[i], r)
			}
		}
	}
	return out, nil
}
