package pptx

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

type CustomShow struct {
	Name   string
	Slides []*Slide
}

func (p *Presentation) CustomShows() []CustomShow {
	list := p.root.Child(p.p, "custShowLst")
	if list == nil {
		return nil
	}
	slides := make(map[string]*Slide, len(p.Slides))
	for _, slide := range p.Slides {
		slides[slide.relID] = slide
	}
	var out []CustomShow
	for _, show := range list.Elements(p.p, "custShow") {
		entry := CustomShow{Name: show.Get("", "name")}
		for _, link := range show.Child(p.p, "sldLst").Elements(p.p, "sld") {
			if slide := slides[link.Get(p.r, "id")]; slide != nil {
				entry.Slides = append(entry.Slides, slide)
			}
		}
		if entry.Name != "" && len(entry.Slides) > 0 {
			out = append(out, entry)
		}
	}
	return out
}

func (p *Presentation) SetCustomShow(name string, slides []*Slide) error {
	name = strings.TrimSpace(name)
	if p.root == nil || name == "" || len(slides) == 0 {
		return fmt.Errorf("a custom show needs a name and at least one slide")
	}
	for _, slide := range slides {
		if !slices.Contains(p.Slides, slide) {
			return fmt.Errorf("custom show slide is not in the presentation")
		}
	}
	old := p.root.Child(p.p, "custShowLst")
	list := dml.Element(p.root, old, p.p, "p", "custShowLst")
	var previous *xmlx.Node
	next := 0
	for _, entry := range list.Elements(p.p, "custShow") {
		next = max(next, entry.Int("", "id")+1)
		if entry.Get("", "name") == name {
			previous = entry
		}
	}
	entry := dml.Element(&list, previous, p.p, "p", "custShow")
	entry.SetAttr("", "", "name", name)
	if previous == nil {
		entry.SetAttr("", "", "id", strconv.Itoa(next))
	}
	oldLinks := entry.Child(p.p, "sldLst")
	links := dml.Element(&entry, oldLinks, p.p, "p", "sldLst")
	links.Children = nil
	for _, slide := range slides {
		item := p.node(&links, "sld")
		item.SetAttr(p.r, "r", "id", slide.relID)
		links.Children = append(links.Children, item)
	}
	dml.ReplaceChild(&entry, oldLinks, links)
	dml.ReplaceChild(&list, previous, entry)
	p.replaceCustomShowList(old, list)
	return nil
}

func (p *Presentation) RemoveCustomShow(name string) bool {
	old := p.root.Child(p.p, "custShowLst")
	for _, entry := range old.Elements(p.p, "custShow") {
		if entry.Get("", "name") == name {
			list := *old
			dml.RemoveChild(&list, entry)
			p.replaceCustomShowList(old, list)
			return true
		}
	}
	return false
}

func (p *Presentation) replaceCustomShowList(old *xmlx.Node, list xmlx.Node) {
	next := *p.root
	if len(list.Elements(p.p, "custShow")) == 0 {
		dml.RemoveChild(&next, old)
	} else if old != nil {
		dml.ReplaceChild(&next, old, list)
	} else {
		dml.InsertBefore(&next, list, func(n *xmlx.Node) bool {
			return n.Is(p.p, "photoAlbum") || n.Is(p.p, "custDataLst") || n.Is(p.p, "defaultTextStyle") ||
				n.Is(p.p, "modifyVerifier") || n.Is(p.p, "extLst")
		})
	}
	p.root = &next
	p.listDirty = true
}

func (p *Presentation) pruneCustomShows(n *xmlx.Node) {
	old := n.Child(p.p, "custShowLst")
	if old == nil {
		return
	}
	valid := make(map[string]bool, len(p.Slides))
	for _, slide := range p.Slides {
		valid[slide.relID] = true
	}
	var entries []xmlx.Node
	for _, entry := range old.Elements(p.p, "custShow") {
		links := entry.Child(p.p, "sldLst")
		var kept []xmlx.Node
		for _, link := range links.Elements(p.p, "sld") {
			if valid[link.Get(p.r, "id")] {
				kept = append(kept, *link)
			}
		}
		if len(kept) > 0 {
			next := *entry
			list := dml.ReplaceElements(links, func(n *xmlx.Node) bool { return n.Is(p.p, "sld") }, kept)
			dml.ReplaceChild(&next, links, list)
			entries = append(entries, next)
		}
	}
	if len(entries) == 0 {
		dml.RemoveChild(n, old)
	} else {
		list := dml.ReplaceElements(old, func(n *xmlx.Node) bool { return n.Is(p.p, "custShow") }, entries)
		dml.ReplaceChild(n, old, list)
	}
}
