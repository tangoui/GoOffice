package engine

import (
	"context"
	"errors"
)

var errPending = errors.New("pdf: operation pending")

func (d *pdfDoc) Text(context.Context, int) (PageText, error)              { return PageText{}, errPending }
func (d *pdfDoc) Search(context.Context, string, SearchOpt) ([]Hit, error) { return nil, errPending }
func (d *pdfDoc) Annotations(context.Context, int) ([]Annot, error)        { return nil, errPending }
func (d *pdfDoc) AddAnnot(context.Context, int, Annot) (string, error)     { return "", errPending }
func (d *pdfDoc) UpdateAnnot(context.Context, int, Annot) error            { return errPending }
func (d *pdfDoc) DeleteAnnot(context.Context, int, string) error           { return errPending }
func (d *pdfDoc) Save(context.Context, string) error                       { return errPending }
