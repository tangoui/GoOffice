package docx

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/qr"
)

// BarcodePNG encodes Code 128 or QR with a white quiet zone for scanning.
func BarcodePNG(text string, isQR bool) ([]byte, error) {
	if text == "" || len(text) > 1024 {
		return nil, errors.New("empty or oversized barcode payload")
	}
	var code barcode.Barcode
	var err error
	if isQR {
		code, err = qr.Encode(text, qr.M, qr.Auto)
	} else {
		for _, c := range text {
			if c < 32 || c > 126 {
				return nil, errors.New("Code 128 needs printable ASCII")
			}
		}
		code, err = code128.Encode(text)
	}
	if err != nil {
		return nil, err
	}
	moduleWidth := code.Bounds().Dx()
	scale, quiet, height := 4, 16, moduleWidth*4
	if !isQR {
		scale, quiet, height = 3, 30, 96
	}
	width := moduleWidth * scale
	scaled, err := barcode.Scale(code, width, height)
	if err != nil {
		return nil, err
	}
	canvas := image.NewGray(image.Rect(0, 0, width+quiet*2, height+quiet*2))
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(quiet, quiet, quiet+width, quiet+height), scaled, scaled.Bounds().Min, draw.Src)
	var out bytes.Buffer
	if err := png.Encode(&out, canvas); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
