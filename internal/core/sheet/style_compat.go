package sheet

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Excelize reads accounting underlines but its style builder only emits
// single and double. Derive a distinct OOXML font and cell format for them.
func (w *Workbook) newCellStyle(style *excelize.Style) (int, error) {
	if style.Font == nil {
		return w.file.NewStyle(style)
	}
	underline := style.Font.Underline
	if underline != "singleAccounting" && underline != "doubleAccounting" {
		return w.file.NewStyle(style)
	}

	font := *style.Font
	font.Underline = strings.TrimSuffix(underline, "Accounting")
	base := *style
	base.Font = &font
	id, err := w.file.NewStyle(&base)
	if err != nil {
		return 0, err
	}
	styles := w.file.Styles
	format := styles.CellXfs.Xf[id]
	fontIndex := 0
	if format.FontID != nil {
		fontIndex = *format.FontID
	}
	stored := *styles.Fonts.Font[fontIndex]
	if stored.U == nil {
		return 0, fmt.Errorf("missing base underline style")
	}
	value := *stored.U
	value.Val = &underline
	stored.U = &value
	fontIndex = len(styles.Fonts.Font)
	for i, candidate := range styles.Fonts.Font {
		if reflect.DeepEqual(candidate, &stored) {
			fontIndex = i
			break
		}
	}
	if fontIndex == len(styles.Fonts.Font) {
		styles.Fonts.Font = append(styles.Fonts.Font, &stored)
		styles.Fonts.Count = len(styles.Fonts.Font)
	}
	format.FontID = &fontIndex
	for i, candidate := range styles.CellXfs.Xf {
		if reflect.DeepEqual(candidate, format) {
			return i, nil
		}
	}
	styles.CellXfs.Xf = append(styles.CellXfs.Xf, format)
	styles.CellXfs.Count = len(styles.CellXfs.Xf)
	return styles.CellXfs.Count - 1, nil
}
