package docx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"path"
	"strings"

	"onepage-office/internal/core/ooxml/opc"
)

type ThemePreset struct {
	Name, Major, Minor string
	Accents            [6]string
}

func (d *Document) ThemePart() string {
	for _, rel := range d.pkg.Rels(d.main.name) {
		if !rel.External && rel.Type == d.words.rel+"/theme" {
			return opc.Resolve(d.main.name, rel.Target)
		}
	}
	return ""
}

func (d *Document) AddTheme(preset ThemePreset) string {
	escape := func(value string) string {
		var result bytes.Buffer
		_ = xml.EscapeText(&result, []byte(value))
		return result.String()
	}
	name := escape(preset.Name)
	var colors strings.Builder
	for i, key := range []string{"dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"} {
		values := [12]string{"000000", "FFFFFF", "243247", "ECEFF4", preset.Accents[0], preset.Accents[1], preset.Accents[2], preset.Accents[3], preset.Accents[4], preset.Accents[5], "2563EB", "7C3AED"}
		fmt.Fprintf(&colors, `<a:%s><a:srgbClr val="%s"/></a:%s>`, key, escape(values[i]), key)
	}
	font := func(face string) string {
		return `<a:latin typeface="` + escape(face) + `"/><a:ea typeface=""/><a:cs typeface=""/>`
	}
	fill := `<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`
	data := `<a:theme xmlns:a="` + d.words.draw + `" name="` + name + `"><a:themeElements><a:clrScheme name="` + name + `">` + colors.String() +
		`</a:clrScheme><a:fontScheme name="` + name + `"><a:majorFont>` + font(preset.Major) + `</a:majorFont><a:minorFont>` + font(preset.Minor) +
		`</a:minorFont></a:fontScheme><a:fmtScheme name="` + name + `"><a:fillStyleLst>` + strings.Repeat(fill, 3) +
		`</a:fillStyleLst><a:lnStyleLst>` + strings.Repeat(`<a:ln w="12700">`+fill+`</a:ln>`, 3) +
		`</a:lnStyleLst><a:effectStyleLst>` + strings.Repeat(`<a:effectStyle><a:effectLst/></a:effectStyle>`, 3) +
		`</a:effectStyleLst><a:bgFillStyleLst>` + strings.Repeat(fill, 3) + `</a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
	for i := 1; ; i++ {
		member := path.Join(path.Dir(d.main.name), "theme", fmt.Sprintf("theme%d.xml", i))
		if d.pkg.Part(member) == nil {
			d.pkg.AddPart(member, "application/vnd.openxmlformats-officedocument.theme+xml", []byte(data))
			return member
		}
	}
}

func (d *Document) UseTheme(member string) {
	for _, rel := range d.pkg.Rels(d.main.name) {
		if !rel.External && rel.Type == d.words.rel+"/theme" {
			d.pkg.RemoveRelationship(d.main.name, rel.ID)
		}
	}
	if member != "" {
		d.pkg.AddRel(d.main.name, d.words.rel+"/theme", "/"+member)
	}
	d.smartArtTheme, d.smartArtThemeLoaded = nil, false
}
