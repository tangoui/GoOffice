package shell

import (
	"math"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

type xlsCustomPrintDialog struct {
	open        bool
	title, name string
	margins     [4]string
	scale       string
}

func (x *xlsDocument) openXLSCustomPrint(title string) {
	ws, _ := x.current()
	settings := ws.PrintSettings()
	m := settings.Margins
	d := xlsCustomPrintDialog{open: true, title: title, name: ws.Name(), scale: strconv.Itoa(max(100, settings.Scale))}
	if settings.Scale >= 10 {
		d.scale = strconv.Itoa(settings.Scale)
	}
	for i, v := range [4]float64{m.Left, m.Top, m.Right, m.Bottom} {
		d.margins[i] = strconv.FormatFloat(v, 'f', -1, 64)
	}
	x.advanced.customPrint = d
}

func (s *Shell) drawXLSCustomPrint(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.customPrint
	if !d.open {
		return
	}
	margins := d.title == "sheet.dropdown.customMargins" || d.title == "word.view.pageSetup"
	scale := d.title == "sheet.dropdown.customPrintScale" || d.title == "word.view.pageSetup"
	xlsAdvancedModal(c, &d.open, i18n.T(d.title), 470, func() {
		ui.Column(c, func() {
			if margins {
				label(c, i18n.T("sheet.dropdown.marginInches"), 13, s.palette().Ink2)
				for i, key := range []string{"word.view.left", "word.view.top", "word.view.right", "word.view.bottom"} {
					ui.Key(c, i, func() { s.xlsAdvancedField(c, i18n.T(key), &d.margins[i], nil) })
				}
			}
			if scale {
				s.xlsAdvancedField(c, i18n.T("sheet.dropdown.scalePercent"), &d.scale, nil)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		op := sheet.SetPrintLayout{Sheet: d.name}
		if margins {
			var values [4]float64
			for i, value := range d.margins {
				v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
					return i18n.Error("word.view.theMarginsMustFitWithinThePaperSize")
				}
				values[i] = v
			}
			op.Margins = &sheet.PrintMargins{Left: values[0], Top: values[1], Right: values[2], Bottom: values[3]}
		}
		if scale {
			v, err := strconv.ParseUint(strings.TrimSpace(strings.TrimSuffix(d.scale, "%")), 10, 16)
			if err != nil || v < 10 || v > 400 {
				return i18n.Error("sheet.dropdown.invalidPrintScale")
			}
			op.Scale, op.FitWidth, op.FitHeight = xlsPtr(uint(v)), xlsPtr(0), xlsPtr(0)
		}
		return x.mutate(op)
	})
}
