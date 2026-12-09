// Package xmlx provides an editable XML tree with lexical namespace prefixes.
package xmlx

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
)

type NodeKind uint8

const (
	Element NodeKind = iota
	Text
	Comment
	Directive
	ProcInst
)

const XMLNamespace = "http://www.w3.org/XML/1998/namespace"

// Node uses Name.Space as the lexical prefix. Namespace resolves that prefix.
// Trees can be read concurrently. Mutate a tree from one goroutine at a time.
type Node struct {
	Name     xml.Name
	Attr     []xml.Attr
	Children []Node
	Text     string
	Kind     NodeKind

	ns            map[string]string
	originalName  xml.Name
	originalAttrs []xml.Attr
	originalText  string
	start, end    []byte
	before, after []byte
}

func Parse(data []byte) (*Node, error) { return ParseContext(context.Background(), data) }

// ParseContext parses UTF-8 XML and keeps the original spelling of parsed
// tokens. The input may be reused once parsing returns.
func ParseContext(ctx context.Context, data []byte) (*Node, error) {
	data = bytes.Clone(data)
	input := bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	offset := len(data) - len(input)
	d := xml.NewDecoder(bytes.NewReader(input))
	var stack []*Node
	var root *Node
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		start := offset + int(d.InputOffset())
		t, err := d.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		end := offset + int(d.InputOffset())
		raw := data[start:end]
		if closeTag, ok := t.(xml.EndElement); ok {
			if len(stack) == 0 || stack[len(stack)-1].Name != closeTag.Name {
				return nil, fmt.Errorf("mismatched closing tag %s at byte %d", qualified(closeTag.Name), start)
			}
			n := stack[len(stack)-1]
			n.end = raw
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				n.after = data[end:]
			}
			continue
		}
		n := Node{start: raw}
		if len(stack) > 0 {
			n.ns = stack[len(stack)-1].ns
		}
		switch t := t.(type) {
		case xml.StartElement:
			n.Name, n.originalName = t.Name, t.Name
			n.Attr, n.originalAttrs = t.Attr, slices.Clone(t.Attr)
			n.bindNamespaces()
			if len(stack) == 0 {
				if root != nil {
					return nil, fmt.Errorf("multiple XML roots")
				}
				n.before = data[:start]
				root = &n
				stack = append(stack, root)
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, n)
				stack = append(stack, &parent.Children[len(parent.Children)-1])
			}
			continue
		case xml.CharData:
			n.Kind, n.Text = Text, string(t)
			if len(stack) == 0 && len(bytes.TrimSpace(t)) != 0 {
				return nil, fmt.Errorf("text outside XML root at byte %d", start)
			}
		case xml.Comment:
			n.Kind, n.Text = Comment, string(t)
		case xml.Directive:
			n.Kind, n.Text = Directive, string(t)
		case xml.ProcInst:
			n.Kind, n.Name.Local, n.Text = ProcInst, t.Target, string(t.Inst)
			n.originalName = n.Name
		}
		if len(stack) != 0 {
			n.originalText = n.Text
			parent := stack[len(stack)-1]
			parent.Children = append(parent.Children, n)
		}
	}
	if root == nil || len(stack) != 0 {
		return nil, fmt.Errorf("missing or unclosed XML root")
	}
	return root, nil
}

func (n *Node) bindNamespaces() {
	var changed bool
	for _, a := range n.Attr {
		if prefix, ok := namespaceDecl(a); ok {
			if !changed {
				n.ns = maps.Clone(n.ns)
				if n.ns == nil {
					n.ns = make(map[string]string)
				}
				changed = true
			}
			n.ns[prefix] = a.Value
		}
	}
}

func namespaceDecl(a xml.Attr) (string, bool) {
	if a.Name.Space == "xmlns" {
		return a.Name.Local, true
	}
	return "", a.Name.Space == "" && a.Name.Local == "xmlns"
}

func (n *Node) resolve(prefix string) string {
	if prefix == "xml" {
		return XMLNamespace
	}
	return n.ns[prefix]
}

func (n *Node) Namespace() string { return n.resolve(n.Name.Space) }

func (n *Node) Is(ns, name string) bool {
	return n != nil && n.Kind == Element && n.Name.Local == name && n.Namespace() == ns
}

func (n *Node) Child(ns, name string) *Node {
	if n != nil {
		for i := range n.Children {
			if child := &n.Children[i]; child.Is(ns, name) {
				return child
			}
		}
	}
	return nil
}

func (n *Node) Elements(ns, name string) []*Node {
	var out []*Node
	if n != nil {
		for i := range n.Children {
			if child := &n.Children[i]; child.Is(ns, name) {
				out = append(out, child)
			}
		}
	}
	return out
}

func (n *Node) attrNamespace(a xml.Attr) string {
	if a.Name.Space == "" {
		return ""
	}
	return n.resolve(a.Name.Space)
}

func (n *Node) Get(ns, name string) string {
	if n != nil {
		for _, a := range n.Attr {
			if a.Name.Local == name && n.attrNamespace(a) == ns {
				return a.Value
			}
		}
	}
	return ""
}

func (n *Node) Int64(ns, name string) int64 {
	v, _ := strconv.ParseInt(n.Get(ns, name), 10, 64)
	return v
}

func (n *Node) Int(ns, name string) int { return int(n.Int64(ns, name)) }

func (n *Node) Content() string {
	if n == nil {
		return ""
	}
	var s strings.Builder
	for i := range n.Children {
		if n.Children[i].Kind == Text {
			s.WriteString(n.Children[i].Text)
		}
	}
	return s.String()
}

// SetText replaces direct text tokens, keeping child elements and comments.
func (n *Node) SetText(value string) {
	children := make([]Node, 0, len(n.Children)+1)
	written := false
	for _, child := range n.Children {
		if child.Kind != Text {
			children = append(children, child)
		} else if !written {
			child.Text = value
			children = append(children, child)
			written = true
		}
	}
	if !written && value != "" {
		children = append(children, Node{Kind: Text, Text: value})
	}
	n.Children = children
}

// NewElement creates an element in the parent's namespace scope. It reuses
// an existing prefix, or declares preferred on the new element.
func NewElement(parent *Node, ns, preferred, name string) Node {
	n := Node{Name: xml.Name{Local: name}}
	if parent != nil {
		n.ns = parent.ns
	}
	if prefix, ok := n.prefix(ns, preferred, true); ok {
		n.Name.Space = prefix
	} else {
		n.Name.Space = preferred
		n.declare(preferred, ns)
	}
	return n
}

func (n *Node) prefix(ns, preferred string, element bool) (string, bool) {
	if ns == XMLNamespace {
		return "xml", true
	}
	if ns == "" && (!element || n.resolve("") == "") {
		return "", true
	}
	if (preferred != "" || element) && n.resolve(preferred) == ns {
		return preferred, true
	}
	if element && n.resolve("") == ns {
		return "", true
	}
	var best string
	for prefix, uri := range n.ns {
		if prefix != "" && uri == ns && (best == "" || prefix < best) {
			best = prefix
		}
	}
	return best, best != ""
}

func (n *Node) declare(prefix, ns string) {
	name := xml.Name{Local: "xmlns"}
	if prefix != "" {
		name = xml.Name{Space: "xmlns", Local: prefix}
	}
	n.Attr = append(slices.Clone(n.Attr), xml.Attr{Name: name, Value: ns})
	n.ns = maps.Clone(n.ns)
	if n.ns == nil {
		n.ns = map[string]string{}
	}
	n.ns[prefix] = ns
}

// SetAttr sets a namespaced attribute while retaining its lexical prefix and
// position when it already exists.
func (n *Node) SetAttr(ns, preferred, name, value string) {
	for i, a := range n.Attr {
		if a.Name.Local == name && n.attrNamespace(a) == ns {
			n.Attr = slices.Clone(n.Attr)
			n.Attr[i].Value = value
			return
		}
	}
	prefix, ok := n.prefix(ns, preferred, false)
	if !ok {
		prefix = preferred
		if prefix == "" {
			prefix = "ns"
		}
		for i := 1; n.resolve(prefix) != ""; i++ {
			prefix = preferred + strconv.Itoa(i)
		}
		n.declare(prefix, ns)
	}
	n.Attr = append(slices.Clone(n.Attr), xml.Attr{Name: xml.Name{Space: prefix, Local: name}, Value: value})
}

func (n *Node) DelAttr(ns, name string) {
	n.Attr = slices.DeleteFunc(slices.Clone(n.Attr), func(a xml.Attr) bool {
		return a.Name.Local == name && n.attrNamespace(a) == ns
	})
}

func qualified(n xml.Name) string {
	if n.Space == "" {
		return n.Local
	}
	return n.Space + ":" + n.Local
}

func (n *Node) Encode(w io.Writer) error { return n.EncodeContext(context.Background(), w) }

func (n *Node) EncodeContext(ctx context.Context, w io.Writer) error {
	b := bufio.NewWriter(w)
	if _, err := b.Write(n.before); err != nil {
		return err
	}
	if err := n.encode(ctx, b); err != nil {
		return err
	}
	if _, err := b.Write(n.after); err != nil {
		return err
	}
	return b.Flush()
}

func (n *Node) encode(ctx context.Context, w *bufio.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if n.Kind != Element {
		if len(n.start) != 0 && n.Text == n.originalText && n.Name == n.originalName {
			_, err := w.Write(n.start)
			return err
		}
		switch n.Kind {
		case Text:
			return xml.EscapeText(w, []byte(n.Text))
		case Comment:
			_, err := w.WriteString("<!--" + n.Text + "-->")
			return err
		case Directive:
			_, err := w.WriteString("<!" + n.Text + ">")
			return err
		case ProcInst:
			_, err := w.WriteString("<?" + n.Name.Local + " " + n.Text + "?>")
			return err
		default:
			return fmt.Errorf("unknown XML node kind %d", n.Kind)
		}
	}
	name := qualified(n.Name)
	selfClosing := bytes.HasSuffix(n.start, []byte("/>"))
	sameTag := len(n.start) != 0 && n.Name == n.originalName && slices.Equal(n.Attr, n.originalAttrs)
	if sameTag {
		start := n.start
		if selfClosing && len(n.Children) > 0 {
			start = start[:len(start)-2]
		}
		if _, err := w.Write(start); err != nil {
			return err
		}
		if selfClosing {
			if len(n.Children) == 0 {
				return nil
			}
			if err := w.WriteByte('>'); err != nil {
				return err
			}
		}
	} else {
		if _, err := w.WriteString("<" + name); err != nil {
			return err
		}
		spellings := attributeSpellings(n.start, n.originalAttrs)
		for _, a := range n.Attr {
			if raw := spellings[a]; raw != nil {
				if _, err := w.Write(raw); err != nil {
					return err
				}
				continue
			}
			if _, err := w.WriteString(" " + qualified(a.Name) + "=\""); err != nil {
				return err
			}
			if err := xml.EscapeText(w, []byte(a.Value)); err != nil {
				return err
			}
			if err := w.WriteByte('"'); err != nil {
				return err
			}
		}
		if len(n.Children) == 0 && len(n.end) == 0 {
			_, err := w.WriteString("/>")
			return err
		}
		if err := w.WriteByte('>'); err != nil {
			return err
		}
	}
	for i := range n.Children {
		if err := n.Children[i].encode(ctx, w); err != nil {
			return err
		}
	}
	if n.Name == n.originalName && len(n.end) != 0 {
		_, err := w.Write(n.end)
		return err
	}
	_, err := w.WriteString("</" + name + ">")
	return err
}

// InheritNamespaces carries local declarations from an ancestor that is
// being removed. Declarations already present on n take precedence.
func (n *Node) InheritNamespaces(ancestor *Node) {
	if n.Kind != Element {
		return
	}
	for _, a := range ancestor.Attr {
		prefix, declaration := namespaceDecl(a)
		if !declaration {
			continue
		}
		if !slices.ContainsFunc(n.Attr, func(own xml.Attr) bool {
			p, ok := namespaceDecl(own)
			return ok && p == prefix
		}) {
			n.declare(prefix, a.Value)
		}
	}
}
