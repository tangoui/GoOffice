package pptx

import (
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

var transitions = []string{"blinds", "checker", "circle", "comb", "cover", "cut", "diamond", "dissolve", "fade", "newsflash",
	"plus", "pull", "push", "random", "randomBar", "split", "strips", "wedge", "wheel", "wipe", "zoom"}

func (p *Presentation) readTransition(n *xmlx.Node) *Transition {
	if n == nil {
		return nil
	}
	out := &Transition{DurMs: n.Int(p14, "dur")}
	p.readTransitionMedia(n, out)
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
	p.writeTransitionMedia(&n, before, t)
	return n
}

func (p *Presentation) readTiming(n *xmlx.Node) *Timing {
	if n == nil {
		return nil
	}
	out := &Timing{Raw: slices.Clone(n.Children)}
	builds := p.paragraphBuilds(n)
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
					id := target.Int("", "spid")
					out.Effects = append(out.Effects, Effect{Shape: id, Kind: class, Preset: n.Get("", "presetID"),
						Trigger: trigger, DurMs: dur, DelayMs: n.Child(p.p, "stCondLst").Child(p.p, "cond").Int("", "delay"),
						TextBuild: p.readTextBuild(n, builds[id]), source: n})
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
		if n.Is(p.p, "animEffect") && (before.Kind != after.Kind || before.Preset != after.Preset) {
			result.SetAttr("", "", "filter", effectFilter(after.Preset))
			if after.Kind == "exit" {
				result.SetAttr("", "", "transition", "out")
			} else {
				result.SetAttr("", "", "transition", "in")
			}
		}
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
	if len(patches) > 0 || before.Kind != after.Kind || before.Preset != after.Preset {
		out = patch(&out)
	}
	if before.TextBuild != after.TextBuild {
		p.writeTextIteration(&out, after.TextBuild)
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
	rebuild := before == nil || len(before.Effects) != len(t.Effects)
	if !rebuild {
		for i, effect := range t.Effects {
			if effect.source != before.Effects[i].source {
				rebuild = true
				break
			}
		}
	}
	keep := map[*xmlx.Node]Effect{}
	if !rebuild {
		for _, effect := range t.Effects {
			keep[effect.source] = effect
		}
	}
	maxID := 0
	var countIDs func(*xmlx.Node)
	countIDs = func(n *xmlx.Node) {
		if n.Is(p.p, "cTn") {
			maxID = max(maxID, n.Int("", "id"))
		}
		for i := range n.Children {
			countIDs(&n.Children[i])
		}
	}
	countIDs(&n)
	var patch func(*xmlx.Node) (xmlx.Node, bool)
	patch = func(n *xmlx.Node) (xmlx.Node, bool) {
		if prior, modeled := model[n]; modeled {
			next, exists := keep[n]
			if !exists {
				return xmlx.Node{}, false
			}
			if prior != next {
				return p.patchEffect(n, prior, next), true
			}
		}
		out := *n
		if len(n.Children) > 0 {
			out.Children = make([]xmlx.Node, 0, len(n.Children))
			for i := range n.Children {
				if child, ok := patch(&n.Children[i]); ok {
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
	p.writeParagraphBuilds(&n, t)
	if !rebuild || len(t.Effects) == 0 {
		return n
	}

	appendEffects := func(list *xmlx.Node) {
		for _, effect := range t.Effects {
			prior, found := model[effect.source]
			if !found {
				list.Children = append(list.Children, p.newEffect(list, effect, maxID+1))
				maxID += 2
				continue
			}
			par := p.node(list, "par")
			par.Children = []xmlx.Node{p.patchEffect(effect.source, prior, effect)}
			list.Children = append(list.Children, par)
		}
	}
	var place func(*xmlx.Node) bool
	place = func(node *xmlx.Node) bool {
		if node.Is(p.p, "cTn") && node.Get("", "nodeType") == "mainSeq" {
			old := node.Child(p.p, "childTnLst")
			list := dml.Element(node, old, p.p, "p", "childTnLst")
			list.Children = slices.Clone(list.Children)
			appendEffects(&list)
			dml.ReplaceChild(node, old, list)
			return true
		}
		for i := range node.Children {
			if place(&node.Children[i]) {
				return true
			}
		}
		return false
	}
	if place(&n) {
		return n
	}
	old := n.Child(p.p, "tnLst")
	top := dml.Element(&n, old, p.p, "p", "tnLst")
	par := p.node(&top, "par")
	root := p.node(&par, "cTn")
	root.SetAttr("", "", "id", strconv.Itoa(maxID+1))
	root.SetAttr("", "", "dur", "indefinite")
	root.SetAttr("", "", "restart", "never")
	root.SetAttr("", "", "nodeType", "tmRoot")
	child := p.node(&root, "childTnLst")
	seq := p.node(&child, "seq")
	seq.SetAttr("", "", "concurrent", "1")
	seq.SetAttr("", "", "nextAc", "seek")
	main := p.node(&seq, "cTn")
	main.SetAttr("", "", "id", strconv.Itoa(maxID+2))
	main.SetAttr("", "", "dur", "indefinite")
	main.SetAttr("", "", "nodeType", "mainSeq")
	maxID += 2
	list := p.node(&main, "childTnLst")
	appendEffects(&list)
	main.Children = []xmlx.Node{list}
	seq.Children = []xmlx.Node{main}
	child.Children = []xmlx.Node{seq}
	root.Children = []xmlx.Node{child}
	par.Children = []xmlx.Node{root}
	top.Children = append(slices.Clone(top.Children), par)
	if old != nil {
		dml.ReplaceChild(&n, old, top)
	} else {
		n.Children = append([]xmlx.Node{top}, n.Children...)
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
	anim.SetAttr("", "", "filter", effectFilter(e.Preset))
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
	p.writeTextIteration(&tn, e.TextBuild)
	par.Children = append(par.Children, tn)
	return par
}

func effectFilter(preset string) string {
	switch preset {
	case "22":
		return "wipe(right)"
	case "23":
		return "image"
	default:
		return "fade"
	}
}
