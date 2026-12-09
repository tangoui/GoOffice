package pptx

import (
	"slices"
	"strconv"

	"gooffice/internal/ooxml/dml"
	"gooffice/internal/ooxml/xmlx"
)

var transitions = []string{"blinds", "checker", "circle", "comb", "cover", "cut", "diamond", "dissolve", "fade", "newsflash",
	"plus", "pull", "push", "random", "randomBar", "split", "strips", "wedge", "wheel", "wipe", "zoom"}

func (p *Presentation) readTransition(n *xmlx.Node) *Transition {
	if n == nil {
		return nil
	}
	out := &Transition{DurMs: n.Int(p14, "dur")}
	if out.DurMs == 0 {
		switch n.Get("", "spd") {
		case "slow":
			out.DurMs = 1000
		case "fast":
			out.DurMs = 250
		default:
			out.DurMs = 500
		}
	}
	for _, c := range n.Children {
		if c.Kind == xmlx.Element && c.Namespace() == p.p && slices.Contains(transitions, c.Name.Local) {
			out.Kind = c.Name.Local
			out.Direction = c.Get("", "dir")
			break
		}
	}
	return out
}

func (p *Presentation) writeTransition(parent, old *xmlx.Node, t Transition) xmlx.Node {
	n := dml.Element(parent, old, p.p, "p", "transition")
	before := p.readTransition(old)
	if before == nil || before.DurMs != t.DurMs {
		if t.DurMs > 0 {
			n.SetAttr(p14, "p14", "dur", strconv.Itoa(t.DurMs))
		} else {
			n.DelAttr(p14, "dur")
		}
	}
	if before == nil || before.Kind != t.Kind || before.Direction != t.Direction {
		var previous *xmlx.Node
		if before != nil {
			previous = n.Child(p.p, before.Kind)
		}
		if slices.Contains(transitions, t.Kind) {
			e := dml.Element(&n, n.Child(p.p, t.Kind), p.p, "p", t.Kind)
			if t.Direction != "" {
				e.SetAttr("", "", "dir", t.Direction)
			}
			if previous != nil {
				dml.ReplaceChild(&n, previous, e)
			} else {
				dml.InsertBefore(&n, e, func(n *xmlx.Node) bool { return n.Is(p.p, "sndAc") || n.Is(p.p, "extLst") })
			}
		} else {
			dml.RemoveChild(&n, previous)
		}
	}
	return n
}

func (p *Presentation) readTiming(n *xmlx.Node) *Timing {
	if n == nil {
		return nil
	}
	out := &Timing{Raw: slices.Clone(n.Children)}
	var walk func(*xmlx.Node, string)
	walk = func(n *xmlx.Node, trigger string) {
		if n.Kind != xmlx.Element {
			return
		}
		if n.Is(p.p, "cTn") {
			if value := triggerFromNode(n.Get("", "nodeType")); value != "" {
				trigger = value
			}
			if class := n.Get("", "presetClass"); class != "" {
				target := find(n, p.p, "spTgt")
				if target != nil {
					dur := find(n.Child(p.p, "childTnLst"), p.p, "cBhvr").Child(p.p, "cTn").Int("", "dur")
					if dur == 0 {
						dur = n.Int("", "dur")
					}
					if trigger == "" {
						trigger = "onClick"
					}
					out.Effects = append(out.Effects, Effect{Shape: target.Int("", "spid"), Kind: class, Preset: n.Get("", "presetID"),
						Trigger: trigger, DurMs: dur, DelayMs: n.Child(p.p, "stCondLst").Child(p.p, "cond").Int("", "delay"), source: n})
					return
				}
			}
		}
		for i := range n.Children {
			walk(&n.Children[i], trigger)
		}
	}
	walk(n, "")
	return out
}

func triggerFromNode(s string) string {
	switch s {
	case "clickEffect":
		return "onClick"
	case "withEffect":
		return "withPrev"
	case "afterEffect":
		return "afterPrev"
	}
	return ""
}

func triggerToNode(s string) string {
	switch s {
	case "withPrev":
		return "withEffect"
	case "afterPrev":
		return "afterEffect"
	default:
		return "clickEffect"
	}
}

func (p *Presentation) patchEffect(n *xmlx.Node, before, after Effect) xmlx.Node {
	out := *n
	dml.SetString(&out, "presetClass", before.Kind, after.Kind)
	dml.SetString(&out, "presetID", before.Preset, after.Preset)
	if before.Trigger != after.Trigger {
		out.SetAttr("", "", "nodeType", triggerToNode(after.Trigger))
	}
	if before.DelayMs != after.DelayMs && find(&out, p.p, "cond") == nil {
		list := p.node(&out, "stCondLst")
		cond := p.node(&list, "cond")
		cond.SetAttr("", "", "delay", strconv.Itoa(after.DelayMs))
		list.Children = append(list.Children, cond)
		out.Children = append([]xmlx.Node{list}, out.Children...)
	}
	tgt := find(&out, p.p, "spTgt")
	behavior := find(out.Child(p.p, "childTnLst"), p.p, "cBhvr").Child(p.p, "cTn")
	cond := out.Child(p.p, "stCondLst").Child(p.p, "cond")
	if behavior == nil {
		dml.SetInt(&out, "dur", int64(before.DurMs), int64(after.DurMs))
	}
	patches := map[*xmlx.Node]struct {
		attr  string
		value int
	}{}
	if tgt != nil && before.Shape != after.Shape {
		patches[tgt] = struct {
			attr  string
			value int
		}{"spid", after.Shape}
	}
	if behavior != nil && before.DurMs != after.DurMs {
		patches[behavior] = struct {
			attr  string
			value int
		}{"dur", after.DurMs}
	}
	if cond != nil && before.DelayMs != after.DelayMs {
		patches[cond] = struct {
			attr  string
			value int
		}{"delay", after.DelayMs}
	}
	var patch func(*xmlx.Node) xmlx.Node
	patch = func(n *xmlx.Node) xmlx.Node {
		result := *n
		if a, ok := patches[n]; ok {
			result.SetAttr("", "", a.attr, strconv.Itoa(a.value))
		}
		if len(n.Children) > 0 {
			result.Children = make([]xmlx.Node, len(n.Children))
			for i := range n.Children {
				result.Children[i] = patch(&n.Children[i])
			}
		}
		return result
	}
	if len(patches) > 0 {
		return patch(&out)
	}
	return out
}

func (p *Presentation) writeTiming(parent, original *xmlx.Node, t *Timing) xmlx.Node {
	n := dml.Element(parent, original, p.p, "p", "timing")
	before := p.readTiming(original)
	model := map[*xmlx.Node]Effect{}
	if before != nil {
		for _, effect := range before.Effects {
			model[effect.source] = effect
		}
	} else {
		n.Children = slices.Clone(t.Raw)
	}
	keep := map[*xmlx.Node]Effect{}
	var newEffects []Effect
	for _, effect := range t.Effects {
		if _, exists := model[effect.source]; exists {
			keep[effect.source] = effect
		} else {
			newEffects = append(newEffects, effect)
		}
	}
	maxID := 0
	var patch func(*xmlx.Node) (xmlx.Node, bool)
	patch = func(n *xmlx.Node) (xmlx.Node, bool) {
		if n.Is(p.p, "cTn") {
			maxID = max(maxID, n.Int("", "id"))
		}
		if prior, modeled := model[n]; modeled {
			next, ok := keep[n]
			if !ok {
				return xmlx.Node{}, false
			}
			if prior != next {
				return p.patchEffect(n, prior, next), true
			}
			// Continue walking to count time-node IDs in the effect.
		}
		out := *n
		if len(n.Children) > 0 {
			out.Children = make([]xmlx.Node, 0, len(n.Children))
			for i := range n.Children {
				old := &n.Children[i]
				if child, ok := patch(old); ok {
					out.Children = append(out.Children, child)
				}
			}
		}
		if (n.Is(p.p, "par") || n.Is(p.p, "seq") || n.Is(p.p, "excl")) &&
			n.Child(p.p, "cTn") != nil && out.Child(p.p, "cTn") == nil {
			return xmlx.Node{}, false
		}
		return out, true
	}
	if original != nil {
		n, _ = patch(original)
	}
	if len(newEffects) > 0 {
		tree := n.Child(p.p, "tnLst")
		list := dml.Element(&n, tree, p.p, "p", "tnLst")
		for _, effect := range newEffects {
			list.Children = append(slices.Clone(list.Children), p.newEffect(&list, effect, maxID+1))
			maxID += 2
		}
		if tree != nil {
			dml.ReplaceChild(&n, tree, list)
		} else {
			n.Children = append([]xmlx.Node{list}, n.Children...)
		}
	}
	return n
}

func (p *Presentation) newEffect(parent *xmlx.Node, e Effect, id int) xmlx.Node {
	par := p.node(parent, "par")
	tn := p.node(&par, "cTn")
	tn.SetAttr("", "", "id", strconv.Itoa(id))
	tn.SetAttr("", "", "presetClass", e.Kind)
	tn.SetAttr("", "", "presetID", e.Preset)
	tn.SetAttr("", "", "nodeType", triggerToNode(e.Trigger))
	start := p.node(&tn, "stCondLst")
	cond := p.node(&start, "cond")
	cond.SetAttr("", "", "delay", strconv.Itoa(e.DelayMs))
	start.Children = append(start.Children, cond)
	list := p.node(&tn, "childTnLst")
	anim := p.node(&list, "animEffect")
	transition := "in"
	if e.Kind == "exit" {
		transition = "out"
	}
	anim.SetAttr("", "", "transition", transition)
	anim.SetAttr("", "", "filter", "fade")
	bhvr := p.node(&anim, "cBhvr")
	duration := p.node(&bhvr, "cTn")
	duration.SetAttr("", "", "id", strconv.Itoa(id+1))
	duration.SetAttr("", "", "dur", strconv.Itoa(max(1, e.DurMs)))
	tgt := p.node(&bhvr, "tgtEl")
	shape := p.node(&tgt, "spTgt")
	shape.SetAttr("", "", "spid", strconv.Itoa(e.Shape))
	tgt.Children = append(tgt.Children, shape)
	bhvr.Children = append(bhvr.Children, duration, tgt)
	anim.Children = append(anim.Children, bhvr)
	list.Children = append(list.Children, anim)
	tn.Children = append(tn.Children, start, list)
	par.Children = append(par.Children, tn)
	return par
}
