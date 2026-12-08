package engine

import (
	"context"
	"errors"
	"github.com/klippa-app/go-pdfium/requests"
	"image"
	"image/draw"
	"math"
)

var errPending = errors.New("pdf: operation pending")

func (d *pdfDoc) Render(ctx context.Context, i int, scale float64, _ RenderOpt) (*image.RGBA, error) {
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	g, err := d.geometry(i)
	if err != nil {
		return nil, err
	}
	r, err := d.worker.RenderPageInPixels(&requests.RenderPageInPixels{Page: d.page(i), Width: int(math.Round(g.width * scale)), Height: int(math.Round(g.height * scale))})
	if err != nil {
		return nil, err
	}
	defer r.Cleanup()
	src := r.Result.RenderedImage
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst, ctx.Err()
}

func (d *pdfDoc) Text(context.Context, int) (PageText, error)              { return PageText{}, errPending }
func (d *pdfDoc) Search(context.Context, string, SearchOpt) ([]Hit, error) { return nil, errPending }
func (d *pdfDoc) Annotations(context.Context, int) ([]Annot, error)        { return nil, errPending }
func (d *pdfDoc) AddAnnot(context.Context, int, Annot) (string, error)     { return "", errPending }
func (d *pdfDoc) UpdateAnnot(context.Context, int, Annot) error            { return errPending }
func (d *pdfDoc) DeleteAnnot(context.Context, int, string) error           { return errPending }
func (d *pdfDoc) Save(context.Context, string) error                       { return errPending }
