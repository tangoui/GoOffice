package docx

import (
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
)

const (
	mathNS       = "http://schemas.openxmlformats.org/officeDocument/2006/math"
	strictMathNS = "http://purl.oclc.org/ooxml/officeDocument/math"
)

// Equation exposes a linear display of Office Math while keeping its original
// node for DOCX round trips.
type Equation struct {
	Node xmlx.Node
	Text string
}

func (*Equation) isInline() {}

func readEquation(node *xmlx.Node) *Equation {
	return ReadEquation(node)
}

// ReadEquation reads an Office Math element, retaining its original XML.
func ReadEquation(node *xmlx.Node) *Equation {
	if node == nil {
		return nil
	}
	ns := node.Namespace()
	if (ns != mathNS && ns != strictMathNS) || (node.Name.Local != "oMath" && node.Name.Local != "oMathPara") {
		return nil
	}
	return &Equation{Node: *node, Text: mathText(node, ns)}
}

func mathText(node *xmlx.Node, ns string) string {
	if node == nil || node.Kind != xmlx.Element || node.Namespace() != ns {
		return ""
	}
	text := func(name string) string { return mathText(node.Child(ns, name), ns) }
	switch node.Name.Local {
	case "t":
		return node.Content()
	case "f":
		return "(" + text("num") + ")/(" + text("den") + ")"
	case "rad":
		if degree := text("deg"); degree != "" {
			return degree + "√(" + text("e") + ")"
		}
		return "√(" + text("e") + ")"
	case "nary":
		symbol := node.Child(ns, "naryPr").Child(ns, "chr").Get(ns, "val")
		if symbol == "" {
			symbol = "∑"
		}
		return symbol + mathScript(text("sub"), false) + mathScript(text("sup"), true) + " " + text("e")
	case "sSup":
		return text("e") + mathScript(text("sup"), true)
	case "sSub":
		return text("e") + mathScript(text("sub"), false)
	case "sSubSup":
		return text("e") + mathScript(text("sub"), false) + mathScript(text("sup"), true)
	}
	var out strings.Builder
	for i := range node.Children {
		out.WriteString(mathText(&node.Children[i], ns))
	}
	return out.String()
}

func mathScript(value string, sup bool) string {
	var out strings.Builder
	symbols, prefix := []rune("₀₁₂₃₄₅₆₇₈₉"), "_"
	if sup {
		symbols, prefix = []rune("⁰¹²³⁴⁵⁶⁷⁸⁹"), "^"
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return prefix + "(" + value + ")"
		}
		out.WriteRune(symbols[r-'0'])
	}
	return out.String()
}
