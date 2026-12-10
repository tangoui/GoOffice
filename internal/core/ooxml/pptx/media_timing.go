package pptx

import (
	"slices"
	"strconv"
	"time"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

type TransitionSound struct {
	RelID string
	Name  string
	Loop  bool
	Stop  bool
}

func (s *Slide) SetAdvanceTime(d time.Duration) {
	if s.Transition == nil {
		s.Transition = &Transition{}
	}
	ms := int(min(max(d.Milliseconds(), 0), 1<<31-1))
	s.Transition.AdvanceMs = &ms
	s.Touch()
}

func (s *Slide) AdvanceTime() (time.Duration, bool) {
	if s.Transition == nil || s.Transition.AdvanceMs == nil {
		return 0, false
	}
	return time.Duration(*s.Transition.AdvanceMs) * time.Millisecond, true
}

func (s *Slide) SetTransitionSound(name string, data []byte) error {
	var sound *TransitionSound
	if len(data) > 0 {
		id, _, err := s.linkMedia(AudioMedia, name, data)
		if err != nil {
			return err
		}
		sound = &TransitionSound{RelID: id, Name: name}
	}
	if s.Transition == nil {
		if sound == nil {
			return nil
		}
		s.Transition = &Transition{}
	}
	s.Transition.Sound = sound
	s.Touch()
	return nil
}

func (s *Slide) TransitionAudio() MediaAsset {
	if s.pres == nil || s.Transition == nil || s.Transition.Sound == nil {
		return MediaAsset{}
	}
	sound := s.Transition.Sound
	return s.mediaAsset(sound.RelID, sound.Name, s.pres.r+"/audio")
}

// CopyTransitionEffect applies another slide's effect and sound. Each
// destination keeps its own recorded advance time.
func (s *Slide) CopyTransitionEffect(source *Slide) error {
	if source == s {
		return nil
	}
	var copy Transition
	if s.Transition != nil {
		copy.AdvanceMs = s.Transition.AdvanceMs
	}
	if t := source.Transition; t != nil {
		copy.Kind, copy.Direction, copy.DurMs = t.Kind, t.Direction, t.DurMs
		if t.Sound != nil {
			sound := *t.Sound
			if asset := source.TransitionAudio(); asset.part != nil {
				id, _, err := s.linkMedia(AudioMedia, "sound"+asset.Extension, asset.Data())
				if err != nil {
					return err
				}
				sound.RelID = id
			} else if !sound.Stop {
				sound.RelID = ""
			}
			if sound.Stop || sound.RelID != "" {
				copy.Sound = &sound
			}
		}
	}
	if copy.Kind == "" && copy.AdvanceMs == nil && copy.Sound == nil {
		s.Transition = nil
	} else {
		s.Transition = &copy
	}
	s.Touch()
	return nil
}

func (p *Presentation) readTransitionMedia(n *xmlx.Node, t *Transition) {
	if ms, err := strconv.Atoi(n.Get("", "advTm")); err == nil && ms >= 0 && ms <= 1<<31-1 {
		t.AdvanceMs = &ms
	}
	action := n.Child(p.p, "sndAc")
	switch {
	case action.Child(p.p, "endSnd") != nil:
		t.Sound = &TransitionSound{Stop: true}
	case action.Child(p.p, "stSnd") != nil:
		start := action.Child(p.p, "stSnd")
		file := start.Child(p.p, "snd")
		loop := start.Get("", "loop")
		t.Sound = &TransitionSound{RelID: file.Get(p.r, "embed"), Name: file.Get("", "name"), Loop: loop == "1" || loop == "true"}
	}
}

func (p *Presentation) writeTransitionMedia(n *xmlx.Node, before *Transition, after Transition) {
	if after.AdvanceMs != nil {
		n.SetAttr("", "", "advTm", strconv.Itoa(*after.AdvanceMs))
	} else if before != nil && before.AdvanceMs != nil {
		n.DelAttr("", "advTm")
	}
	if before != nil && before.Sound != nil && after.Sound != nil && *before.Sound == *after.Sound {
		return
	}
	prior := n.Child(p.p, "sndAc")
	if after.Sound == nil {
		if before != nil && before.Sound != nil {
			dml.RemoveChild(n, prior)
		}
		return
	}
	action := p.node(n, "sndAc")
	if after.Sound.Stop {
		action.Children = []xmlx.Node{p.node(&action, "endSnd")}
	} else {
		start := p.node(&action, "stSnd")
		if after.Sound.Loop {
			start.SetAttr("", "", "loop", "1")
		}
		file := p.node(&start, "snd")
		file.SetAttr(p.r, "r", "embed", after.Sound.RelID)
		file.SetAttr("", "", "name", after.Sound.Name)
		start.Children = []xmlx.Node{file}
		action.Children = []xmlx.Node{start}
	}
	if prior != nil {
		dml.ReplaceChild(n, prior, action)
	} else {
		dml.InsertBefore(n, action, func(n *xmlx.Node) bool { return n.Is(p.p, "extLst") })
	}
}

func (p *Presentation) automaticMedia(timing *xmlx.Node) map[int]bool {
	out := map[int]bool{}
	var walk func(*xmlx.Node)
	walk = func(n *xmlx.Node) {
		if n.Is(p.p, "audio") || n.Is(p.p, "video") {
			media := n.Child(p.p, "cMediaNode")
			cond := media.Child(p.p, "cTn").Child(p.p, "stCondLst").Child(p.p, "cond")
			target := media.Child(p.p, "tgtEl").Child(p.p, "spTgt")
			if target != nil && cond != nil && cond.Get("", "evt") == "" && cond.Get("", "delay") == "0" {
				out[target.Int("", "spid")] = true
			}
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	if timing != nil {
		walk(timing)
	}
	return out
}

// Narration uses a standard autonomous audio node. Existing animation timing
// trees are retained and slide-local node IDs are allocated above their IDs.
func (p *Presentation) writeMediaTiming(root *xmlx.Node, slide *Slide) {
	old := root.Child(p.p, "timing")
	if len(slide.Media()) == 0 && old == nil {
		return
	}
	media := slide.Media()
	targets := map[int]SlideMedia{}
	walkShapes(slide.Shapes, func(shape Shape) { targets[shapeID(shape)] = SlideMedia{} })
	for _, item := range media {
		targets[item.Picture.ID] = item
	}
	timing := dml.Element(root, old, p.p, "p", "timing")
	var maxID int
	var patch func(*xmlx.Node) (xmlx.Node, bool)
	patch = func(n *xmlx.Node) (xmlx.Node, bool) {
		if n.Is(p.p, "audio") || n.Is(p.p, "video") {
			id := n.Child(p.p, "cMediaNode").Child(p.p, "tgtEl").Child(p.p, "spTgt").Int("", "spid")
			if _, exists := targets[id]; id > 0 && !exists {
				return xmlx.Node{}, false
			}
		}
		if n.Is(p.p, "cTn") {
			maxID = max(maxID, n.Int("", "id"))
		}
		out := *n
		if len(n.Children) > 0 {
			out.Children = make([]xmlx.Node, 0, len(n.Children))
			for i := range n.Children {
				if child, keep := patch(&n.Children[i]); keep {
					out.Children = append(out.Children, child)
				}
			}
		}
		return out, true
	}
	if old != nil {
		timing, _ = patch(old)
	}
	listed := p.automaticMedia(&timing)
	for _, item := range media {
		if (item.Kind != NarrationMedia && item.Kind != BackgroundMedia) || listed[item.Picture.ID] {
			continue
		}
		top := timing.Child(p.p, "tnLst")
		list := dml.Element(&timing, top, p.p, "p", "tnLst")
		var existing *xmlx.Node
		for i := range list.Children {
			node := &list.Children[i]
			if node.Child(p.p, "cTn").Get("", "nodeType") == "tmRoot" {
				existing = node
				break
			}
		}
		wrapper := dml.Element(&list, existing, p.p, "p", "par")
		priorTimeRoot := wrapper.Child(p.p, "cTn")
		timeRoot := dml.Element(&wrapper, priorTimeRoot, p.p, "p", "cTn")
		if priorTimeRoot == nil {
			maxID++
			timeRoot.SetAttr("", "", "id", strconv.Itoa(maxID))
			timeRoot.SetAttr("", "", "dur", "indefinite")
			timeRoot.SetAttr("", "", "restart", "never")
			timeRoot.SetAttr("", "", "nodeType", "tmRoot")
		}
		priorChildren := timeRoot.Child(p.p, "childTnLst")
		children := dml.Element(&timeRoot, priorChildren, p.p, "p", "childTnLst")
		maxID++
		node := p.narrationNode(&children, item.Picture.ID, maxID)
		if item.Kind == BackgroundMedia {
			media := node.Child(p.p, "cMediaNode")
			media.SetAttr("", "", "numSld", strconv.Itoa(len(p.Slides)))
			media.Child(p.p, "cTn").SetAttr("", "", "repeatCount", "indefinite")
		}
		children.Children = append(slices.Clone(children.Children), node)
		dml.ReplaceChild(&timeRoot, priorChildren, children)
		dml.ReplaceChild(&wrapper, priorTimeRoot, timeRoot)
		dml.ReplaceChild(&list, existing, wrapper)
		if top == nil {
			dml.InsertBefore(&timing, list, func(*xmlx.Node) bool { return true })
		} else {
			dml.ReplaceChild(&timing, top, list)
		}
	}
	if old != nil {
		dml.ReplaceChild(root, old, timing)
	} else if len(timing.Children) > 0 {
		dml.InsertBefore(root, timing, func(n *xmlx.Node) bool { return n.Is(p.p, "extLst") })
	}
}

func (p *Presentation) narrationNode(parent *xmlx.Node, shapeID, id int) xmlx.Node {
	audio := p.node(parent, "audio")
	media := p.node(&audio, "cMediaNode")
	media.SetAttr("", "", "showWhenStopped", "0")
	tn := p.node(&media, "cTn")
	tn.SetAttr("", "", "id", strconv.Itoa(id))
	tn.SetAttr("", "", "dur", "media")
	tn.SetAttr("", "", "fill", "hold")
	start := p.node(&tn, "stCondLst")
	cond := p.node(&start, "cond")
	cond.SetAttr("", "", "delay", "0")
	start.Children = []xmlx.Node{cond}
	tn.Children = []xmlx.Node{start}
	target := p.node(&media, "tgtEl")
	shape := p.node(&target, "spTgt")
	shape.SetAttr("", "", "spid", strconv.Itoa(shapeID))
	target.Children = []xmlx.Node{shape}
	media.Children = []xmlx.Node{tn, target}
	audio.Children = []xmlx.Node{media}
	return audio
}
