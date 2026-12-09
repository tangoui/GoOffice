package chart

import (
	"fmt"

	"github.com/xuri/excelize/v2"
)

// Embedded writes a chart and its editable worksheet. relID is the chart's
// package relationship to that worksheet.
func (m Model) Embedded(relID string) (chartXML, xlsx []byte, err error) {
	if err := m.Validate(); err != nil {
		return nil, nil, err
	}
	if len(m.Series)*2 > excelize.MaxColumns {
		return nil, nil, fmt.Errorf("图表数据系列过多")
	}
	book := excelize.NewFile()
	defer book.Close()
	const sheet = "Data"
	if err := book.SetSheetName("Sheet1", sheet); err != nil {
		return nil, nil, err
	}
	refs := make([]Reference, len(m.Series))
	for i, series := range m.Series {
		cols := [2]int{2*i + 1, 2*i + 2}
		categoryColumn, _ := excelize.ColumnNumberToName(cols[0])
		valueColumn, _ := excelize.ColumnNumberToName(cols[1])
		refs[i] = Reference{
			Name:       "Data!$" + valueColumn + "$1",
			Categories: dataFormula(categoryColumn, len(series.Categories)),
			Values:     dataFormula(valueColumn, len(series.Values)),
		}
		nameCell, _ := excelize.CoordinatesToCellName(cols[1], 1)
		if err := book.SetCellStr(sheet, nameCell, series.Name); err != nil {
			return nil, nil, err
		}
		for j, category := range series.Categories {
			cell, err := excelize.CoordinatesToCellName(cols[0], j+2)
			if err != nil {
				return nil, nil, err
			}
			if err := book.SetCellStr(sheet, cell, category); err != nil {
				return nil, nil, err
			}
		}
		for j, value := range series.Values {
			cell, err := excelize.CoordinatesToCellName(cols[1], j+2)
			if err != nil {
				return nil, nil, err
			}
			if err := book.SetCellFloat(sheet, cell, value, -1, 64); err != nil {
				return nil, nil, err
			}
		}
	}
	data, err := book.WriteToBuffer()
	if err != nil {
		return nil, nil, err
	}
	return m.xml(relID, refs), data.Bytes(), nil
}
