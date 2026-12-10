package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

const (
	pdfTableMark = "OnePageTable_"
	pdfTableMax  = 50
)

type PDFTable struct {
	ID            string `json:"-"`
	Bounds        Rect   `json:"bounds"`
	Rows, Columns int
	Cells         []PDFTableCell `json:"cells,omitempty"`
}

type PDFTableCell struct {
	Row, Column         int
	RowSpan, ColumnSpan int
	Text, Font, Align   string
	Size                float64
}

func (t PDFTable) groups() ([][]int, error) {
	if t.Rows < 1 || t.Rows > pdfTableMax || t.Columns < 1 || t.Columns > pdfTableMax ||
		len(t.Cells) > t.Rows*t.Columns {
		return nil, errors.New("pdf: invalid table dimensions")
	}
	groups := make([][]int, t.Rows)
	for r := range groups {
		groups[r] = make([]int, t.Columns)
	}
	for i, c := range t.Cells {
		if c.Row < 0 || c.Row >= t.Rows || c.Column < 0 || c.Column >= t.Columns ||
			c.RowSpan < 1 || c.RowSpan > t.Rows-c.Row || c.ColumnSpan < 1 || c.ColumnSpan > t.Columns-c.Column ||
			!pdfTableFontOK(c.Font) || (c.Align != "" && c.Align != "left" && c.Align != "center" && c.Align != "right") ||
			math.IsNaN(c.Size) || c.Size < 0 || c.Size > 96 || len(c.Text) > 8192 {
			return nil, errors.New("pdf: invalid table cell")
		}
		for r := c.Row; r < c.Row+c.RowSpan; r++ {
			for col := c.Column; col < c.Column+c.ColumnSpan; col++ {
				if groups[r][col] != 0 {
					return nil, errors.New("pdf: overlapping table cells")
				}
				groups[r][col] = i + 1
			}
		}
	}
	return groups, nil
}

func (t *PDFTable) SetCell(cell PDFTableCell) error {
	if _, err := t.groups(); err != nil {
		return err
	}
	candidate := *t
	candidate.Cells = make([]PDFTableCell, 0, len(t.Cells)+1)
	for _, old := range t.Cells {
		if old.Row == cell.Row && old.Column == cell.Column {
			continue
		}
		covered := old.Row >= cell.Row && old.Column >= cell.Column &&
			old.Row+old.RowSpan <= cell.Row+cell.RowSpan && old.Column+old.ColumnSpan <= cell.Column+cell.ColumnSpan
		if covered {
			if old.Text != "" {
				if cell.Text != "" {
					cell.Text += "\n"
				}
				cell.Text += old.Text
			}
			continue
		}
		candidate.Cells = append(candidate.Cells, old)
	}
	candidate.Cells = append(candidate.Cells, cell)
	if _, err := candidate.groups(); err != nil {
		return err
	}
	*t = candidate
	return nil
}

// ChangeAxis inserts before or deletes the indexed row or column.
func (t *PDFTable) ChangeAxis(column bool, index int, insert bool) error {
	if _, err := t.groups(); err != nil {
		return err
	}
	size := &t.Rows
	if column {
		size = &t.Columns
	}
	if index < 0 || index > *size || insert && *size == pdfTableMax || !insert && (index == *size || *size == 1) {
		return errors.New("pdf: invalid table row or column")
	}
	cells := make([]PDFTableCell, 0, len(t.Cells))
	for _, c := range t.Cells {
		pos, span := &c.Row, &c.RowSpan
		if column {
			pos, span = &c.Column, &c.ColumnSpan
		}
		if insert {
			if index <= *pos {
				*pos++
			} else if index < *pos+*span {
				*span++
			}
		} else if index < *pos {
			*pos--
		} else if index < *pos+*span {
			*span--
		}
		if *span > 0 {
			cells = append(cells, c)
		}
	}
	if insert {
		*size++
	} else {
		*size--
	}
	t.Cells = cells
	return nil
}

func PDFTables(ctx context.Context, doc Doc, index int) ([]PDFTable, error) {
	d, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: table editing requires a PDFium document")
	}
	if err := d.validatePage(index); err != nil {
		return nil, err
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	page := d.page(index)
	count, err := d.worker.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return nil, err
	}
	var tables []PDFTable
	for i := range count.Count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		obj, err := d.worker.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return nil, err
		}
		marks, err := d.worker.FPDFPageObj_CountMarks(&requests.FPDFPageObj_CountMarks{PageObject: obj.PageObject})
		if err != nil {
			return nil, err
		}
		for j := range marks.Count {
			mark, err := d.worker.FPDFPageObj_GetMark(&requests.FPDFPageObj_GetMark{PageObject: obj.PageObject, Index: uint64(j)})
			if err != nil {
				return nil, err
			}
			name, err := d.worker.FPDFPageObjMark_GetName(&requests.FPDFPageObjMark_GetName{PageObjectMark: mark.Mark})
			if err != nil {
				return nil, err
			}
			id, found := strings.CutPrefix(name.Name, pdfTableMark)
			if !found || !validTableID(id) {
				continue
			}
			raw, err := d.worker.FPDFPageObjMark_GetParamBlobValue(&requests.FPDFPageObjMark_GetParamBlobValue{PageObjectMark: mark.Mark, Key: "Table"})
			if err != nil || len(raw.Value) > 4<<20 {
				continue // Cell text objects have the same tag, but no table data.
			}
			var table PDFTable
			if err := json.Unmarshal(raw.Value, &table); err != nil {
				continue
			}
			if _, err := table.groups(); err != nil {
				continue
			}
			table.ID = id
			tables = append(tables, table)
			break
		}
	}
	return tables, nil
}

func validTableID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 24 && err == nil
}

func WritePDFTable(ctx context.Context, doc Doc, index int, table PDFTable) ([]byte, error) {
	if index < 0 || index >= doc.PageCount() {
		return nil, ErrPage
	}
	w, h := doc.PageSize(index)
	b := table.Bounds
	if b.empty() || !encloses(Rect{Max: Point{w, h}}, b) {
		return nil, errors.New("pdf: invalid table bounds")
	}
	groups, err := table.groups()
	if err != nil {
		return nil, err
	}
	tag := pdfTableMark + table.ID
	updating := table.ID != ""
	if updating {
		if !validTableID(table.ID) {
			return nil, errors.New("pdf: invalid table ID")
		}
	} else {
		var id [12]byte
		if _, err := rand.Read(id[:]); err != nil {
			return nil, err
		}
		tag = pdfTableMark + hex.EncodeToString(id[:])
	}
	data, err := json.Marshal(table)
	if err != nil || len(data) > 4<<20 {
		return nil, errors.New("pdf: table data is too large")
	}
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		page := d.page(index)
		if updating {
			if err := d.removePageMarks(page, tag); err != nil {
				return err
			}
		}
		g, err := d.geometry(index)
		if err != nil {
			return err
		}
		stepX, stepY := (b.Max.X-b.Min.X)/float64(table.Columns), (b.Max.Y-b.Min.Y)/float64(table.Rows)
		if err := d.insertTableRules(page, g, b.Min, stepX, stepY, groups, tag, data); err != nil {
			return err
		}
		fonts := make(map[string]references.FPDF_FONT)
		defer func() {
			for _, font := range fonts {
				d.worker.FPDFFont_Close(&requests.FPDFFont_Close{Font: font})
			}
		}()
		fontText := make(map[string]*strings.Builder)
		for _, cell := range table.Cells {
			if cleanOverlayText(cell.Text) == "" {
				continue
			}
			name := cell.fontName()
			if fontText[name] == nil {
				fontText[name] = new(strings.Builder)
			}
			fontText[name].WriteString(cleanOverlayText(cell.Text))
		}
		for name, text := range fontText {
			font, err := d.loadPDFTableFont(name, text.String())
			if err != nil {
				return err
			}
			fonts[name] = font
		}
		for _, cell := range table.Cells {
			if err := ctx.Err(); err != nil {
				return err
			}
			if cleanOverlayText(cell.Text) == "" {
				continue
			}
			left := b.Min.X + float64(cell.Column)*stepX
			top := b.Min.Y + float64(cell.Row)*stepY
			area := Rect{Point{left, top}, Point{left + float64(cell.ColumnSpan)*stepX, top + float64(cell.RowSpan)*stepY}}
			if err := d.insertTableCell(page, g, fonts[cell.fontName()], area, cell, tag); err != nil {
				return err
			}
		}
		_, err = d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page})
		return err
	})
}

func (c PDFTableCell) fontName() string {
	for _, r := range c.Text {
		if r > 126 {
			return "Noto Sans SC"
		}
	}
	if c.Font == "" {
		return "Noto Sans SC"
	}
	return c.Font
}

func pdfTableFontOK(name string) bool {
	switch name {
	case "", "Noto Sans SC", "Helvetica", "Times-Roman", "Courier":
		return true
	default:
		return false
	}
}

func (d *pdfDoc) loadPDFTableFont(name, text string) (references.FPDF_FONT, error) {
	if name == "Noto Sans SC" {
		return d.loadFallbackFont(text)
	}
	font, err := d.worker.FPDFText_LoadStandardFont(&requests.FPDFText_LoadStandardFont{Document: d.ref, Font: name})
	if err != nil {
		return "", err
	}
	return font.Font, nil
}

func (d *pdfDoc) insertTableRules(page requests.Page, g pageGeometry, origin Point, dx, dy float64, groups [][]int, tag string, data []byte) error {
	rows, cols := len(groups), len(groups[0])
	x := func(c int) float64 { return origin.X + float64(c)*dx }
	y := func(r int) float64 { return origin.Y + float64(r)*dy }
	var rules [][2]Point
	for r := 0; r <= rows; r++ {
		for c := range cols {
			if r == 0 || r == rows || groups[r][c] == 0 || groups[r-1][c] != groups[r][c] {
				rules = append(rules, [2]Point{{x(c), y(r)}, {x(c + 1), y(r)}})
			}
		}
	}
	for c := 0; c <= cols; c++ {
		for r := range rows {
			if c == 0 || c == cols || groups[r][c] == 0 || groups[r][c-1] != groups[r][c] {
				rules = append(rules, [2]Point{{x(c), y(r)}, {x(c), y(r + 1)}})
			}
		}
	}
	ref, err := d.insertPDFRules(page, g, rules)
	if err != nil {
		return err
	}
	mark, err := d.worker.FPDFPageObj_AddMark(&requests.FPDFPageObj_AddMark{PageObject: ref, Name: tag})
	if err != nil {
		return err
	}
	_, err = d.worker.FPDFPageObjMark_SetBlobParam(&requests.FPDFPageObjMark_SetBlobParam{
		Document: d.ref, PageObject: ref, PageObjectMark: mark.Mark, Key: "Table", Value: data,
	})
	return err
}

func (d *pdfDoc) insertTableCell(page requests.Page, g pageGeometry, font references.FPDF_FONT, area Rect, cell PDFTableCell, tag string) error {
	lines := strings.Split(strings.ReplaceAll(cell.Text, "\r\n", "\n"), "\n")
	size := cell.Size
	if size == 0 {
		size = 12
	}
	w, h := area.Max.X-area.Min.X, area.Max.Y-area.Min.Y
	padding := min(3, w/8, h/8)
	size = min(size, (h-2*padding)/float64(len(lines))/1.12)
	for i, line := range lines {
		text := cleanOverlayText(line)
		if text == "" {
			continue
		}
		obj, err := d.worker.FPDFPageObj_CreateTextObj(&requests.FPDFPageObj_CreateTextObj{Document: d.ref, Font: font, FontSize: float32(size)})
		if err != nil {
			return err
		}
		if err := d.placeTableText(page, g, obj.PageObject, text, cell.Align, tag,
			area.Min.X+padding, area.Min.Y+padding+size*(.9+1.12*float64(i)), w-2*padding); err != nil {
			d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: obj.PageObject})
			return err
		}
	}
	return nil
}

func (d *pdfDoc) placeTableText(page requests.Page, g pageGeometry, ref references.FPDF_PAGEOBJECT, text, align, tag string, x, y, available float64) error {
	if _, err := d.worker.FPDFText_SetText(&requests.FPDFText_SetText{PageObject: ref, Text: text}); err != nil {
		return err
	}
	b, err := d.worker.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: ref})
	if err != nil {
		return err
	}
	width := max(1, float64(b.Right-b.Left))
	scale := min(1, available/width)
	space := available - width*scale
	switch align {
	case "center":
		x += space / 2
	case "right":
		x += space
	}
	x -= float64(b.Left) * scale
	p, right, up := g.toPDF(Point{x, y}), g.toPDF(Point{x + scale, y}), g.toPDF(Point{x, y - 1})
	if _, err := d.worker.FPDFPageObj_SetMatrix(&requests.FPDFPageObj_SetMatrix{PageObject: ref, Transform: structs.FPDF_FS_MATRIX{
		A: float32(right.X - p.X), B: float32(right.Y - p.Y), C: float32(up.X - p.X), D: float32(up.Y - p.Y), E: float32(p.X), F: float32(p.Y),
	}}); err != nil {
		return err
	}
	if _, err := d.worker.FPDFPageObj_AddMark(&requests.FPDFPageObj_AddMark{PageObject: ref, Name: tag}); err != nil {
		return err
	}
	if _, err := d.worker.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: ref}); err != nil {
		return fmt.Errorf("insert PDF table text: %w", err)
	}
	return nil
}
