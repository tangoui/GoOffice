package shell

import "onepage-office/internal/core/sheet"

func xlsFidelityPages(book *sheet.Workbook) []xlsPrintPage {
	var pages []xlsPrintPage
	for _, ws := range book.Sheets() {
		if !book.SheetVisible(ws.Name()) {
			continue
		}
		settings := ws.PrintSettings()
		regions := settings.Areas
		if len(regions) == 0 {
			rows, cols := ws.Bounds()
			if rows == 0 || cols == 0 {
				continue
			}
			regions = []sheet.Range{xlsRange(0, 0, rows-1, cols-1)}
		}
		setup := xlsFidelityPageSetup(settings)
		for _, region := range regions {
			for _, page := range paginateXLSRegion(ws, region, setup) {
				page.book = book
				pages = append(pages, page)
			}
		}
	}
	return pages
}

func xlsFidelityPageSetup(settings sheet.PrintSettings) xlsPageSetup {
	w, h := xlsPaperSize(settings.PaperSize)
	if settings.Landscape {
		w, h = h, w
	}
	m := settings.Margins
	setup := xlsPageSetup{
		width: w, height: h, scale: 1,
		left: float32(m.Left * 96), top: float32(m.Top * 96),
		right: float32(m.Right * 96), bottom: float32(m.Bottom * 96),
		grid: settings.Grid, headers: settings.Headings, gray: settings.BlackAndWhite,
		centerX: settings.CenterX, centerY: settings.CenterY, overThenDown: settings.OverThenDown,
		titleRows: settings.TitleRows, titleColumns: settings.TitleColumns,
	}
	if settings.Fit {
		setup.fitCols, setup.fitRows = settings.FitWidth, settings.FitHeight
	} else {
		if settings.Scale >= 10 && settings.Scale <= 400 {
			setup.scale = float32(settings.Scale) / 100
		}
		setup.rowBreaks, setup.columnBreaks = settings.RowBreaks, settings.ColumnBreaks
	}
	return setup
}

// XLSX uses printer paper IDs. Undefined sizes use A4, the default of
// the LibreOffice configuration used to produce the corpus references.
func xlsPaperSize(id int) (float32, float32) {
	switch id {
	case 1, 2, 18:
		return 816, 1056
	case 3, 17:
		return 1056, 1632
	case 4:
		return 1632, 1056
	case 5:
		return 816, 1344
	case 8:
		return 1123, 1587
	case 11:
		return 559, 794
	case 12:
		return 945, 1334
	case 13:
		return 665, 945
	default:
		return 794, 1123
	}
}
