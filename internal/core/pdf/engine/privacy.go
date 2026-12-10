package engine

import (
	"bytes"
	"context"
	"errors"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// PrivacyOptions selects the information to remove from a rewritten PDF.
type PrivacyOptions struct {
	Metadata, Annotations, Hidden, Attachments, Actions, ExternalLinks bool
	allLinks                                                           bool
}

// DeletePDFLinks removes internal and external link annotations across the document.
func DeletePDFLinks(ctx context.Context, doc Doc) ([]byte, error) {
	return CleanPrivacy(ctx, doc, PrivacyOptions{allLinks: true})
}

func CleanPrivacy(ctx context.Context, doc Doc, opt PrivacyOptions) ([]byte, error) {
	src, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: privacy cleanup requires a PDFium document")
	}
	conf := model.NewStatelessConfiguration()
	conf.UserPW, conf.OwnerPW = src.password, src.password
	m, err := api.ReadValidateAndOptimize(ctx, bytes.NewReader(src.source), conf, nil)
	if err != nil {
		return nil, err
	}
	catalog, err := m.Catalog()
	if err != nil {
		return nil, err
	}
	if opt.Hidden {
		layers, err := optionalLayerVisibility(m, catalog["OCProperties"])
		if err != nil {
			return nil, err
		}
		data, err := removeInvisibleText(ctx, doc, layers)
		if err != nil {
			return nil, err
		}
		m, err = api.ReadValidateAndOptimize(ctx, bytes.NewReader(data), conf, nil)
		if err != nil {
			return nil, err
		}
		catalog, err = m.Catalog()
		if err != nil {
			return nil, err
		}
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

func removeInvisibleText(ctx context.Context, doc Doc, layers map[string]bool) ([]byte, error) {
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
				remove, err := d.hiddenLayerObject(ref, layers)
				if err != nil {
					return err
				}
				if !remove && kind.Type == enums.FPDF_PAGEOBJ_TEXT {
					mode, err := d.worker.FPDFTextObj_GetTextRenderMode(&requests.FPDFTextObj_GetTextRenderMode{PageObject: ref})
					if err != nil {
						return err
					}
					remove = mode.TextRenderMode == enums.FPDF_TEXTRENDERMODE_INVISIBLE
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
	if !opt.Annotations && !opt.ExternalLinks && !opt.Attachments && !opt.allLinks {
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
		case opt.allLinks && kind != nil && *kind == "Link":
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

func optionalLayerVisibility(m *model.Context, object types.Object) (map[string]bool, error) {
	if object == nil {
		return nil, nil
	}
	for _, entry := range m.Table {
		if stream, ok := entry.Object.(types.StreamDict); ok && stream.Dict["OC"] != nil {
			return nil, errors.New("此 PDF 的可选内容图层使用 XObject 控制，当前无法安全清理")
		}
	}
	props, err := m.DereferenceDict(object)
	if err != nil {
		return nil, err
	}
	d, err := m.DereferenceDict(props["D"])
	if err != nil {
		return nil, err
	}
	if d["AS"] != nil || d["Configs"] != nil || props["Configs"] != nil {
		return nil, errors.New("此 PDF 的可选内容图层有多种配置，当前无法安全清理")
	}
	base := d.NameEntry("BaseState")
	on := base == nil || *base == "ON"
	if base != nil && *base != "ON" && *base != "OFF" {
		return nil, errors.New("此 PDF 的可选内容图层没有确定的默认状态")
	}
	groups, err := m.DereferenceArray(props["OCGs"])
	if err != nil {
		return nil, err
	}
	known := make(map[types.IndirectRef]string)
	visible := make(map[string]bool)
	for _, o := range groups {
		ref, ok := o.(types.IndirectRef)
		if !ok {
			return nil, errors.New("PDF 可选内容图层的引用无效")
		}
		group, err := m.DereferenceDict(ref)
		if err != nil {
			return nil, err
		}
		name := (&annotPage{doc: m}).text(group["Name"])
		if _, duplicate := visible[name]; name == "" || duplicate {
			return nil, errors.New("PDF 可选内容图层的名称缺失或重复")
		}
		known[ref], visible[name] = name, on
	}
	for _, setting := range []string{"ON", "OFF"} {
		selected, err := m.DereferenceArray(d[setting])
		if err != nil {
			return nil, err
		}
		for _, item := range selected {
			ref, ok := item.(types.IndirectRef)
			if name := known[ref]; ok && name != "" {
				visible[name] = setting == "ON"
			}
		}
	}
	return visible, nil
}

func (d *pdfDoc) hiddenLayerObject(ref references.FPDF_PAGEOBJECT, layers map[string]bool) (bool, error) {
	if len(layers) == 0 {
		return false, nil
	}
	marks, err := d.worker.FPDFPageObj_CountMarks(&requests.FPDFPageObj_CountMarks{PageObject: ref})
	if err != nil {
		return false, err
	}
	for i := range marks.Count {
		mark, err := d.worker.FPDFPageObj_GetMark(&requests.FPDFPageObj_GetMark{PageObject: ref, Index: uint64(i)})
		if err != nil {
			return false, err
		}
		name, err := d.worker.FPDFPageObjMark_GetName(&requests.FPDFPageObjMark_GetName{PageObjectMark: mark.Mark})
		if err != nil {
			return false, err
		}
		if name.Name != "OC" {
			continue
		}
		group, err := d.worker.FPDFPageObjMark_GetParamStringValue(&requests.FPDFPageObjMark_GetParamStringValue{
			PageObjectMark: mark.Mark, Key: "Name",
		})
		if err != nil {
			return false, errors.New("此 PDF 的可选内容对象无法对应到图层名称")
		}
		if visible, ok := layers[group.Value]; !ok {
			return false, errors.New("此 PDF 的可选内容对象属于未知图层")
		} else if !visible {
			return true, nil
		}
	}
	return false, nil
}
