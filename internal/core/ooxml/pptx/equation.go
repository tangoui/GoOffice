package pptx

import (
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/xmlx"
)

const (
	mcNS          = "http://schemas.openxmlformats.org/markup-compatibility/2006"
	drawingMathNS = "http://schemas.microsoft.com/office/drawing/2010/main"
)

// SetEquation replaces the shape's Office Math expression after parsing it.
func (s *SpShape) SetEquation(input string) error {
	equation, err := docx.ParseEquation(input)
	if err != nil {
		return err
	}
	s.Equation = equation
	return nil
}

func (p *Presentation) shapeEquation(shape *xmlx.Node) *docx.Equation {
	math := find(shape.Child(p.p, "txBody"), drawingMathNS, "m")
	if math != nil {
		for i := range math.Children {
			if eq := docx.ReadEquation(&math.Children[i]); eq != nil {
				return eq
			}
		}
	}
	return nil
}

func (p *Presentation) writeEquationShape(parent *xmlx.Node, s *SpShape) xmlx.Node {
	if s.equationWrapper == nil && s.Equation == s.equationSource {
		return p.writeSp(parent, s)
	}
	wrap := dml.Element(parent, s.equationWrapper, mcNS, "mc", "AlternateContent")
	var oldChoice *xmlx.Node
	for _, choice := range wrap.Elements(mcNS, "Choice") {
		if p.shapeEquation(choice.Child(p.p, "sp")) != nil {
			oldChoice = choice
			break
		}
	}
	choice := dml.Element(&wrap, oldChoice, mcNS, "mc", "Choice")
	math := xmlx.NewElement(nil, drawingMathNS, "a14", "m")
	if oldChoice == nil {
		choice.InheritNamespaces(&math)
		choice.SetAttr("", "", "Requires", math.Name.Space)
	}
	shape := *s
	if shape.Text == nil {
		shape.Text = equationText("")
	}
	native := p.writeSp(&choice, &shape)
	if s.source == nil {
		nv := native.Child(p.p, "nvSpPr")
		nv.Child(p.p, "cNvSpPr").SetAttr("", "", "txBox", "1")
	}
	if s.Equation != s.equationSource {
		bodyNode := native.Child(p.p, "txBody")
		body := *bodyNode
		p.replaceShapeMath(&body, s.Equation.Node)
		dml.ReplaceChild(&native, bodyNode, body)
	}
	dml.ReplaceChild(&choice, choice.Child(p.p, "sp"), native)
	if oldChoice == nil {
		dml.InsertBefore(&wrap, choice, func(n *xmlx.Node) bool { return n.Is(mcNS, "Fallback") })
	} else {
		dml.ReplaceChild(&wrap, oldChoice, choice)
	}
	oldFallback := wrap.Child(mcNS, "Fallback")
	fallback := dml.Element(&wrap, oldFallback, mcNS, "mc", "Fallback")
	if s.Equation != s.equationSource {
		copy := SpShape{ID: s.ID, Name: s.Name, Xfrm: s.Xfrm, Geom: "rect", Fill: dml.Paint{Kind: "noFill"},
			Text: equationText(s.Equation.Text)}
		fallback.Children = []xmlx.Node{p.writeSp(&fallback, &copy)}
	} else if s.source != nil {
		for _, tag := range []string{"sp", "pic"} {
			if original := fallback.Child(p.p, tag); original != nil {
				copy := *original
				p.patchIdentity(&copy, s.ID, s.Name, nil)
				if source := copy.Child(p.p, "spPr"); source != nil {
					props := *source
					p.patchXfrm(&props, p.a, "a", s.Xfrm, false, true)
					dml.ReplaceChild(&copy, source, props)
				}
				dml.ReplaceChild(&fallback, original, copy)
				break
			}
		}
	}
	dml.ReplaceChild(&wrap, oldFallback, fallback)
	return wrap
}

func equationText(text string) *dml.TextBody {
	runs := []dml.Run(nil)
	if text != "" {
		runs = []dml.Run{{Text: text, Font: "Cambria Math", SizeHundredthPt: 2400}}
	}
	return &dml.TextBody{Anchor: "ctr", Paras: []dml.Para{{Align: "ctr", Runs: runs}}}
}

func (p *Presentation) replaceShapeMath(parent *xmlx.Node, equation xmlx.Node) bool {
	for i := range parent.Children {
		child := &parent.Children[i]
		if child.Is(drawingMathNS, "m") {
			math := *child
			math.Children = []xmlx.Node{equation}
			dml.ReplaceChild(parent, child, math)
			return true
		}
		if child.Kind == xmlx.Element {
			branch := *child
			if p.replaceShapeMath(&branch, equation) {
				dml.ReplaceChild(parent, child, branch)
				return true
			}
		}
	}
	if parent.Is(p.a, "txBody") || parent.Is(p.p, "txBody") {
		if original := parent.Child(p.a, "p"); original != nil {
			para := *original
			math := xmlx.NewElement(&para, drawingMathNS, "a14", "m")
			math.Children = []xmlx.Node{equation}
			dml.InsertBefore(&para, math, func(n *xmlx.Node) bool { return n.Is(p.a, "endParaRPr") })
			dml.ReplaceChild(parent, original, para)
			return true
		}
	}
	return false
}
