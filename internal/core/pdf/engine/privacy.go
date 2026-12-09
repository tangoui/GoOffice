package engine

import (
	"bytes"
	"context"
	"errors"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// PrivacyOptions selects the information to remove from a rewritten PDF.
type PrivacyOptions struct {
	Metadata, Annotations, Hidden, Attachments, Actions, ExternalLinks bool
}

func CleanPrivacy(ctx context.Context, doc Doc, opt PrivacyOptions) ([]byte, error) {
	src, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: privacy cleanup requires a PDFium document")
	}
	conf := model.NewStatelessConfiguration()
	conf.UserPW, conf.OwnerPW = src.password, src.password
	data := src.source
	if opt.Hidden {
		var err error
		data, err = removeInvisibleText(ctx, doc)
		if err != nil {
			return nil, err
		}
	}
	m, err := api.ReadValidateAndOptimize(ctx, bytes.NewReader(data), conf, nil)
	if err != nil {
		return nil, err
	}
	catalog, err := m.Catalog()
	if err != nil {
		return nil, err
	}
	if opt.Hidden && catalog["OCProperties"] != nil {
		return nil, errors.New("此 PDF 使用可选内容图层，无法确认已安全移除所有隐藏内容")
	}
	names, err := m.DereferenceDict(catalog["Names"])
	if err != nil {
		return nil, err
	}
	if opt.Metadata {
		m.Info = nil
	}
	if opt.Attachments {
		delete(names, "EmbeddedFiles")
	}
	if opt.Actions {
		delete(names, "JavaScript")
		delete(catalog, "OpenAction")
	}
	if err := m.EnsurePageCount(); err != nil {
		return nil, err
	}
	for i := 1; i <= m.PageCount; i++ {
		page, _, _, err := m.PageDict(ctx, i, false)
		if err != nil {
			return nil, err
		}
		if err := cleanPageAnnots(m, page, opt); err != nil {
			return nil, err
		}
	}
	for _, entry := range m.Table {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := cleanPrivacyObject(m, entry.Object, opt, 0); err != nil {
			return nil, err
		}
	}
	var dst bytes.Buffer
	if err := api.WriteContext(ctx, m, &dst); err != nil {
		return nil, err
	}
	return dst.Bytes(), ctx.Err()
}

func removeInvisibleText(ctx context.Context, doc Doc) ([]byte, error) {
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		for i := range d.count {
			if err := ctx.Err(); err != nil {
				return err
			}
			page := d.page(i)
			count, err := d.worker.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
			if err != nil {
				return err
			}
			changed := false
			for j := count.Count - 1; j >= 0; j-- {
				obj, err := d.worker.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: j})
				if err != nil {
					return err
				}
				ref := obj.PageObject
				kind, err := d.worker.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: ref})
				if err != nil {
					return err
				}
				if kind.Type != enums.FPDF_PAGEOBJ_TEXT {
					continue
				}
				mode, err := d.worker.FPDFTextObj_GetTextRenderMode(&requests.FPDFTextObj_GetTextRenderMode{PageObject: ref})
				if err != nil {
					return err
				}
				if mode.TextRenderMode != enums.FPDF_TEXTRENDERMODE_INVISIBLE {
					continue
				}
				if _, err := d.worker.FPDFPage_RemoveObject(&requests.FPDFPage_RemoveObject{Page: page, PageObject: ref}); err != nil {
					return err
				}
				if _, err := d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: ref}); err != nil {
					return err
				}
				changed = true
			}
			if changed {
				if _, err := d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func cleanPageAnnots(m *model.Context, page types.Dict, opt PrivacyOptions) error {
	if !opt.Annotations && !opt.ExternalLinks && !opt.Attachments {
		return nil
	}
	annots, err := m.DereferenceArray(page["Annots"])
	if err != nil {
		return err
	}
	keep := make(types.Array, 0, len(annots))
	for _, obj := range annots {
		a, err := m.DereferenceDict(obj)
		if err != nil {
			return err
		}
		kind := a.NameEntry("Subtype")
		switch {
		case opt.Annotations && kind != nil && *kind != "Widget" && *kind != "Link":
			continue
		case opt.Attachments && kind != nil && *kind == "FileAttachment":
			continue
		case opt.ExternalLinks && kind != nil && *kind == "Link":
			action, err := m.DereferenceDict(a["A"])
			if err != nil {
				return err
			}
			if externalPDFAction(action) {
				continue
			}
		}
		keep = append(keep, obj)
	}
	if len(keep) == 0 {
		delete(page, "Annots")
	} else {
		page["Annots"] = keep
	}
	return nil
}

func externalPDFAction(d types.Dict) bool {
	kind := d.NameEntry("S")
	return kind != nil && (*kind == "URI" || *kind == "GoToR" || *kind == "Launch")
}

func cleanPrivacyObject(m *model.Context, obj types.Object, options PrivacyOptions, depth int) error {
	if err := m.CheckRecursionDepth("privacy cleanup", depth); err != nil {
		return err
	}
	switch o := obj.(type) {
	case types.StreamDict:
		return cleanPrivacyObject(m, o.Dict, options, depth+1)
	case types.Array:
		for _, item := range o {
			if err := cleanPrivacyObject(m, item, options, depth+1); err != nil {
				return err
			}
		}
	case types.Dict:
		if options.Metadata {
			delete(o, "Metadata")
			delete(o, "PieceInfo")
			delete(o, "LastModified")
		}
		if options.Attachments {
			delete(o, "AF")
			delete(o, "EF")
		}
		if options.Actions {
			delete(o, "AA")
		}
		if options.Actions || options.ExternalLinks {
			action, err := m.DereferenceDict(o["A"])
			if err != nil {
				return err
			}
			kind := action.NameEntry("S")
			if options.ExternalLinks && externalPDFAction(action) || options.Actions && kind != nil &&
				(*kind == "JavaScript" || *kind == "SubmitForm" || *kind == "ResetForm" || *kind == "ImportData") {
				delete(o, "A")
			}
		}
		for _, child := range o {
			if err := cleanPrivacyObject(m, child, options, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}
