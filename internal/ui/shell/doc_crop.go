package shell

import (
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/ui/widget"
)

func wordCropBounds(src image.Rectangle, edges [4]int) image.Rectangle {
	scale := func(value, size int) int {
		return int(math.Round(float64(value) * float64(size) / 100000))
	}
	r := image.Rect(src.Min.X+scale(edges[0], src.Dx()), src.Min.Y+scale(edges[1], src.Dy()),
		src.Max.X-scale(edges[2], src.Dx()), src.Max.Y-scale(edges[3], src.Dy()))
	return r.Intersect(src)
}

func (s *Shell) drawWordCrop(c *ui.Context, v *wordDocument) {
	p := &v.insert
	widget.Dialog(c, &widget.DialogSpec{
		Title: "裁剪", Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				for index, label := range []string{"左（%）", "上（%）", "右（%）", "下（%）"} {
					wordTextField(c, label, &p.cropValues[index])
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			if p.image == nil {
				return true
			}
			var crop [4]int
			for i, value := range p.cropValues {
				f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil || math.IsNaN(f) || f < 0 || f >= 100 {
					widget.Toast("请输入 0 到 100 之间的裁剪比例")
					return false
				}
				crop[i] = int(math.Round(f * 1000))
			}
			if crop[0]+crop[2] >= 100000 || crop[1]+crop[3] >= 100000 {
				widget.Toast("每个方向必须保留一部分图片")
				return false
			}
			p.image = v.editor.UpdateImage(p.image, func(im *docx.Image) { im.Crop = crop })
			s.wordChanged(v)
			return true
		},
	}, &p.cropOpen)
}
