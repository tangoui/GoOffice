package slidepaint

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"

	"golang.org/x/image/colornames"
)

type ColorMap map[string]string

var defaultColors = map[string]string{
	"bg1": "lt1", "tx1": "dk1", "bg2": "lt2", "tx2": "dk2",
}
var defaultScheme = map[string]string{
	"dk1": "000000", "lt1": "FFFFFF", "dk2": "0E2841", "lt2": "E8E8E8",
	"accent1": "156082", "accent2": "E97132", "accent3": "196B24",
	"accent4": "0F9ED5", "accent5": "A02B93", "accent6": "4EA72E",
	"hlink": "467886", "folHlink": "96607D",
}

func ResolveColor(c dml.Color, theme *dml.Theme, mapping ColorMap) color.NRGBA {
	return resolveColor(c, theme, mapping, 0)
}

func resolveColor(c dml.Color, theme *dml.Theme, mapping ColorMap, depth int) color.NRGBA {
	var out color.NRGBA
	switch c.Kind {
	case "schemeClr":
		key := mapping[c.Value]
		if key == "" {
			key = defaultColors[c.Value]
		}
		if key == "" {
			key = c.Value
		}
		base := dml.Color{Kind: "srgbClr", Value: defaultScheme[key]}
		if theme != nil && theme.Colors[key].Kind != "" && depth < 4 {
			base = theme.Colors[key]
		}
		out = resolveColor(base, theme, mapping, depth+1)
	case "sysClr":
		out = hexColor(c.Fallback)
	case "srgbClr":
		out = hexColor(c.Value)
	case "prstClr":
		value := strings.ToLower(c.Value)
		for abbreviation, word := range map[string]string{"dk": "dark", "lt": "light", "med": "medium"} {
			if strings.HasPrefix(value, abbreviation) {
				value = word + strings.TrimPrefix(value, abbreviation)
				break
			}
		}
		c := colornames.Map[value]
		out = color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
	}
	if c.Transforms == "" {
		return out
	}
	r, g, b, a := float64(out.R)/255, float64(out.G)/255, float64(out.B)/255, float64(out.A)/255
	for _, entry := range strings.Fields(c.Transforms) {
		name, val, _ := strings.Cut(entry, "=")
		x := percentage(val)
		switch name {
		case "lumMod", "lumOff":
			h, s, l := rgbToHSL(r, g, b)
			if name == "lumMod" {
				l *= x
			} else {
				l += x
			}
			r, g, b = hslToRGB(h, s, clamp(l))
		case "tint":
			r, g, b = 1-(1-r)*x, 1-(1-g)*x, 1-(1-b)*x
		case "shade":
			r, g, b = r*x, g*x, b*x
		case "alpha":
			a = x
		case "alphaMod":
			a *= x
		case "alphaOff":
			a += x
		}
	}
	return color.NRGBA{byteValue(r), byteValue(g), byteValue(b), byteValue(a)}
}

func hexColor(value string) color.NRGBA {
	n, err := strconv.ParseUint(strings.TrimPrefix(value, "#"), 16, 24)
	if err != nil {
		return color.NRGBA{}
	}
	return color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}
}

func percentage(s string) float64 {
	scale := 100000.0
	if strings.HasSuffix(s, "%") {
		scale = 100
		s = strings.TrimSuffix(s, "%")
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v / scale
}
func clamp(x float64) float64   { return max(0, min(1, x)) }
func byteValue(x float64) uint8 { return uint8(math.Round(clamp(x) * 255)) }

func rgbToHSL(r, g, b float64) (h, s, l float64) {
	high, low := max(r, g, b), min(r, g, b)
	delta := high - low
	l = (high + low) / 2
	if delta == 0 {
		return 0, 0, l
	}
	s = delta / (1 - math.Abs(2*l-1))
	switch high {
	case r:
		h = (g - b) / delta
	case g:
		h = (b-r)/delta + 2
	default:
		h = (r-g)/delta + 4
	}
	return h / 6, s, l
}
func hslToRGB(h, s, l float64) (r, g, b float64) {
	a := s * min(l, 1-l)
	channel := func(n float64) float64 {
		k := math.Mod(n+h*12+12, 12)
		return l - a*max(-1, min(k-3, 9-k, 1))
	}
	return channel(0), channel(8), channel(4)
}
