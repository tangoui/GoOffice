package slidepaint

import (
	_ "embed"
	"encoding/xml"
	"maps"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
)

//go:embed presets.xml
var presetXML []byte

type PathKind uint8

const (
	MoveTo PathKind = iota
	LineTo
	QuadTo
	CubeTo
	ClosePath
)

// PathOp coordinates are relative to the local shape origin.
type PathOp struct {
	Kind                 PathKind
	X, Y, X1, Y1, X2, Y2 float64
}

type definition struct {
	XMLName xml.Name
	Adjust  []guide   `xml:"avLst>gd"`
	Guides  []guide   `xml:"gdLst>gd"`
	Paths   []pathDef `xml:"pathLst>path"`
}
type guide struct {
	Name    string `xml:"name,attr"`
	Formula string `xml:"fmla,attr"`
}
type pathDef struct {
	W        float64      `xml:"w,attr"`
	H        float64      `xml:"h,attr"`
	Fill     string       `xml:"fill,attr"`
	Stroke   string       `xml:"stroke,attr"`
	Commands []commandDef `xml:",any"`
}
type commandDef struct {
	XMLName xml.Name
	Points  []struct {
		X string `xml:"x,attr"`
		Y string `xml:"y,attr"`
	} `xml:"pt"`
	RX    string `xml:"wR,attr"`
	RY    string `xml:"hR,attr"`
	Start string `xml:"stAng,attr"`
	Sweep string `xml:"swAng,attr"`
}

var presets = sync.OnceValue(func() map[string]definition {
	var root struct {
		Shapes []definition `xml:",any"`
	}
	if err := xml.Unmarshal(presetXML, &root); err != nil {
		panic(err)
	}
	out := make(map[string]definition, len(root.Shapes))
	for _, def := range root.Shapes {
		out[def.XMLName.Local] = def
	}
	return out
})

func SupportedPresets() []string {
	presets := presets()
	names := make([]string, 0, len(presets)+1)
	names = append(names, "upArrow")
	for name := range presets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

type shapePath struct {
	Ops    []PathOp
	Fill   string
	Stroke bool
}

func PresetPath(name string, w, h float64, adj map[string]float64) []PathOp {
	var out []PathOp
	for _, p := range presetPaths(name, w, h, adj) {
		out = append(out, p.Ops...)
	}
	return out
}

type guides map[string]float64

func newGuides(w, h float64) guides {
	ss, ls := math.Min(w, h), math.Max(w, h)
	g := guides{"w": w, "h": h, "r": w, "b": h, "hc": w / 2, "vc": h / 2, "ss": ss, "ls": ls}
	for prefix, n := range map[string]float64{"wd": w, "hd": h, "ssd": ss} {
		for _, d := range []int{2, 3, 4, 5, 6, 8, 10, 12, 16, 32} {
			g[prefix+strconv.Itoa(d)] = n / float64(d)
		}
	}
	for _, d := range []int{2, 4, 8} {
		for k := 1; k < d; k += 2 {
			prefix := ""
			if k > 1 {
				prefix = strconv.Itoa(k)
			}
			g[prefix+"cd"+strconv.Itoa(d)] = float64(k) * 21600000 / float64(d)
		}
	}
	return g
}

func (g guides) value(name string) float64 {
	if v, ok := g[name]; ok {
		return v
	}
	v, _ := strconv.ParseFloat(name, 64)
	return v
}

const angleUnit = math.Pi / 10800000

func (g guides) eval(formula string) float64 {
	fields := strings.Fields(formula)
	var args [3]float64
	for i, field := range fields[1:] {
		args[i] = g.value(field)
	}
	a, b, c := args[0], args[1], args[2]
	switch fields[0] {
	case "val":
		return a
	case "+-":
		return a + b - c
	case "*/":
		if c != 0 {
			return a * b / c
		}
	case "+/":
		if c != 0 {
			return (a + b) / c
		}
	case "?:":
		if a > 0 {
			return b
		}
		return c
	case "pin":
		return math.Max(a, math.Min(b, c))
	case "sin":
		return a * math.Sin(b*angleUnit)
	case "cos":
		return a * math.Cos(b*angleUnit)
	case "tan":
		return a * math.Tan(b*angleUnit)
	case "at2":
		return math.Atan2(b, a) / angleUnit
	case "cat2":
		return a * math.Cos(math.Atan2(c, b))
	case "sat2":
		return a * math.Sin(math.Atan2(c, b))
	case "max":
		return math.Max(a, b)
	case "min":
		return math.Min(a, b)
	case "abs":
		return math.Abs(a)
	case "sqrt":
		return math.Sqrt(math.Max(0, a))
	case "mod":
		return math.Hypot(math.Hypot(a, b), c)
	}
	return 0
}

func presetPaths(name string, w, h float64, adjustments map[string]float64) []shapePath {
	if name == "upArrow" {
		// A 180° rotation of the down arrow keeps the standard guide coordinates.
		out := presetPaths("downArrow", w, h, adjustments)
		for i := range out {
			for j := range out[i].Ops {
				p := &out[i].Ops[j]
				p.X, p.Y = w-p.X, h-p.Y
				p.X1, p.Y1 = w-p.X1, h-p.Y1
				p.X2, p.Y2 = w-p.X2, h-p.Y2
			}
		}
		return out
	}
	presets := presets()
	def, ok := presets[name]
	if !ok {
		def = presets["rect"]
	}
	g := newGuides(w, h)
	for _, guide := range def.Adjust {
		g[guide.Name] = g.eval(guide.Formula)
	}
	maps.Copy(g, adjustments)
	for _, guide := range def.Guides {
		g[guide.Name] = g.eval(guide.Formula)
	}
	out := make([]shapePath, 0, len(def.Paths))
	for _, path := range def.Paths {
		out = append(out, resolvePath(path, g, w, h))
	}
	return out
}

func resolvePath(def pathDef, g guides, w, h float64) shapePath {
	sx, sy := 1.0, 1.0
	if def.W > 0 {
		sx = w / def.W
	}
	if def.H > 0 {
		sy = h / def.H
	}
	out := shapePath{Fill: def.Fill, Stroke: def.Stroke != "false" && def.Stroke != "0"}
	var x, y, startX, startY float64
	for _, cmd := range def.Commands {
		var pts [3][2]float64
		for i, p := range cmd.Points {
			pts[i] = [2]float64{g.value(p.X) * sx, g.value(p.Y) * sy}
		}
		var op PathOp
		switch cmd.XMLName.Local {
		case "moveTo":
			op = PathOp{Kind: MoveTo, X: pts[0][0], Y: pts[0][1]}
			startX, startY = op.X, op.Y
		case "lnTo":
			op = PathOp{Kind: LineTo, X: pts[0][0], Y: pts[0][1]}
		case "quadBezTo":
			op = PathOp{Kind: QuadTo, X: pts[1][0], Y: pts[1][1], X1: pts[0][0], Y1: pts[0][1]}
		case "cubicBezTo":
			op = PathOp{Kind: CubeTo, X: pts[2][0], Y: pts[2][1], X1: pts[0][0], Y1: pts[0][1], X2: pts[1][0], Y2: pts[1][1]}
		case "arcTo":
			arc := arcOps(x, y, g.value(cmd.RX)*sx, g.value(cmd.RY)*sy, g.value(cmd.Start)*angleUnit, g.value(cmd.Sweep)*angleUnit, sx, sy)
			if len(arc) > 0 {
				out.Ops = append(out.Ops, arc...)
				x, y = arc[len(arc)-1].X, arc[len(arc)-1].Y
			}
			continue
		case "close":
			op = PathOp{Kind: ClosePath, X: startX, Y: startY}
		default:
			continue
		}
		x, y = op.X, op.Y
		out.Ops = append(out.Ops, op)
	}
	return out
}

func arcOps(x, y, rx, ry, start, sweep, sx, sy float64) []PathOp {
	if rx <= 0 || ry <= 0 || sweep == 0 || sx == 0 || sy == 0 {
		return nil
	}
	// DrawingML specifies polar angles whereas a Bézier ellipse uses eccentric angles.
	angle := func(a float64) float64 { return math.Atan2(rx/sx*math.Sin(a), ry/sy*math.Cos(a)) }
	t := angle(start)
	cx, cy := x-rx*math.Cos(t), y-ry*math.Sin(t)
	count := int(math.Ceil(math.Abs(sweep) / (math.Pi / 2)))
	out := make([]PathOp, 0, count)
	for i := 1; i <= count; i++ {
		next := angle(start + sweep*float64(i)/float64(count))
		delta := math.Remainder(next-t, 2*math.Pi)
		k := 4.0 / 3 * math.Tan(delta/4)
		nx, ny := cx+rx*math.Cos(next), cy+ry*math.Sin(next)
		out = append(out, PathOp{Kind: CubeTo, X: nx, Y: ny,
			X1: x - k*rx*math.Sin(t), Y1: y + k*ry*math.Cos(t),
			X2: nx + k*rx*math.Sin(next), Y2: ny - k*ry*math.Cos(next)})
		t, x, y = next, nx, ny
	}
	return out
}
