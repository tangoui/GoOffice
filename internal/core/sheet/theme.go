package sheet

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
)

const xlsThemePart = "xl/theme/theme1.xml"

// SetWorkbookTheme updates the native DrawingML theme. Explicit RGB colors
// and explicit font assignments remain independent of the theme.
type SetWorkbookTheme struct {
	Palette              [6]string
	MajorFont, MinorFont string
	AccentuatedLines     *bool
}

func (op SetWorkbookTheme) Apply(w *Workbook) (Op, error) {
	return w.reshape(Change{Structural: true}, [2]string{}, func() error {
		raw, ok := w.file.Pkg.Load(xlsThemePart)
		if !ok {
			return fmt.Errorf("missing workbook theme")
		}
		root, err := xmlx.Parse(raw.([]byte))
		if err != nil {
			return err
		}
		ns := root.Namespace()
		elements := root.Child(ns, "themeElements")
		colors := elements.Child(ns, "clrScheme")
		for i, rgb := range op.Palette {
			if rgb == "" {
				continue
			}
			if _, err := strconv.ParseUint(rgb, 16, 24); err != nil || len(rgb) != 6 {
				return fmt.Errorf("invalid theme color %q", rgb)
			}
			accent := colors.Child(ns, "accent"+strconv.Itoa(i+1))
			if accent == nil {
				return fmt.Errorf("theme is missing accent %d", i+1)
			}
			color := xmlx.NewElement(accent, ns, root.Name.Space, "srgbClr")
			color.SetAttr("", "", "val", strings.ToUpper(rgb))
			accent.Children = []xmlx.Node{color}
		}
		fonts := elements.Child(ns, "fontScheme")
		for _, font := range [][2]string{{"majorFont", op.MajorFont}, {"minorFont", op.MinorFont}} {
			if font[1] != "" {
				latin := fonts.Child(ns, font[0]).Child(ns, "latin")
				if latin == nil {
					return fmt.Errorf("theme is missing %s", font[0])
				}
				latin.SetAttr("", "", "typeface", font[1])
			}
		}
		if op.AccentuatedLines != nil {
			styles := elements.Child(ns, "fmtScheme").Child(ns, "lnStyleLst")
			for i, line := range styles.Elements(ns, "ln") {
				widths := [...]int{6350, 12700, 19050}
				width := widths[min(i, len(widths)-1)]
				if *op.AccentuatedLines {
					width *= 2
				}
				line.SetAttr("", "", "w", strconv.Itoa(width))
			}
		}
		var encoded bytes.Buffer
		if err := root.Encode(&encoded); err != nil {
			return err
		}
		if err := xml.Unmarshal(encoded.Bytes(), &w.file.Theme); err != nil {
			return err
		}
		w.file.Pkg.Store(xlsThemePart, encoded.Bytes())
		w.styles = nil
		return nil
	})
}
