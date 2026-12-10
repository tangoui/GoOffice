package ops

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"slices"

	"onepage-office/internal/core/pdf/atomicfile"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/image/draw"
)

type CompressionProfile int

const (
	HighQuality CompressionProfile = iota
	Balanced
	Smallest
)

func CompressImages(ctx context.Context, in, out string, profile CompressionProfile) (int64, int64, error) {
	profiles := [...]struct{ longest, quality int }{{1800, 90}, {1200, 78}, {600, 62}}
	if profile < HighQuality || profile > Smallest {
		return 0, 0, errors.New("pdf: unknown image compression profile")
	}
	inFile, err := os.Open(in)
	if err != nil {
		return 0, 0, err
	}
	defer inFile.Close()
	info, err := inFile.Stat()
	if err != nil {
		return 0, 0, err
	}
	conf := pageConfigWithPassword(ctx)
	m, err := api.ReadValidateAndOptimize(ctx, inFile, conf, nil)
	if err != nil {
		return 0, 0, err
	}
	if err := inFile.Close(); err != nil {
		return 0, 0, err
	}
	longest, quality := profiles[profile].longest, profiles[profile].quality
	var ids []int
	for id := range m.Table {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	changed := false
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		e := m.Table[id]
		sd, ok := e.Object.(types.StreamDict)
		if !ok || sd.Subtype() == nil || *sd.Subtype() != "Image" || sd.Dict["Mask"] != nil || sd.Dict["SMask"] != nil ||
			sd.Dict["ImageMask"] == types.Boolean(true) || sd.Dict["OC"] != nil {
			continue
		}
		w, h := sd.IntEntry("Width"), sd.IntEntry("Height")
		if w == nil || h == nil || max(*w, *h) <= longest {
			continue
		}
		img, err := pdfcpu.ExtractImage(ctx, m, &sd, false, "", id, false)
		if err != nil {
			return 0, 0, err
		}
		if img == nil || img.Reader == nil {
			continue
		}
		src, _, err := image.Decode(img)
		if err != nil {
			continue
		}
		bounds := src.Bounds()
		largest := max(bounds.Dx(), bounds.Dy())
		dw, dh := max(1, bounds.Dx()*longest/largest), max(1, bounds.Dy()*longest/largest)
		dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, draw.Src, nil)
		var encoded bytes.Buffer
		if dst.Opaque() {
			err = jpeg.Encode(&encoded, dst, &jpeg.Options{Quality: quality})
		} else {
			err = png.Encode(&encoded, dst)
		}
		if err != nil {
			return 0, 0, err
		}
		replacement, _, _, err := model.CreateImageStreamDict(m.XRefTable, &encoded)
		if err != nil {
			return 0, 0, err
		}
		if interpolate := sd.Dict["Interpolate"]; interpolate != nil {
			replacement.Dict["Interpolate"] = interpolate
		}
		e.Object = *replacement
		changed = true
	}
	if !changed {
		return Compress(ctx, in, out)
	}
	var current int64
	err = atomicfile.Write(ctx, out, func(w io.Writer) error {
		if err := api.WriteContext(ctx, m, w); err != nil {
			return err
		}
		stat, err := w.(*os.File).Stat()
		if err == nil {
			current = stat.Size()
		}
		return err
	})
	return info.Size(), current, err
}
