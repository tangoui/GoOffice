package dml

import (
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/xmlx"
)

func Element(parent, source *xmlx.Node, ns, prefix, name string) xmlx.Node {
	if source != nil {
		return *source
	}
	return xmlx.NewElement(parent, ns, prefix, name)
}

func SetInt(n *xmlx.Node, attr string, before, after int64) {
	if before != after {
		n.SetAttr("", "", attr, strconv.FormatInt(after, 10))
	}
}

func SetBool(n *xmlx.Node, attr string, before, after bool) {
	if before == after {
		return
	}
	v := "0"
	if after {
		v = "1"
	}
	n.SetAttr("", "", attr, v)
}

func SetString(n *xmlx.Node, attr, before, after string) {
	if before == after {
		return
	}
	if after == "" {
		n.DelAttr("", attr)
	} else {
		n.SetAttr("", "", attr, after)
	}
}

func ReplaceChild(parent, source *xmlx.Node, child xmlx.Node) {
	for i := range parent.Children {
		if &parent.Children[i] == source {
			parent.Children = slices.Clone(parent.Children)
			parent.Children[i] = child
			return
		}
	}
	parent.Children = append(slices.Clone(parent.Children), child)
}

// InsertBefore adds child before the first selected schema sibling.
func InsertBefore(parent *xmlx.Node, child xmlx.Node, selectNode func(*xmlx.Node) bool) {
	i := len(parent.Children)
	for j := range parent.Children {
		if selectNode(&parent.Children[j]) {
			i = j
			break
		}
	}
	parent.Children = slices.Insert(slices.Clone(parent.Children), i, child)
}

func RemoveChild(parent, source *xmlx.Node) {
	for i := range parent.Children {
		if &parent.Children[i] == source {
			parent.Children = slices.Delete(slices.Clone(parent.Children), i, i+1)
			return
		}
	}
}

// ReplaceElements fills the original element positions with the new sequence,
// keeping all other children including directives and ignorable extensions.
func ReplaceElements(parent *xmlx.Node, selected func(*xmlx.Node) bool, items []xmlx.Node) xmlx.Node {
	out := *parent
	out.Children = make([]xmlx.Node, 0, len(parent.Children)+len(items))
	last := -1
	for i := range parent.Children {
		if selected(&parent.Children[i]) {
			last = i
		}
	}
	for i := range parent.Children {
		node := &parent.Children[i]
		if !selected(node) {
			out.Children = append(out.Children, *node)
		} else {
			if len(items) > 0 {
				out.Children = append(out.Children, items[0])
				items = items[1:]
			}
			if i == last {
				out.Children = append(out.Children, items...)
				items = nil
			}
		}
	}
	out.Children = append(out.Children, items...)
	return out
}
