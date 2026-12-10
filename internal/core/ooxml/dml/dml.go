// Package dml implements the DrawingML values shared by Office formats.
// The value models follow the concurrency rules of the owning document.
package dml

import (
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/xmlx"
)

const Namespace = "http://schemas.openxmlformats.org/drawingml/2006/main"
const StrictNamespace = "http://purl.oclc.org/ooxml/drawingml/main"

type Xfrm struct {
	OffX, OffY, ExtCX, ExtCY                     int64 // EMU
	ChildOffX, ChildOffY, ChildExtCX, ChildExtCY int64 // Group coordinates, in EMU.
	RotDeg60k                                    int
	FlipH, FlipV                                 bool
}

type Color struct {
	Kind, Value string // srgbClr, schemeClr, sysClr, prstClr, etc.
	Fallback    string // lastClr on a system color.
	Transforms  string // Ordered DrawingML transforms, encoded as name=value pairs.
}

type Paint struct {
	Tail     string
	Kind     string // solidFill, noFill, gradFill, blipFill, pattFill or grpFill.
	Color    Color
	WidthEMU int64      // Line width, when used for a line.
	Source   *xmlx.Node // Source fill, retained for gradient stops.
}

type Theme struct {
	Name, MajorFont, MinorFont         string
	Colors                             map[string]Color
	MajorEastAsia, MinorEastAsia       string
	MajorScriptFonts, MinorScriptFonts map[string]string
}

func Flag(value string) bool { return value == "1" || value == "true" }

func ReadXfrm(n *xmlx.Node, ns string) Xfrm {
	off, ext, chOff, chExt := n.Child(ns, "off"), n.Child(ns, "ext"), n.Child(ns, "chOff"), n.Child(ns, "chExt")
	return Xfrm{OffX: off.Int64("", "x"), OffY: off.Int64("", "y"), ExtCX: ext.Int64("", "cx"), ExtCY: ext.Int64("", "cy"),
		ChildOffX: chOff.Int64("", "x"), ChildOffY: chOff.Int64("", "y"), ChildExtCX: chExt.Int64("", "cx"), ChildExtCY: chExt.Int64("", "cy"),
		RotDeg60k: n.Int("", "rot"), FlipH: Flag(n.Get("", "flipH")), FlipV: Flag(n.Get("", "flipV"))}
}

func WriteXfrm(n *xmlx.Node, ns string, v Xfrm, group bool) {
	before := ReadXfrm(n, ns)
	SetInt(n, "rot", int64(before.RotDeg60k), int64(v.RotDeg60k))
	SetBool(n, "flipH", before.FlipH, v.FlipH)
	SetBool(n, "flipV", before.FlipV, v.FlipV)
	pair := func(tag, k1, k2 string, x, y int64) {
		old := n.Child(ns, tag)
		if old == nil && x == 0 && y == 0 {
			return
		}
		node := Element(n, old, ns, "a", tag)
		if old == nil || old.Int64("", k1) != x {
			node.SetAttr("", "", k1, strconv.FormatInt(x, 10))
		}
		if old == nil || old.Int64("", k2) != y {
			node.SetAttr("", "", k2, strconv.FormatInt(y, 10))
		}
		ReplaceChild(n, old, node)
	}
	pair("off", "x", "y", v.OffX, v.OffY)
	pair("ext", "cx", "cy", v.ExtCX, v.ExtCY)
	if group {
		pair("chOff", "x", "y", v.ChildOffX, v.ChildOffY)
		pair("chExt", "cx", "cy", v.ChildExtCX, v.ChildExtCY)
	}
}

func ReadColor(n *xmlx.Node, ns string) Color {
	if n != nil {
		for _, value := range n.Children {
			if value.Kind == xmlx.Element && value.Namespace() == ns && slices.Contains(colorKinds, value.Name.Local) {
				out := Color{Kind: value.Name.Local, Value: value.Get("", "val"), Fallback: value.Get("", "lastClr")}
				for _, transform := range value.Children {
					if transform.Kind == xmlx.Element && transform.Namespace() == ns {
						out.Transforms += transform.Name.Local + "=" + transform.Get("", "val") + " "
					}
				}
				return out
			}
		}
	}
	return Color{}
}

var colorKinds = []string{"srgbClr", "scrgbClr", "hslClr", "sysClr", "schemeClr", "prstClr"}
var paintKinds = []string{"noFill", "solidFill", "gradFill", "blipFill", "pattFill", "grpFill"}

func FindFill(n *xmlx.Node, ns string) *xmlx.Node {
	if n != nil {
		for i := range n.Children {
			item := &n.Children[i]
			if item.Kind == xmlx.Element && item.Namespace() == ns && slices.Contains(paintKinds, item.Name.Local) {
				return item
			}
		}
	}
	return nil
}

func ReadPaint(n *xmlx.Node, ns string) Paint {
	out := Paint{WidthEMU: n.Int64("", "w"), Tail: n.Child(ns, "tailEnd").Get("", "type")}
	if fill := FindFill(n, ns); fill != nil {
		out.Kind = fill.Name.Local
		out.Color = ReadColor(fill, ns)
		if out.Kind == "gradFill" {
			out.Source = fill
		}
	}
	return out
}

func WritePaint(n *xmlx.Node, ns string, paint Paint) {
	before := ReadPaint(n, ns)
	if before.Tail != paint.Tail {
		old := n.Child(ns, "tailEnd")
		if paint.Tail == "" {
			RemoveChild(n, old)
		} else {
			node := Element(n, old, ns, "a", "tailEnd")
			node.SetAttr("", "", "type", paint.Tail)
			if old != nil {
				ReplaceChild(n, old, node)
			} else {
				InsertBefore(n, node, func(v *xmlx.Node) bool { return v.Is(ns, "extLst") })
			}
		}
	}
	SetInt(n, "w", before.WidthEMU, paint.WidthEMU)
	if before.Kind == paint.Kind && before.Color == paint.Color {
		return
	}
	original := FindFill(n, ns)
	if paint.Kind == "" && paint.Color.Kind == "" {
		RemoveChild(n, original)
		return
	}
	tag := paint.Kind
	if tag == "" {
		tag = "solidFill"
	}
	if !slices.Contains(paintKinds, tag) {
		return
	}
	source := original
	if source != nil && source.Name.Local != tag {
		source = nil
	}
	fill := Element(n, source, ns, "a", tag)
	if tag == "solidFill" {
		old := fill.Child(ns, before.Color.Kind)
		if paint.Color.Kind == "" {
			RemoveChild(&fill, old)
		} else if slices.Contains(colorKinds, paint.Color.Kind) {
			value := Element(&fill, old, ns, "a", paint.Color.Kind)
			value.Name.Local = paint.Color.Kind
			SetString(&value, "val", value.Get("", "val"), paint.Color.Value)
			SetString(&value, "lastClr", value.Get("", "lastClr"), paint.Color.Fallback)
			ReplaceChild(&fill, old, value)
		}
	}
	ReplaceChild(n, original, fill)
}

func ReadTheme(root *xmlx.Node, ns string) *Theme {
	elements := root.Child(ns, "themeElements")
	fonts := elements.Child(ns, "fontScheme")
	t := &Theme{Name: root.Get("", "name"), Colors: map[string]Color{},
		MajorFont: fonts.Child(ns, "majorFont").Child(ns, "latin").Get("", "typeface"),
		MinorFont: fonts.Child(ns, "minorFont").Child(ns, "latin").Get("", "typeface")}
	t.MajorEastAsia, t.MajorScriptFonts = readThemeScriptFonts(fonts.Child(ns, "majorFont"), ns)
	t.MinorEastAsia, t.MinorScriptFonts = readThemeScriptFonts(fonts.Child(ns, "minorFont"), ns)
	if colors := elements.Child(ns, "clrScheme"); colors != nil {
		for i := range colors.Children {
			color := &colors.Children[i]
			if color.Kind == xmlx.Element && color.Namespace() == ns {
				t.Colors[color.Name.Local] = ReadColor(color, ns)
			}
		}
	}
	return t
}

func readThemeScriptFonts(node *xmlx.Node, ns string) (string, map[string]string) {
	var scripts map[string]string
	for _, f := range node.Elements(ns, "font") {
		if scripts == nil {
			scripts = make(map[string]string)
		}
		scripts[f.Get("", "script")] = f.Get("", "typeface")
	}
	return node.Child(ns, "ea").Get("", "typeface"), scripts
}

// BlipReference returns the embedded relationship, or the linked one when
// there is no embedded image.
func BlipReference(blip *xmlx.Node, relNamespace string) (id string, linked bool) {
	if id = blip.Get(relNamespace, "embed"); id != "" {
		return id, false
	}
	id = blip.Get(relNamespace, "link")
	return id, id != ""
}
