package opc

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

type element struct {
	name       string
	attrs      []xml.Attr
	start, end int
}

func (e element) attr(name string) string {
	for _, attr := range e.attrs {
		if attr.Name.Space == "" && attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

// metadata retains byte spans for the direct children of a package manifest.
type metadata struct {
	original    []byte
	prefix      string
	root        string
	insertion   int
	selfClosing bool
	children    []element
	removed     map[int]bool
	added       []element
}

func scanXML(ctx context.Context, data []byte, root, ns string) (*metadata, error) {
	input := bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	offset := len(data) - len(input)
	d := xml.NewDecoder(bytes.NewReader(input))
	m := &metadata{original: data, root: root}
	depth := 0
	seenRoot := false
	child := -1
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		start := offset + int(d.InputOffset())
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		end := offset + int(d.InputOffset())
		switch t := t.(type) {
		case xml.StartElement:
			if depth == 0 {
				if seenRoot {
					return nil, fmt.Errorf("multiple XML roots")
				}
				seenRoot = true
				if root != "" {
					if t.Name.Local != root || t.Name.Space != ns {
						return nil, fmt.Errorf("expected <%s> in %s", root, ns)
					}
					tag := data[start+1 : end]
					i := bytes.IndexAny(tag, " \t\r\n/>")
					qname := string(tag[:i])
					if prefix, _, ok := strings.Cut(qname, ":"); ok {
						m.prefix = prefix + ":"
					}
					m.selfClosing = bytes.HasSuffix(tag, []byte("/>"))
					if m.selfClosing {
						m.insertion = end - 2
					}
				}
			} else if root != "" && depth == 1 && t.Name.Space == ns {
				child = len(m.children)
				m.children = append(m.children, element{name: t.Name.Local, attrs: t.Attr, start: start})
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 1 && child >= 0 {
				m.children[child].end = end
				child = -1
			}
			if depth == 0 && !m.selfClosing {
				m.insertion = start
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) != 0 {
				return nil, fmt.Errorf("text outside XML root")
			}
		}
	}
	if !seenRoot {
		return nil, fmt.Errorf("missing XML root")
	}
	return m, nil
}

func (m *metadata) add(name string, pairs ...string) {
	e := element{name: name}
	for i := 0; i < len(pairs); i += 2 {
		e.attrs = append(e.attrs, xml.Attr{Name: xml.Name{Local: pairs[i]}, Value: pairs[i+1]})
	}
	m.added = append(m.added, e)
}

func (m *metadata) remove(name, attr, value string) {
	for i, e := range m.children {
		if e.name == name && e.attr(attr) == value {
			if m.removed == nil {
				m.removed = make(map[int]bool)
			}
			m.removed[i] = true
		}
	}
	m.added = deleteElements(m.added, name, attr, value)
}

func deleteElements(elements []element, name, attr, value string) []element {
	out := elements[:0]
	for _, e := range elements {
		if e.name != name || e.attr(attr) != value {
			out = append(out, e)
		}
	}
	clear(elements[len(out):])
	return out
}

func (m *metadata) data() []byte {
	if len(m.added) == 0 && len(m.removed) == 0 {
		return m.original
	}
	var out bytes.Buffer
	start := 0
	for i, e := range m.children {
		if m.removed[i] {
			out.Write(m.original[start:e.start])
			start = e.end
		}
	}
	out.Write(m.original[start:m.insertion])
	end := m.insertion
	if m.selfClosing {
		out.WriteByte('>')
		end += 2
	}
	for _, e := range m.added {
		out.WriteString("<" + m.prefix + e.name)
		for _, attr := range e.attrs {
			out.WriteString(" " + attr.Name.Local + `="`)
			_ = xml.EscapeText(&out, []byte(attr.Value))
			out.WriteByte('"')
		}
		out.WriteString("/>")
	}
	if m.selfClosing {
		out.WriteString("</" + m.prefix + m.root + ">")
	}
	out.Write(m.original[end:])
	return out.Bytes()
}
