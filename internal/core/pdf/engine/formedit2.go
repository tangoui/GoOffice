package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/primitives"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

const (
	fieldMultiline = 1 << 12
	fieldRadio     = 1 << 15
	fieldPush      = 1 << 16
	fieldCombo     = 1 << 17
	fieldMulti     = 1 << 21
)

type PDFFieldStyle struct {
	Font                     string
	Size, Width              float64
	Text, Background, Border color.NRGBA
}

type PDFFieldSpec struct {
	Name, Kind string
	Options    []string
	Style      PDFFieldStyle
}

type PDFFieldWidget struct {
	ID                int
	Name              string
	Bounds            Rect
	Style             PDFFieldStyle
	UnsignedSignature bool
}

func PDFFields(ctx context.Context, doc Doc, page int) ([]PDFFieldWidget, error) {
	var out []PDFFieldWidget
	err := withPDFFieldPage(ctx, doc, page, func(p *annotPage) error {
		for _, item := range p.list {
			ref, ok := item.(types.IndirectRef)
			if !ok {
				continue
			}
			widget, err := p.doc.DereferenceDict(ref)
			if err != nil {
				return err
			}
			if p.object(widget["Subtype"]) != types.Name("Widget") {
				continue
			}
			area, ok := p.bounds(p.numbers(widget["Rect"]))
			if !ok || area.empty() {
				continue
			}
			name := p.text(p.fieldValue(widget, "TU"))
			if name == "" {
				name = p.text(p.fieldValue(widget, "T"))
			}
			out = append(out, PDFFieldWidget{
				ID: ref.ObjectNumber.Value(), Name: name, Bounds: area, Style: p.readFieldStyle(widget),
				UnsignedSignature: p.object(p.fieldValue(widget, "FT")) == types.Name("Sig") && p.object(p.fieldValue(widget, "V")) == nil,
			})
		}
		return nil
	})
	return out, err
}

func withPDFFieldPage(ctx context.Context, doc Doc, page int, action func(*annotPage) error) error {
	d, ok := doc.(*pdfDoc)
	if !ok {
		return errors.New("pdf: AcroForm requires a PDFium document")
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	p, err := d.annotPage(ctx, page)
	if err != nil {
		return err
	}
	return action(p)
}

func editPDFField(ctx context.Context, doc Doc, page int, edit func(*annotPage) error) ([]byte, error) {
	var out bytes.Buffer
	err := withPDFFieldPage(ctx, doc, page, func(p *annotPage) error {
		if err := edit(p); err != nil {
			return err
		}
		// Keep widget appearance streams reachable across repeated form edits.
		p.doc.WriteObjectStream = false
		p.doc.WriteXRefStream = false
		return api.WriteContext(ctx, p.doc, &out)
	})
	return out.Bytes(), err
}

func (p *annotPage) fieldValue(field types.Dict, key string) types.Object {
	for depth := 0; field != nil && depth < 32; depth++ {
		if value := field[key]; value != nil {
			return value
		}
		field, _ = p.doc.DereferenceDict(field["Parent"])
	}
	return nil
}

func (p *annotPage) readFieldStyle(widget types.Dict) PDFFieldStyle {
	s := PDFFieldStyle{Font: "Helvetica", Size: 12, Text: color.NRGBA{A: 255}}
	mk, _ := p.doc.DereferenceDict(widget["MK"])
	s.Background, s.Border = fieldColor(p.numbers(mk["BG"])), fieldColor(p.numbers(mk["BC"]))
	bs, _ := p.doc.DereferenceDict(widget["BS"])
	s.Width, _ = number(p.object(bs["W"]))
	da := p.text(p.fieldValue(widget, "DA"))
	if da == "" {
		if cat, err := p.doc.Catalog(); err == nil {
			af, _ := p.doc.DereferenceDict(cat["AcroForm"])
			da = p.text(af["DA"])
		}
	}
	parts := strings.Fields(da)
	for i, part := range parts {
		switch {
		case part == "Tf" && i >= 2:
			if size, err := strconv.ParseFloat(parts[i-1], 64); err == nil && size > 0 {
				s.Size = size
			}
			id := strings.TrimPrefix(parts[i-2], "/")
			if cat, err := p.doc.Catalog(); err == nil {
				af, _ := p.doc.DereferenceDict(cat["AcroForm"])
				dr, _ := p.doc.DereferenceDict(af["DR"])
				fonts, _ := p.doc.DereferenceDict(dr["Font"])
				font, _ := p.doc.DereferenceDict(fonts[id])
				if base, ok := p.object(font["BaseFont"]).(types.Name); ok {
					s.Font = string(base)
				}
			}
		case part == "g" && i >= 1:
			g, _ := strconv.ParseFloat(parts[i-1], 64)
			s.Text = fieldColor([]float64{g})
		case part == "rg" && i >= 3:
			var rgb [3]float64
			for j := range rgb {
				rgb[j], _ = strconv.ParseFloat(parts[i-3+j], 64)
			}
			s.Text = fieldColor(rgb[:])
		}
	}
	return s
}

func fieldColor(parts []float64) color.NRGBA {
	switch len(parts) {
	case 1:
		c := byteColor(parts[0])
		return color.NRGBA{c, c, c, 255}
	case 3:
		return color.NRGBA{byteColor(parts[0]), byteColor(parts[1]), byteColor(parts[2]), 255}
	default:
		return color.NRGBA{}
	}
}

func fieldRGB(c color.NRGBA) types.Array {
	return pdfArray(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
}

func checkFieldStyle(s PDFFieldStyle) error {
	if s.Font != "Helvetica" && s.Font != "Courier" && s.Font != "Times-Roman" ||
		!(s.Size > 0 && s.Size <= 144) || !(s.Width >= 0 && s.Width <= 12) {
		return errors.New("pdf: invalid form field appearance")
	}
	return nil
}

func (p *annotPage) fieldForm() (types.Dict, error) {
	cat, err := p.doc.Catalog()
	if err != nil {
		return nil, err
	}
	af, err := p.doc.DereferenceDict(cat["AcroForm"])
	if err != nil {
		return nil, err
	}
	if af == nil {
		af = types.Dict{"Fields": types.Array{}}
		cat["AcroForm"] = af
	}
	p.doc.Form = af
	return af, nil
}

func (p *annotPage) styleField(widget types.Dict, s PDFFieldStyle) (types.Dict, string, error) {
	af, err := p.fieldForm()
	if err != nil {
		return nil, "", err
	}
	dr, _ := p.doc.DereferenceDict(af["DR"])
	if dr == nil {
		dr = types.Dict{}
		af["DR"] = dr
	}
	fonts, _ := p.doc.DereferenceDict(dr["Font"])
	if fonts == nil {
		fonts = types.Dict{}
		dr["Font"] = fonts
	}
	fontID := "OnePage" + strings.ReplaceAll(s.Font, "-", "")
	if fonts[fontID] == nil {
		font, err := p.doc.IndRefForNewObject(types.Dict{"Type": types.Name("Font"), "Subtype": types.Name("Type1"),
			"BaseFont": types.Name(s.Font), "Encoding": types.Name("WinAnsiEncoding")})
		if err != nil {
			return nil, "", err
		}
		fonts[fontID] = *font
	}
	if ref, ok := fonts[fontID].(types.IndirectRef); ok {
		if p.doc.FillFonts == nil {
			p.doc.FillFonts = make(map[string]types.IndirectRef)
		}
		p.doc.FillFonts[fontID] = ref
	}
	da := fmt.Sprintf("/%s %.4f Tf %.4f %.4f %.4f rg", fontID, s.Size, float64(s.Text.R)/255, float64(s.Text.G)/255, float64(s.Text.B)/255)
	widget["DA"] = types.StringLiteral(da)
	mk, _ := p.doc.DereferenceDict(widget["MK"])
	if mk == nil {
		mk = types.Dict{}
	} else {
		mk = mk.Clone().(types.Dict)
	}
	for key, c := range map[string]color.NRGBA{"BG": s.Background, "BC": s.Border} {
		if c.A != 0 {
			mk[key] = fieldRGB(c)
		} else {
			delete(mk, key)
		}
	}
	widget["MK"] = mk
	widget["BS"] = types.Dict{"S": types.Name("S"), "W": types.Float(s.Width)}
	widget["Border"] = pdfArray(0, 0, s.Width)
	return types.Dict{fontID: fonts[fontID]}, da, nil
}

func AddPDFField(ctx context.Context, doc Doc, page int, area Rect, spec PDFFieldSpec) ([]byte, error) {
	if strings.TrimSpace(spec.Name) == "" || len(spec.Name) > 512 {
		return nil, errors.New("pdf: invalid form field name")
	}
	if err := checkFieldStyle(spec.Style); err != nil {
		return nil, err
	}
	ft, flags := "Tx", 0
	switch spec.Kind {
	case "text", "date":
	case "multiline":
		flags = fieldMultiline
	case "checkbox":
		ft = "Btn"
	case "radio":
		ft, flags = "Btn", fieldRadio
	case "button":
		ft, flags = "Btn", fieldPush
	case "combo":
		ft, flags = "Ch", fieldCombo
	case "list":
		ft, flags = "Ch", fieldMulti
	case "signature":
		ft = "Sig"
	default:
		return nil, errors.New("pdf: unknown form field type")
	}
	if spec.Kind == "radio" || ft == "Ch" {
		seen := make(map[string]bool)
		for _, option := range spec.Options {
			if option == "" || option == "Off" || len(option) > 256 || seen[option] {
				return nil, errors.New("pdf: invalid or duplicate form choice")
			}
			seen[option] = true
		}
		if len(spec.Options) == 0 || len(spec.Options) > 32 || spec.Kind == "radio" && len(spec.Options) < 2 {
			return nil, errors.New("pdf: invalid number of form choices")
		}
	}
	return editPDFField(ctx, doc, page, func(p *annotPage) error {
		if area.empty() || !encloses(Rect{Max: Point{p.g.width, p.g.height}}, area) {
			return errors.New("pdf: invalid form widget bounds")
		}
		af, err := p.fieldForm()
		if err != nil {
			return err
		}
		fields, err := p.doc.DereferenceArray(af["Fields"])
		if err != nil {
			return err
		}
		for _, entry := range fields {
			f, _ := p.doc.DereferenceDict(entry)
			if p.text(f["T"]) == spec.Name {
				return errors.New("pdf: form field name is already in use")
			}
		}
		field := types.Dict{"FT": types.Name(ft), "Ff": types.Integer(flags), "T": pdfString(spec.Name), "TU": pdfString(spec.Name)}
		ref, err := p.doc.IndRefForNewObject(field)
		if err != nil {
			return err
		}
		switch spec.Kind {
		case "radio":
			field["V"] = types.Name("Off")
			kids := make(types.Array, 0, len(spec.Options))
			for i, option := range spec.Options {
				widget := types.Dict{"Parent": *ref, "AS": types.Name("Off")}
				child, err := p.doc.IndRefForNewObject(widget)
				if err != nil {
					return err
				}
				width := (area.Max.X - area.Min.X) / float64(len(spec.Options))
				section := Rect{Point{area.Min.X + float64(i)*width, area.Min.Y}, Point{area.Min.X + float64(i+1)*width, area.Max.Y}}
				if err := p.initFieldWidget(ctx, widget, child, section, spec, option); err != nil {
					return err
				}
				kids = append(kids, *child)
			}
			field["Kids"] = kids
		default:
			if ft == "Ch" {
				choices := make(types.Array, 0, len(spec.Options))
				for _, option := range spec.Options {
					choices = append(choices, pdfString(option))
				}
				field["Opt"] = choices
			}
			if spec.Kind == "date" {
				field["AA"] = types.Dict{"F": types.Dict{"S": types.Name("JavaScript"), "JS": types.StringLiteral(`AFDate_FormatEx("yyyy-mm-dd");`)}}
			}
			if spec.Kind == "checkbox" {
				field["AS"], field["V"] = types.Name("Off"), types.Name("Off")
			}
			if spec.Kind == "button" {
				field["A"] = types.Dict{"S": types.Name("ResetForm")}
			}
			if spec.Kind == "signature" {
				af["SigFlags"] = types.Integer(1)
			}
			if err := p.initFieldWidget(ctx, field, ref, area, spec, "Yes"); err != nil {
				return err
			}
		}
		af["Fields"] = append(fields, *ref)
		p.page["Annots"] = p.list
		return nil
	})
}

func (p *annotPage) initFieldWidget(ctx context.Context, widget types.Dict, ref *types.IndirectRef, area Rect, spec PDFFieldSpec, choice string) error {
	r := normalizedRect(p.g.toPDF(area.Min), p.g.toPDF(area.Max))
	widget["Type"], widget["Subtype"], widget["P"] = types.Name("Annot"), types.Name("Widget"), p.ref
	widget["F"], widget["Rect"] = types.Integer(4), pdfArray(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y)
	if err := p.updateFieldAppearance(ctx, widget, spec.Style, choice); err != nil {
		return err
	}
	p.list = append(p.list, *ref)
	return nil
}

func EditPDFFieldStyle(ctx context.Context, doc Doc, page, id int, style PDFFieldStyle) ([]byte, error) {
	if err := checkFieldStyle(style); err != nil {
		return nil, err
	}
	return editPDFField(ctx, doc, page, func(p *annotPage) error {
		for _, obj := range p.list {
			ref, ok := obj.(types.IndirectRef)
			if !ok || ref.ObjectNumber.Value() != id {
				continue
			}
			widget, err := p.doc.DereferenceDict(ref)
			if err != nil {
				return err
			}
			if p.object(widget["Subtype"]) == types.Name("Widget") {
				return p.updateFieldAppearance(ctx, widget, style, "")
			}
		}
		return errors.New("pdf: form widget not found")
	})
}

func (p *annotPage) updateFieldAppearance(ctx context.Context, widget types.Dict, style PDFFieldStyle, choice string) error {
	resources, da, err := p.styleField(widget, style)
	if err != nil {
		return err
	}
	ft, _ := p.object(p.fieldValue(widget, "FT")).(types.Name)
	ff, _ := p.object(p.fieldValue(widget, "Ff")).(types.Integer)
	value := p.text(p.fieldValue(widget, "V"))
	area, ok := p.bounds(p.numbers(widget["Rect"]))
	if !ok || area.empty() {
		return errors.New("pdf: invalid form widget rectangle")
	}
	mk := widget["MK"].(types.Dict)
	mk["R"] = types.Integer(p.g.rotation)
	apOld, _ := p.doc.DereferenceDict(widget["AP"])
	statesOld, _ := p.doc.DereferenceDict(apOld["N"])
	stream, err := p.fieldAppearanceStream(area, style, resources, da, "", false)
	if err != nil {
		return err
	}
	widget["AP"] = types.Dict{"N": *stream}
	fonts := map[string]types.IndirectRef{}
	switch ft {
	case "Tx":
		return primitives.EnsureTextFieldAP(ctx, p.doc, widget, value, int(ff)&fieldMultiline != 0, false, 0, &da, fonts)
	case "Ch":
		delete(widget, "AP")
		rect := widget["Rect"]
		width, height := area.Max.X-area.Min.X, area.Max.Y-area.Min.Y
		widget["Rect"] = pdfArray(0, 0, width, height)
		defer func() { widget["Rect"] = rect }()
		if int(ff)&fieldCombo != 0 {
			if err := primitives.EnsureComboBoxAP(ctx, p.doc, widget, value, &da, fonts); err != nil {
				return err
			}
			return rotateChoiceAppearance(p.doc, widget, choiceMatrix(p.g.rotation, width, height))
		}
		opts, _ := p.doc.DereferenceArray(p.fieldValue(widget, "Opt"))
		labels := make([]string, 0, len(opts))
		for _, opt := range opts {
			if pair, ok := p.object(opt).(types.Array); ok && len(pair) > 1 {
				opt = pair[1]
			}
			labels = append(labels, p.text(opt))
		}
		selected, _ := p.doc.DereferenceArray(p.fieldValue(widget, "I"))
		if err := primitives.EnsureListBoxAP(ctx, p.doc, widget, labels, selected, &da, fonts); err != nil {
			return err
		}
		return rotateChoiceAppearance(p.doc, widget, choiceMatrix(p.g.rotation, width, height))
	case "Btn":
		if int(ff)&fieldPush != 0 {
			caption := p.text(mk["CA"])
			if caption == "" {
				caption = p.text(p.fieldValue(widget, "TU"))
			}
			mk["CA"] = pdfString(caption)
			on, err := p.fieldAppearanceStream(area, style, resources, da, caption, false)
			if err == nil {
				widget["AP"] = types.Dict{"N": *on}
			}
			return err
		}
		if choice == "" {
			for state := range statesOld {
				if state != "Off" {
					choice = state
					break
				}
			}
		}
		if choice == "" {
			choice = "Yes"
		}
		caption := ""
		if int(ff)&fieldRadio != 0 {
			caption = choice
		}
		off, err := p.fieldAppearanceStream(area, style, resources, da, caption, false)
		if err != nil {
			return err
		}
		on, err := p.fieldAppearanceStream(area, style, resources, da, caption, true)
		if err != nil {
			return err
		}
		widget["AP"] = types.Dict{"N": types.Dict{"Off": *off, choice: *on}}
	}
	return nil
}

func rotateChoiceAppearance(doc *model.Context, widget types.Dict, matrix types.Array) error {
	if matrix == nil {
		return nil
	}
	ap := widget.DictEntry("AP")
	appearance, _, err := doc.DereferenceStreamDict(ap["N"])
	if err != nil {
		return err
	}
	if appearance == nil {
		return errors.New("pdf: choice appearance stream is missing")
	}
	appearance.Dict["Matrix"] = matrix
	return nil
}

func choiceMatrix(rotation int, w, h float64) types.Array {
	switch rotation {
	case 90:
		return pdfArray(0, 1, -1, 0, h, 0)
	case 180:
		return pdfArray(-1, 0, 0, -1, w, h)
	case 270:
		return pdfArray(0, -1, 1, 0, 0, w)
	}
	return nil
}

func (p *annotPage) fieldAppearanceStream(area Rect, s PDFFieldStyle, fonts types.Dict, da, caption string, checked bool) (*types.IndirectRef, error) {
	w, h := area.Max.X-area.Min.X, area.Max.Y-area.Min.Y
	var content strings.Builder
	if s.Background.A != 0 {
		fmt.Fprintf(&content, "%.4f %.4f %.4f rg 0 0 %.4f %.4f re f\n", float64(s.Background.R)/255, float64(s.Background.G)/255, float64(s.Background.B)/255, w, h)
	}
	width := min(s.Width, w/2, h/2)
	if s.Border.A != 0 && width > 0 {
		fmt.Fprintf(&content, "%.4f %.4f %.4f RG %.4f w %.4f %.4f %.4f %.4f re S\n", float64(s.Border.R)/255, float64(s.Border.G)/255, float64(s.Border.B)/255, width, width/2, width/2, w-width, h-width)
	}
	x := 3.0
	if checked {
		dot := math.Min(w, h) * .35
		fmt.Fprintf(&content, "0 g %.4f %.4f %.4f %.4f re f\n", x, (h-dot)/2, dot, dot)
		x += dot + 2
	}
	if caption != "" {
		safe := strings.Map(func(r rune) rune {
			if r >= 32 && r <= 126 {
				return r
			}
			return '?'
		}, caption)
		escaped, err := types.Escape(safe)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&content, "q 0 0 %.4f %.4f re W n BT %s %.4f %.4f Td (%s) Tj ET Q\n", w, h, da, x, max(1, (h-s.Size)/2+2), *escaped)
	}
	sd, err := p.doc.NewStreamDictForBuf([]byte(content.String()))
	if err != nil {
		return nil, err
	}
	sd.Dict["Type"], sd.Dict["Subtype"] = types.Name("XObject"), types.Name("Form")
	sd.Dict["FormType"] = types.Integer(1)
	sd.Dict["BBox"] = pdfArray(0, 0, w, h)
	if matrix := choiceMatrix(p.g.rotation, w, h); matrix != nil {
		sd.Dict["Matrix"] = matrix
	}
	sd.Dict["Resources"] = types.Dict{"Font": fonts}
	if err := sd.Encode(); err != nil {
		return nil, err
	}
	return p.doc.IndRefForNewObject(*sd)
}
