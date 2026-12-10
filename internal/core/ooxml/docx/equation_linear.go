package docx

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"onepage-office/internal/core/ooxml/xmlx"
)

// ParseEquation converts linear input into Office Math. Braced groups are
// supported for scripts, fractions, radicals and summation limits.
func ParseEquation(input string) (*Equation, error) {
	if strings.TrimSpace(input) == "" || len(input) > 16384 {
		return nil, errors.New("请输入公式（最多 16 KB）")
	}
	parser := equationParser{input: []rune(input)}
	root := xmlx.NewElement(nil, mathNS, "m", "oMath")
	children, err := parser.sequence(&root, false, 0)
	if err != nil {
		return nil, err
	}
	root.Children = children
	return readEquation(&root), nil
}

type equationParser struct {
	input []rune
	pos   int
}

func (p *equationParser) peek() rune {
	if p.pos < len(p.input) {
		return p.input[p.pos]
	}
	return 0
}

func (p *equationParser) sequence(parent *xmlx.Node, group bool, depth int) ([]xmlx.Node, error) {
	if depth > 64 {
		return nil, errors.New("公式嵌套层级过多")
	}
	var nodes []xmlx.Node
	for p.pos < len(p.input) {
		if p.peek() == '}' {
			if !group {
				return nil, errors.New("公式括号不匹配")
			}
			p.pos++
			return nodes, nil
		}
		basis, err := p.atom(parent, depth)
		if err != nil {
			return nil, err
		}
		var sub, sup []xmlx.Node
		for p.peek() == '_' || p.peek() == '^' {
			operation := p.peek()
			p.pos++
			arg, err := p.atom(parent, depth)
			if err != nil {
				return nil, err
			}
			if operation == '_' {
				sub = arg
			} else {
				sup = arg
			}
		}
		if sub != nil && sup != nil {
			nodes = append(nodes, mathStructure(parent, "sSubSup", []string{"e", "sub", "sup"}, basis, sub, sup))
		} else if sub != nil {
			nodes = append(nodes, mathStructure(parent, "sSub", []string{"e", "sub"}, basis, sub))
		} else if sup != nil {
			nodes = append(nodes, mathStructure(parent, "sSup", []string{"e", "sup"}, basis, sup))
		} else {
			nodes = append(nodes, basis...)
		}
	}
	if group {
		return nil, errors.New("公式括号不匹配")
	}
	return nodes, nil
}

func (p *equationParser) atom(parent *xmlx.Node, depth int) ([]xmlx.Node, error) {
	if depth > 64 || p.pos == len(p.input) || strings.ContainsRune("}^_", p.peek()) {
		return nil, errors.New("公式缺少表达式")
	}
	ch := p.peek()
	p.pos++
	switch ch {
	case '{':
		return p.sequence(parent, true, depth+1)
	case '\\':
		start := p.pos
		for unicode.IsLetter(p.peek()) {
			p.pos++
		}
		if start == p.pos {
			if p.pos == len(p.input) {
				return nil, errors.New("公式命令不完整")
			}
			escaped := p.peek()
			p.pos++
			return []xmlx.Node{mathRun(parent, string(escaped))}, nil
		}
		name := string(p.input[start:p.pos])
		switch name {
		case "frac", "sqrt", "sum":
			return p.structure(parent, name, depth+1)
		}
		if symbol := map[string]string{"pi": "π", "pm": "±", "times": "×", "theta": "θ", "alpha": "α", "beta": "β", "infty": "∞"}[name]; symbol != "" {
			return []xmlx.Node{mathRun(parent, symbol)}, nil
		}
		return nil, fmt.Errorf("未知公式命令 %s", name)
	}
	return []xmlx.Node{mathRun(parent, string(ch))}, nil
}

func (p *equationParser) structure(parent *xmlx.Node, name string, depth int) ([]xmlx.Node, error) {
	tag, args := "f", []string{"num", "den"}
	switch name {
	case "sqrt":
		tag, args = "rad", []string{"e"}
	case "sum":
		tag, args = "nary", []string{"sub", "sup", "e"}
	}
	groups := make([][]xmlx.Node, len(args))
	for i := range args {
		if p.peek() != '{' {
			return nil, fmt.Errorf("%s 的参数须放在大括号内", name)
		}
		var err error
		groups[i], err = p.atom(parent, depth)
		if err != nil {
			return nil, err
		}
	}
	out := mathStructure(parent, tag, args, groups...)
	if name == "sqrt" {
		props := xmlx.NewElement(&out, mathNS, "m", "radPr")
		hide := xmlx.NewElement(&props, mathNS, "m", "degHide")
		hide.SetAttr(mathNS, "m", "val", "1")
		props.Children = []xmlx.Node{hide}
		degree := xmlx.NewElement(&out, mathNS, "m", "deg")
		out.Children = append([]xmlx.Node{props, degree}, out.Children...)
	}
	if name == "sum" {
		props := xmlx.NewElement(&out, mathNS, "m", "naryPr")
		char := xmlx.NewElement(&props, mathNS, "m", "chr")
		char.SetAttr(mathNS, "m", "val", "∑")
		props.Children = []xmlx.Node{char}
		out.Children = append([]xmlx.Node{props}, out.Children...)
	}
	return []xmlx.Node{out}, nil
}

func mathRun(parent *xmlx.Node, value string) xmlx.Node {
	r := xmlx.NewElement(parent, mathNS, "m", "r")
	t := xmlx.NewElement(&r, mathNS, "m", "t")
	t.SetText(value)
	r.Children = []xmlx.Node{t}
	return r
}

func mathStructure(parent *xmlx.Node, name string, tags []string, parts ...[]xmlx.Node) xmlx.Node {
	node := xmlx.NewElement(parent, mathNS, "m", name)
	for i, tag := range tags {
		arg := xmlx.NewElement(&node, mathNS, "m", tag)
		arg.Children = parts[i]
		node.Children = append(node.Children, arg)
	}
	return node
}

func (e *Equation) Linear() string { return linearMath(&e.Node, e.Node.Namespace()) }

func linearMath(node *xmlx.Node, ns string) string {
	if node == nil || node.Kind != xmlx.Element || node.Namespace() != ns {
		return ""
	}
	child := func(name string) string { return linearMath(node.Child(ns, name), ns) }
	switch node.Name.Local {
	case "t":
		return strings.NewReplacer(`\`, `\\`, "{", `\{`, "}", `\}`, "^", `\^`, "_", `\_`).Replace(node.Content())
	case "f":
		return `\frac{` + child("num") + "}{" + child("den") + "}"
	case "rad":
		return `\sqrt{` + child("e") + "}"
	case "sSup":
		return child("e") + "^{" + child("sup") + "}"
	case "sSub":
		return child("e") + "_{" + child("sub") + "}"
	case "sSubSup":
		return child("e") + "_{" + child("sub") + "}^{" + child("sup") + "}"
	case "nary":
		return `\sum{` + child("sub") + "}{" + child("sup") + "}{" + child("e") + "}"
	}
	var result strings.Builder
	for i := range node.Children {
		result.WriteString(linearMath(&node.Children[i], ns))
	}
	return result.String()
}
