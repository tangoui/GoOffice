package pptx

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/qr"
)

// CodePNG renders a scannable Code 128 symbol or QR Code with a quiet zone.
func CodePNG(content string, matrix bool) ([]byte, error) {
	var mark barcode.Barcode
	var err error
	if matrix {
		mark, err = qr.Encode(content, qr.M, qr.Auto)
	} else {
		mark, err = code128.Encode(content)
	}
	if err != nil {
		return nil, err
	}
	pixelsPerModule := 4
	if !matrix {
		pixelsPerModule = 2
	}
	width := mark.Bounds().Dx() * pixelsPerModule
	height, quiet := 84, 10*pixelsPerModule
	if matrix {
		height, quiet = width, 4*pixelsPerModule
	}
	mark, err = barcode.Scale(mark, width, height)
	if err != nil {
		return nil, err
	}
	result := image.NewGray(image.Rect(0, 0, width+2*quiet, height+2*quiet))
	draw.Draw(result, result.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(result, image.Rect(quiet, quiet, quiet+width, quiet+height), mark, mark.Bounds().Min, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, result); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}
