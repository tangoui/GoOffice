package engine

import (
	"context"

	"github.com/klippa-app/go-pdfium/requests"
)

type Security struct {
	Encrypted, Print, Copy, Annotate, Edit bool
}

func SecurityOf(doc Doc) Security {
	if doc, ok := doc.(*pdfDoc); ok {
		return doc.security()
	}
	return Security{Print: true, Copy: true, Annotate: true, Edit: true}
}

func (d *pdfDoc) security() Security {
	release, err := d.acquire(context.Background())
	if err != nil {
		return Security{}
	}
	defer release()
	revision, err := d.worker.FPDF_GetSecurityHandlerRevision(&requests.FPDF_GetSecurityHandlerRevision{Document: d.ref})
	if err != nil {
		return Security{}
	}
	flags, err := d.worker.FPDF_GetDocPermissions(&requests.FPDF_GetDocPermissions{Document: d.ref})
	if err != nil {
		return Security{}
	}
	return Security{Encrypted: revision.SecurityHandlerRevision >= 0, Print: flags.PrintDocument,
		Copy: flags.CopyOrExtractText, Annotate: flags.AddOrModifyTextAnnotations, Edit: flags.ModifyContents}
}
