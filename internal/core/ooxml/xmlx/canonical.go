package xmlx

import (
	"bytes"
	"encoding/xml"
	"slices"
	"strings"
)

// Canonical produces a comparison form for tests. It normalizes prefixes,
// attribute order and empty tags, and preserves character data.
func Canonical(data []byte) ([]byte, error) {
	root, err := Parse(data)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	e := xml.NewEncoder(&out)
	if err := canonicalNode(root, e); err != nil {
		return nil, err
	}
	return out.Bytes(), e.Flush()
}

func canonicalNode(n *Node, e *xml.Encoder) error {
	switch n.Kind {
	case Text:
		return e.EncodeToken(xml.CharData(n.Text))
	case Comment:
		return e.EncodeToken(xml.Comment(n.Text))
	case Directive:
		return e.EncodeToken(xml.Directive(n.Text))
	case ProcInst:
		return e.EncodeToken(xml.ProcInst{Target: n.Name.Local, Inst: []byte(n.Text)})
	}
	start := xml.StartElement{Name: xml.Name{Space: n.Namespace(), Local: n.Name.Local}}
	for _, a := range n.Attr {
		if _, declared := namespaceDecl(a); declared {
			continue
		}
		a.Name.Space = n.attrNamespace(a)
		start.Attr = append(start.Attr, a)
	}
	slices.SortFunc(start.Attr, func(a, b xml.Attr) int {
		if a.Name.Space != b.Name.Space {
			return strings.Compare(a.Name.Space, b.Name.Space)
		}
		return strings.Compare(a.Name.Local, b.Name.Local)
	})
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	for i := 0; i < len(n.Children); i++ {
		if err := canonicalNode(&n.Children[i], e); err != nil {
			return err
		}
	}
	return e.EncodeToken(start.End())
}
