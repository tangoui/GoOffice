package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// ExportFDF writes the annotation dictionaries and their native PDF coordinates.
// FDF consumers recreate appearances from the portable annotation attributes.
func ExportFDF(ctx context.Context, doc Doc) ([]byte, error) {
	d, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: FDF export requires a PDFium document")
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	first, err := d.annotPage(ctx, 0)
	if err != nil {
		return nil, err
	}
	var entries []types.Dict
	refs := make(map[types.IndirectRef]types.IndirectRef)
	replies := make(map[int]types.IndirectRef)
	for i := range d.PageCount() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page, _, _, err := first.doc.PageDict(ctx, i+1, false)
		if err != nil {
			return nil, err
		}
		items, err := first.doc.DereferenceArray(page["Annots"])
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			a, err := first.doc.DereferenceDict(item)
			if err != nil {
				return nil, err
			}
			if a == nil || a["Rect"] == nil || a["Subtype"] == types.Name("Widget") {
				continue
			}
			entry := types.Dict{"Type": types.Name("Annot"), "Page": types.Integer(i)}
			for _, key := range []string{"Subtype", "Rect", "Contents", "T", "NM", "M", "C", "IC", "CA", "F", "QuadPoints", "InkList", "Border", "BS", "L", "LE", "Name", "DA", "RT", "State", "StateModel"} {
				if value := fdfValue(first, a[key], 0); value != nil {
					entry[key] = value
				}
			}
			if parent, ok := a["IRT"].(types.IndirectRef); ok {
				replies[len(entries)] = parent
			}
			if ref, ok := item.(types.IndirectRef); ok {
				refs[ref] = *types.NewIndirectRef(len(entries)+2, 0)
			}
			entries = append(entries, entry)
		}
	}
	for index, parent := range replies {
		if ref, found := refs[parent]; found {
			entries[index]["IRT"] = ref
		}
	}
	var output bytes.Buffer
	output.WriteString("%FDF-1.2\n%\xe2\xe3\xcf\xd3\n1 0 obj\n<< /FDF << /Annots [")
	for i := range entries {
		fmt.Fprintf(&output, "%d 0 R ", i+2)
	}
	output.WriteString("] >> >>\nendobj\n")
	for i, entry := range entries {
		fmt.Fprintf(&output, "%d 0 obj\n%s\nendobj\n", i+2, entry.PDFString())
	}
	output.WriteString("trailer\n<< /Root 1 0 R >>\n%%EOF\n")
	return output.Bytes(), nil
}

func fdfValue(page *annotPage, obj types.Object, depth int) types.Object {
	if depth > 8 {
		return nil
	}
	switch value := page.object(obj).(type) {
	case types.Dict:
		out := types.Dict{}
		for k, item := range value {
			if v := fdfValue(page, item, depth+1); v != nil {
				out[k] = v
			}
		}
		return out
	case types.Array:
		out := make(types.Array, len(value))
		for i, item := range value {
			value := fdfValue(page, item, depth+1)
			if value == nil {
				return nil
			}
			out[i] = value
		}
		return out
	case types.Name, types.Integer, types.Float, types.Boolean, types.StringLiteral, types.HexLiteral:
		return value
	}
	return nil
}
