package shell

import (
	"bytes"
	"image"
	"slices"

	"onepage-office/internal/core/ooxml/docx"
)

func wordImageContour(data []byte, crop [4]int) []docx.ImagePoint {
	picture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	r := wordCropBounds(picture.Bounds(), crop)
	if r.Empty() {
		return nil
	}
	var left, right []docx.ImagePoint
	for y := r.Min.Y; y < r.Max.Y; y += max(1, r.Dy()/64) {
		start, end := r.Max.X, r.Min.X
		for x := r.Min.X; x < r.Max.X; x++ {
			if _, _, _, a := picture.At(x, y).RGBA(); a >= 0x4000 {
				start, end = min(start, x), max(end, x+1)
			}
		}
		if start >= end {
			continue
		}
		row := (y - r.Min.Y) * 21600 / r.Dy()
		left = append(left, docx.ImagePoint{X: (start - r.Min.X) * 21600 / r.Dx(), Y: row})
		right = append(right, docx.ImagePoint{X: (end - r.Min.X) * 21600 / r.Dx(), Y: row})
	}
	if len(left) < 2 {
		return nil
	}
	slices.Reverse(right)
	return append(left, right...)
}
