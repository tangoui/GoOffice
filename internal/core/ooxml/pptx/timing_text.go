package pptx

import (
	"strconv"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

type TextBuild string

const (
	TextByParagraph TextBuild = "p"
	TextByWord      TextBuild = "wd"
	TextByLetter    TextBuild = "lt"
)

func (p *Presentation) paragraphBuilds(timing *xmlx.Node) map[int]bool {
	builds := make(map[int]bool)
	for _, build := range timing.Child(p.p, "bldLst").Elements(p.p, "bldP") {
		switch build.Get("", "build") {
		case "p", "whole", "lvlAtOnce", "lvlOne":
			builds[build.Int("", "spid")] = true
		}
	}
	return builds
}

func (p *Presentation) readTextBuild(node *xmlx.Node, paragraph bool) TextBuild {
	switch kind := TextBuild(node.Child(p.p, "iterate").Get("", "type")); kind {
	case TextByWord, TextByLetter:
		return kind
	}
	if paragraph {
		return TextByParagraph
	}
	return ""
}

func (p *Presentation) writeTextIteration(node *xmlx.Node, build TextBuild) {
	old := node.Child(p.p, "iterate")
	if build == TextByParagraph && node.Get("", "grpId") == "" {
		node.SetAttr("", "", "grpId", "0")
	}
	if build != TextByWord && build != TextByLetter {
		dml.RemoveChild(node, old)
		return
	}
	iterate := dml.Element(node, old, p.p, "p", "iterate")
	iterate.SetAttr("", "", "type", string(build))
	if old == nil {
		interval := p.node(&iterate, "tmPct")
		interval.SetAttr("", "", "val", "10000")
		iterate.Children = []xmlx.Node{interval}
		dml.InsertBefore(node, iterate, func(n *xmlx.Node) bool {
			return n.Is(p.p, "childTnLst") || n.Is(p.p, "subTnLst")
		})
	} else {
		dml.ReplaceChild(node, old, iterate)
	}
}

func (p *Presentation) writeParagraphBuilds(node *xmlx.Node, timing *Timing) {
	old := node.Child(p.p, "bldLst")
	list := dml.Element(node, old, p.p, "p", "bldLst")
	shapeBuilds := map[int]bool{}
	for _, effect := range timing.Effects {
		shapeBuilds[effect.Shape] = shapeBuilds[effect.Shape] || effect.TextBuild == TextByParagraph
	}
	var children []xmlx.Node
	originalBuilds := p.paragraphBuilds(node)
	for _, child := range list.Children {
		id := child.Int("", "spid")
		if child.Is(p.p, "bldP") && originalBuilds[id] {
			if wanted, modeled := shapeBuilds[id]; modeled {
				if !wanted {
					continue
				}
				delete(shapeBuilds, id)
			}
		}
		children = append(children, child)
	}
	for _, effect := range timing.Effects {
		if !shapeBuilds[effect.Shape] {
			continue
		}
		delete(shapeBuilds, effect.Shape)
		build := p.node(&list, "bldP")
		build.SetAttr("", "", "spid", strconv.Itoa(effect.Shape))
		group := effect.source.Get("", "grpId")
		if group == "" {
			group = "0"
		}
		build.SetAttr("", "", "grpId", group)
		build.SetAttr("", "", "build", "p")
		children = append(children, build)
	}
	list.Children = children
	switch {
	case len(children) == 0:
		dml.RemoveChild(node, old)
	case old != nil:
		dml.ReplaceChild(node, old, list)
	default:
		dml.InsertBefore(node, list, func(n *xmlx.Node) bool { return n.Is(p.p, "extLst") })
	}
}
