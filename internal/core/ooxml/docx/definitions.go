package docx

import (
	"maps"
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Document) relatedDefinition(kind, contentType string) *partState {
	for _, rel := range d.pkg.Rels(d.main.name) {
		if rel.Type == d.words.rel+"/"+kind && !rel.External {
			for _, part := range d.parts {
				if part.name == opc.Resolve(d.main.name, rel.Target) {
					return part
				}
			}
		}
	}
	return d.addRelatedPart(kind, kind, "application/vnd.openxmlformats-officedocument.wordprocessingml."+contentType+"+xml")
}

// EnsureStyle registers a paragraph style if this document does not define it.
func (d *Document) EnsureStyle(style Style) {
	if d.Styles == nil {
		d.Styles = &Styles{ByID: map[string]Style{}}
	}
	if _, exists := d.Styles.ByID[style.ID]; exists {
		return
	}
	d.SetStyle(style.ID, &style)
}

// SetStyle updates a style definition. A nil style removes the definition.
func (d *Document) SetStyle(id string, style *Style) {
	if d.Styles == nil {
		d.Styles = &Styles{ByID: map[string]Style{}}
	}
	if style == nil {
		delete(d.Styles.ByID, id)
	} else {
		d.Styles.ByID[id] = *style
	}
	if d.changedStyles == nil {
		d.changedStyles = make(map[string]bool)
	}
	d.changedStyles[id] = true
	part := d.relatedDefinition("styles", "styles")
	part.dirty = true
	part.render = func() xmlx.Node {
		root := *part.root
		root.Children = slices.Clone(root.Children)
		for _, id := range slices.Sorted(maps.Keys(d.changedStyles)) {
			index := slices.IndexFunc(root.Children, func(n xmlx.Node) bool {
				return n.Is(d.words.word, "style") && n.Get(d.words.word, "styleId") == id
			})
			st, exists := d.Styles.ByID[id]
			if !exists {
				if index >= 0 {
					root.Children = slices.Delete(root.Children, index, index+1)
				}
				continue
			}
			if index >= 0 {
				root.Children[index] = d.updateStyleXML(root.Children[index], st)
				continue
			}
			n := d.node(&root, "style")
			d.attr(&n, "type", st.Kind)
			d.attr(&n, "styleId", id)
			n.Children = append(n.Children, d.val(&n, "name", st.Name))
			if st.BasedOn != "" {
				n.Children = append(n.Children, d.val(&n, "basedOn", st.BasedOn))
			}
			if st.Next != "" {
				n.Children = append(n.Children, d.val(&n, "next", st.Next))
			}
			n.Children = append(n.Children, d.writeParaProps(&n, st.Paragraph), d.writeRunProps(&n, nil, RunProps{}, st.Run))
			root.Children = append(root.Children, n)
		}
		return root
	}
}

func (d *Document) updateStyleXML(n xmlx.Node, style Style) xmlx.Node {
	ns := d.words.word
	name := n.Child(ns, "name")
	if name.Get(ns, "val") != style.Name {
		next := originalOr(name, d.node(&n, "name"))
		d.attr(&next, "val", style.Name)
		replaceChild(&n, name, next)
	}
	oldRun := n.Child(ns, "rPr")
	nextRun := d.writeRunProps(&n, oldRun, d.readRunProps(oldRun), style.Run)
	if oldRun != nil || len(nextRun.Children) > 0 {
		replaceChild(&n, oldRun, nextRun)
	}
	return n
}

// AddNumbering creates an independent numbering instance using the given levels.
func (d *Document) AddNumbering(levels []NumberLevel) int {
	if d.Numbering == nil {
		d.Numbering = &Numbering{Instances: map[int]int{}, Abstracts: map[int]map[int]NumberLevel{}}
	}
	n := d.Numbering
	id, abstract := 1, 0
	for key := range n.Instances {
		id = max(id, key+1)
	}
	for key := range n.Abstracts {
		abstract = max(abstract, key+1)
	}
	n.Instances[id] = abstract
	n.Abstracts[abstract] = map[int]NumberLevel{}
	for i, l := range levels {
		n.Abstracts[abstract][i] = l
	}
	part := d.relatedDefinition("numbering", "numbering")
	part.dirty = true
	part.render = func() xmlx.Node {
		root := *part.root
		root.Children = slices.Clone(root.Children)
		for _, abstract := range slices.Sorted(maps.Keys(n.Abstracts)) {
			value := strconv.Itoa(abstract)
			if definitionExists(root, d.words.word, "abstractNum", "abstractNumId", value) {
				continue
			}
			item := d.node(&root, "abstractNum")
			d.attr(&item, "abstractNumId", value)
			for _, i := range slices.Sorted(maps.Keys(n.Abstracts[abstract])) {
				level := n.Abstracts[abstract][i]
				l := d.node(&item, "lvl")
				d.attr(&l, "ilvl", strconv.Itoa(i))
				l.Children = append(l.Children, d.val(&l, "start", strconv.Itoa(level.Start)), d.val(&l, "numFmt", level.Format),
					d.val(&l, "lvlText", level.Text), d.writeParaProps(&l, level.Paragraph))
				item.Children = append(item.Children, l)
			}
			index := slices.IndexFunc(root.Children, func(b xmlx.Node) bool { return b.Is(d.words.word, "num") })
			if index < 0 {
				index = len(root.Children)
			}
			root.Children = slices.Insert(root.Children, index, item)
		}
		for _, id := range slices.Sorted(maps.Keys(n.Instances)) {
			value := strconv.Itoa(id)
			if definitionExists(root, d.words.word, "num", "numId", value) {
				continue
			}
			item := d.node(&root, "num")
			d.attr(&item, "numId", value)
			item.Children = append(item.Children, d.val(&item, "abstractNumId", strconv.Itoa(n.Instances[id])))
			root.Children = append(root.Children, item)
		}
		return root
	}
	return id
}

func definitionExists(root xmlx.Node, ns, tag, key, value string) bool {
	return slices.ContainsFunc(root.Children, func(n xmlx.Node) bool {
		return n.Is(ns, tag) && n.Get(ns, key) == value
	})
}
