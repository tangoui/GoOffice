package engine

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"

	"onepage-office/internal/core/pdf/cache"
	"onepage-office/internal/core/pdf/perftrace"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

const (
	renderCacheBytes = 64 << 20
	renderPixelLimit = 64_000_000
)

func (d *pdfDoc) Render(ctx context.Context, i int, scale float64, opt RenderOpt) (*image.RGBA, error) {
	wait := perftrace.Start(ctx, "pdfium.worker_wait")
	release, err := d.acquire(ctx)
	wait()
	if err != nil {
		return nil, err
	}
	defer release()
	if !positiveFinite(scale) {
		return nil, errors.New("pdf: scale must be positive and finite")
	}
	g, err := d.geometry(i)
	if err != nil {
		return nil, err
	}
	if !positiveFinite(g.width) || !positiveFinite(g.height) {
		return nil, errors.New("pdf: invalid page dimensions")
	}
	cap := renderPixelLimit
	if opt.MaxPixels > 0 {
		cap = min(cap, opt.MaxPixels)
	}
	w, h, scaleQ := renderSize(g.width, g.height, scale, cap)
	clip := opt.PixelClip
	if clip != (image.Rectangle{}) {
		px := opt.PixelSize
		page := image.Rectangle{Max: px}
		if px.X > math.MaxInt32 || px.Y > math.MaxInt32 || clip.Empty() || !clip.In(page) || clip.Dx() > cap/clip.Dy() {
			return nil, errors.New("pdf: invalid pixel clip")
		}
		w, h = px.X, px.Y
	} else if px := opt.PixelSize; px.X > 0 && px.Y > 0 && px.X <= cap/px.Y {
		w, h = px.X, px.Y
	}
	bg := opt.Background
	if bg == (color.NRGBA{}) {
		bg = color.NRGBA{255, 255, 255, 255}
	}
	key := cache.Key{DocID: string(d.ref), Page: i, ScaleQ: scaleQ, Rev: d.revision,
		Width: w, Height: h, Background: bg, Annotations: opt.Annotations, Clip: clip}
	if !opt.SkipCache {
		if img, ok := d.engine.images.Get(key); ok {
			return copyRGBA(img), ctx.Err()
		}
	}
	if clip == (image.Rectangle{}) {
		clip = image.Rect(0, 0, w, h)
	}
	img, err := d.renderBitmap(ctx, i, image.Pt(w, h), clip, bg, opt.Annotations)
	if err != nil {
		return nil, err
	}
	if !opt.SkipCache && len(img.Pix) <= renderCacheBytes {
		d.engine.images.Put(key, copyRGBA(img))
	}
	return img, nil
}

func positiveFinite(v float64) bool {
	return v > 0 && !math.IsInf(v, 0)
}

func renderSize(w, h, scale float64, cap int) (width, height, scaleQ int) {
	// The long edge can itself exceed the cap for very thin pages.
	maxScale := min(math.Sqrt(float64(cap)/w/h), float64(cap)/max(w, h))
	scale = min(scale, maxScale)
	scaleQ = int(min(math.Round(scale*100), float64(math.MaxInt32)))
	if scaleQ > 0 {
		scale = min(float64(scaleQ)/100, maxScale)
	}
	width, height = max(1, int(math.Round(w*scale))), max(1, int(math.Round(h*scale)))
	if int64(width)*int64(height) > int64(cap) {
		width, height = max(1, int(w*scale)), max(1, int(h*scale))
	}
	return width, height, scaleQ
}

func copyRGBA(img *image.RGBA) *image.RGBA {
	return &image.RGBA{Pix: bytes.Clone(img.Pix), Rect: img.Rect, Stride: img.Stride}
}

func (d *pdfDoc) renderBitmap(ctx context.Context, i int, size image.Point, clip image.Rectangle, bg color.NRGBA, annotations bool) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, h := clip.Dx(), clip.Dy()
	bm, err := d.worker.FPDFBitmap_Create(&requests.FPDFBitmap_Create{Width: w, Height: h, Alpha: 1})
	if err != nil {
		return nil, err
	}
	defer d.worker.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: bm.Bitmap})
	flags := enums.FPDF_RENDER_FLAG_REVERSE_BYTE_ORDER
	if annotations {
		flags |= enums.FPDF_RENDER_FLAG_ANNOT
	}
	var fill uint64
	if bg.A == 255 {
		// FillRect writes BGRA. The render flag writes RGBA into the same bitmap.
		fill = 0xff000000 | uint64(bg.B)<<16 | uint64(bg.G)<<8 | uint64(bg.R)
	}
	_, err = d.worker.FPDFBitmap_FillRect(&requests.FPDFBitmap_FillRect{
		Bitmap: bm.Bitmap, Width: w, Height: h, Color: fill,
	})
	if err != nil {
		return nil, err
	}
	raster := perftrace.Start(ctx, "pdfium.raster")
	_, err = d.worker.FPDF_RenderPageBitmap(&requests.FPDF_RenderPageBitmap{
		Bitmap: bm.Bitmap, Page: d.page(i), StartX: -clip.Min.X, StartY: -clip.Min.Y, SizeX: size.X, SizeY: size.Y, Flags: flags,
	})
	raster()
	if err != nil {
		return nil, err
	}
	if annotations {
		if err := d.renderWidgets(i, bm.Bitmap, size, clip.Min, flags); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	defer perftrace.Start(ctx, "pdfium.bitmap_copy")()
	raw, err := d.worker.FPDFBitmap_GetBuffer(&requests.FPDFBitmap_GetBuffer{Bitmap: bm.Bitmap})
	if err != nil {
		return nil, err
	}
	rect := image.Rect(0, 0, w, h)
	if bg.A == 255 {
		return &image.RGBA{Pix: bytes.Clone(raw.Buffer), Stride: w * 4, Rect: rect}, ctx.Err()
	}
	// PDFium's alpha bitmap uses straight alpha. Convert to premultiplied
	// alpha while compositing the requested background.
	out := image.NewRGBA(rect)
	draw.Draw(out, rect, image.NewUniform(bg), image.Point{}, draw.Src)
	draw.Draw(out, rect, &image.NRGBA{Pix: raw.Buffer, Stride: w * 4, Rect: rect}, image.Point{}, draw.Over)
	return out, ctx.Err()
}

func (d *pdfDoc) renderWidgets(i int, bitmap references.FPDF_BITMAP, size, origin image.Point, flags enums.FPDF_RENDER_FLAG) error {
	formType, err := d.worker.FPDF_GetFormType(&requests.FPDF_GetFormType{Document: d.ref})
	if err != nil || formType.FormType != enums.FPDF_FORMTYPE_ACRO_FORM {
		return err
	}
	loaded, err := d.worker.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: d.ref, Index: i})
	if err != nil {
		return err
	}
	defer d.worker.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: loaded.Page})
	page := requests.Page{ByReference: &loaded.Page}
	callbacks := structs.FPDF_FORMFILLINFO{
		FFI_Invalidate:   func(references.FPDF_PAGE, float64, float64, float64, float64) {},
		FFI_SetCursor:    func(enums.FXCT) {},
		FFI_SetTimer:     func(int, func(int)) int { return 0 },
		FFI_KillTimer:    func(int) {},
		FFI_GetLocalTime: func() structs.FPDF_SYSTEMTIME { return structs.FPDF_SYSTEMTIME{} },
		FFI_GetPage: func(_ references.FPDF_DOCUMENT, index int) *references.FPDF_PAGE {
			if index == i {
				return &loaded.Page
			}
			return nil
		},
		FFI_GetRotation:        func(references.FPDF_PAGE) enums.FPDF_PAGE_ROTATION { return 0 },
		FFI_ExecuteNamedAction: func(string) {},
	}
	form, err := d.worker.FPDFDOC_InitFormFillEnvironment(&requests.FPDFDOC_InitFormFillEnvironment{Document: d.ref, FormFillInfo: callbacks})
	if err != nil {
		return err
	}
	defer d.worker.FPDFDOC_ExitFormFillEnvironment(&requests.FPDFDOC_ExitFormFillEnvironment{FormHandle: form.FormHandle})
	if _, err := d.worker.FORM_OnAfterLoadPage(&requests.FORM_OnAfterLoadPage{Page: page, FormHandle: form.FormHandle}); err != nil {
		return err
	}
	defer d.worker.FORM_OnBeforeClosePage(&requests.FORM_OnBeforeClosePage{Page: page, FormHandle: form.FormHandle})
	_, err = d.worker.FPDF_FFLDraw(&requests.FPDF_FFLDraw{Page: page, FormHandle: form.FormHandle, Bitmap: bitmap, StartX: -origin.X, StartY: -origin.Y, SizeX: size.X, SizeY: size.Y, Flags: flags})
	return err
}
