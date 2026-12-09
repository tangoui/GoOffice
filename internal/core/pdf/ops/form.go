package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/primitives"
)

type FormFieldType uint8

const (
	FormText FormFieldType = iota
	FormMultiline
	FormCheckbox
)

type FormField struct {
	ID, Label           string
	Type                FormFieldType
	Page                int
	X, Y, Width, Height float64
}

// WriteForm overlays editable widgets on a PDF. Positions use PDF coordinates,
// with Y measured from the bottom of the page.
func WriteForm(ctx context.Context, base io.ReadSeeker, out io.Writer, fields []FormField) error {
	if len(fields) == 0 {
		return fmt.Errorf("pdf: no form fields")
	}
	spec := struct {
		Paper string
		Pages map[string]*primitives.PDFPage
	}{Paper: "A4", Pages: make(map[string]*primitives.PDFPage)}
	for i, field := range fields {
		if field.Page < 1 || strings.TrimSpace(field.Label) == "" {
			return fmt.Errorf("pdf: invalid form field %q", field.ID)
		}
		page := strconv.Itoa(field.Page)
		if spec.Pages[page] == nil {
			spec.Pages[page] = &primitives.PDFPage{Content: &primitives.Content{}}
		}
		contents := spec.Pages[page].Content
		pos := [2]float64{field.X, field.Y}
		switch field.Type {
		case FormText, FormMultiline:
			contents.TextFields = append(contents.TextFields, &primitives.TextField{
				ID: field.ID, Tip: field.Label, Position: pos, Tab: i + 1,
				Width: field.Width, Height: field.Height, Multiline: field.Type == FormMultiline,
				Font:   &primitives.FormFont{Name: "Helvetica", Size: 12},
				Border: &primitives.Border{Width: 1, Color: "#9aa9bd"}, BackgroundColor: "#f6f8fb",
			})
		case FormCheckbox:
			contents.CheckBoxes = append(contents.CheckBoxes, &primitives.CheckBox{
				ID: field.ID, Tip: field.Label, Position: pos, Tab: i + 1,
				Width: field.Width, BackgroundColor: "#f6f8fb",
			})
		default:
			return fmt.Errorf("pdf: unknown form field type %d", field.Type)
		}
	}
	data, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	return api.Create(ctx, base, bytes.NewReader(data), out, pageConfig())
}
