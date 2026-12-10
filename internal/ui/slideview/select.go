package slideview

import (
	"math"
	"slices"
	"sort"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

type View struct {
	OnCheckpoint  func()
	Slide         *pptx.Slide
	Width, Height float64
	Selected      []int
	FrameFor      func(pptx.Shape) dml.Xfrm
	parents       []int
	undo, redo    []snapshot
}

func New(s *pptx.Slide, w, h float64) *View { return &View{Slide: s, Width: w, Height: h} }

func ShapeID(s pptx.Shape) int {
	switch x := s.(type) {
	case *pptx.SpShape:
		return x.ID
	case *pptx.Pic:
		return x.ID
	case *pptx.GraphicFrame:
		return x.ID
	case *pptx.Group:
		return x.ID
	case *pptx.RawShape:
		return x.ID
	}
	return 0
}

func Xfrm(s pptx.Shape) *dml.Xfrm {
	switch x := s.(type) {
	case *pptx.SpShape:
		return &x.Xfrm
	case *pptx.Pic:
		return &x.Xfrm
	case *pptx.GraphicFrame:
		return &x.Xfrm
	case *pptx.Group:
		return &x.Xfrm
	}
	return nil
}

func find(shapes []pptx.Shape, id int) pptx.Shape {
	for _, s := range shapes {
		if ShapeID(s) == id {
			return s
		}
	}
	return nil
}

func (v *View) active() *[]pptx.Shape {
	list := &v.Slide.Shapes
	for _, id := range v.parents {
		g, ok := find(*list, id).(*pptx.Group)
		if !ok {
			v.parents = nil
			return &v.Slide.Shapes
		}
		list = &g.Shapes
	}
	return list
}
func (v *View) Shapes() []pptx.Shape    { return *v.active() }
func (v *View) Shape(id int) pptx.Shape { return find(v.Shapes(), id) }

func (v *View) SelectAll() {
	v.Selected = v.Selected[:0]
	for _, shape := range v.Shapes() {
		if id := ShapeID(shape); id > 0 {
			v.Selected = append(v.Selected, id)
		}
	}
}
func (v *View) Frame(id int) Frame {
	s := v.Shape(id)
	if x := Xfrm(s); x != nil {
		if v.FrameFor != nil {
			return FrameOf(v.FrameFor(s))
		}
		return FrameOf(*x)
	}
	return Frame{}
}

// Local and World convert between the active group's coordinates and the slide.
func (v *View) Local(p Point) Point {
	list := v.Slide.Shapes
	for _, id := range v.parents {
		g, ok := find(list, id).(*pptx.Group)
		if !ok {
			break
		}
		p = groupLocal(g.Xfrm, p)
		list = g.Shapes
	}
	return p
}
func (v *View) World(p Point) Point {
	list := v.Slide.Shapes
	groups := make([]*pptx.Group, 0, len(v.parents))
	for _, id := range v.parents {
		g, ok := find(list, id).(*pptx.Group)
		if !ok {
			break
		}
		groups = append(groups, g)
		list = g.Shapes
	}
	for i := len(groups) - 1; i >= 0; i-- {
		p = groupWorld(groups[i].Xfrm, p)
	}
	return p
}
func groupLocal(g dml.Xfrm, p Point) Point {
	f := FrameOf(g)
	p = f.Local(p)
	if g.FlipH {
		p.X = f.W - p.X
	}
	if g.FlipV {
		p.Y = f.H - p.Y
	}
	if g.ChildExtCX > 0 && f.W != 0 {
		p.X *= float64(g.ChildExtCX) / f.W
	}
	if g.ChildExtCY > 0 && f.H != 0 {
		p.Y *= float64(g.ChildExtCY) / f.H
	}
	return p.Add(Point{float64(g.ChildOffX), float64(g.ChildOffY)})
}
func groupWorld(g dml.Xfrm, p Point) Point {
	f := FrameOf(g)
	p = p.Sub(Point{float64(g.ChildOffX), float64(g.ChildOffY)})
	if g.ChildExtCX > 0 {
		p.X *= f.W / float64(g.ChildExtCX)
	}
	if g.ChildExtCY > 0 {
		p.Y *= f.H / float64(g.ChildExtCY)
	}
	if g.FlipH {
		p.X = f.W - p.X
	}
	if g.FlipV {
		p.Y = f.H - p.Y
	}
	return f.World(p)
}

func (v *View) Hit(p Point) int {
	shapes := v.Shapes()
	p = v.Local(p)
	for i := len(shapes) - 1; i >= 0; i-- {
		id := ShapeID(shapes[i])
		if Xfrm(shapes[i]) != nil && v.Frame(id).Contains(p) {
			return id
		}
	}
	return 0
}

func (v *View) Pick(p Point, more bool) int {
	id := v.Hit(p)
	if !more {
		if id == 0 {
			v.Selected = nil
		} else if !slices.Contains(v.Selected, id) {
			v.Selected = []int{id}
		}
	} else if id != 0 {
		v.Toggle(id)
	}
	return id
}

func (v *View) Toggle(id int) {
	if i := slices.Index(v.Selected, id); i >= 0 {
		v.Selected = slices.Delete(v.Selected, i, i+1)
	} else {
		v.Selected = append(v.Selected, id)
	}
}

func (v *View) Marquee(a, b Point, extend []int) { v.MarqueeMode(a, b, extend, false) }

func (v *View) MarqueeMode(a, b Point, extend []int, intersect bool) {
	v.Selected = slices.Clone(extend)
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	right, bottom := max(a.X, b.X), max(a.Y, b.Y)
	for _, s := range v.Shapes() {
		if Xfrm(s) == nil {
			continue
		}
		id := ShapeID(s)
		f := v.Frame(id)
		inside := true
		var bounds Frame
		for i, h := range []Handle{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			p := v.World(h.Point(f))
			inside = inside && p.X >= x && p.X <= right && p.Y >= y && p.Y <= bottom
			point := Frame{X: p.X, Y: p.Y}
			if i == 0 {
				bounds = point
			} else {
				bounds = Union(bounds, point)
			}
		}
		if intersect {
			inside = bounds.X <= right && bounds.X+bounds.W >= x && bounds.Y <= bottom && bounds.Y+bounds.H >= y
		}
		if inside && !slices.Contains(v.Selected, id) {
			v.Selected = append(v.Selected, id)
		}
	}
}

func (v *View) Cycle(backward bool) {
	var ids []int
	for _, s := range v.Shapes() {
		if Xfrm(s) != nil {
			ids = append(ids, ShapeID(s))
		}
	}
	if len(ids) == 0 {
		return
	}
	index := -1
	if len(v.Selected) > 0 {
		index = slices.Index(ids, v.Selected[0])
	}
	if backward {
		if index < 0 {
			index = 0
		}
		index = (index + len(ids) - 1) % len(ids)
	} else {
		index = (index + 1) % len(ids)
	}
	v.Selected = []int{ids[index]}
}

func (v *View) EnterGroup(id int) bool {
	if _, ok := v.Shape(id).(*pptx.Group); !ok {
		return false
	}
	v.parents = append(v.parents, id)
	v.Selected = nil
	return true
}
func (v *View) ExitGroup() bool {
	if len(v.parents) == 0 {
		return false
	}
	i := len(v.parents) - 1
	v.Selected = []int{v.parents[i]}
	v.parents = v.parents[:i]
	return true
}

func (v *View) SetFrame(id int, f Frame) {
	if x := Xfrm(v.Shape(id)); x != nil {
		f.Write(x)
		v.Slide.Touch()
	}
}

func (v *View) Move(delta Point) bool {
	if len(v.Selected) == 0 || delta == (Point{}) {
		return false
	}
	v.Checkpoint()
	for _, id := range v.Selected {
		f := v.Frame(id)
		f.X += delta.X
		f.Y += delta.Y
		v.SetFrame(id, f)
	}
	return true
}

func (v *View) Align(how string) bool { return v.AlignRelative(how, "") }

func (v *View) AlignRelative(how, relative string) bool {
	if len(v.Selected) == 0 {
		return false
	}
	type item struct {
		id            int
		frame, bounds Frame
	}
	var items []item
	target := Frame{W: v.Width, H: v.Height}
	for _, id := range v.Selected {
		if Xfrm(v.Shape(id)) != nil {
			f := v.Frame(id)
			items = append(items, item{id, f, f.Bounds()})
		}
	}
	if len(items) == 0 {
		return false
	}
	if relative == "Last" {
		target = items[len(items)-1].bounds
	} else if len(items) > 1 && relative != "Slide" {
		target = items[0].bounds
		for _, in := range items[1:] {
			target = Union(target, in.bounds)
		}
	}
	if (how == "distH" || how == "distV") && len(items) < 3 {
		return false
	}
	v.Checkpoint()
	switch how {
	case "distH", "distV":
		vertical := how == "distV"
		start := func(i item) float64 {
			if vertical {
				return i.bounds.Y
			}
			return i.bounds.X
		}
		size := func(i item) float64 {
			if vertical {
				return i.bounds.H
			}
			return i.bounds.W
		}
		sort.SliceStable(items, func(i, j int) bool { return start(items[i]) < start(items[j]) })
		total := 0.0
		for _, in := range items {
			total += size(in)
		}
		first, last := items[0], items[len(items)-1]
		gap := (start(last) + size(last) - start(first) - total) / float64(len(items)-1)
		next := start(first) + size(first) + gap
		for _, in := range items[1 : len(items)-1] {
			f := in.frame
			if vertical {
				f.Y += next - start(in)
			} else {
				f.X += next - start(in)
			}
			v.SetFrame(in.id, f)
			next += size(in) + gap
		}
	default:
		for _, in := range items {
			f, b := in.frame, in.bounds
			switch how {
			case "left":
				f.X += target.X - b.X
			case "center":
				f.X += target.Center().X - b.Center().X
			case "right":
				f.X += target.X + target.W - b.X - b.W
			case "top":
				f.Y += target.Y - b.Y
			case "middle":
				f.Y += target.Center().Y - b.Center().Y
			case "bottom":
				f.Y += target.Y + target.H - b.Y - b.H
			}
			v.SetFrame(in.id, f)
		}
	}
	return true
}

func (v *View) ZOrder(how string) bool {
	if len(v.Selected) == 0 {
		return false
	}
	v.Checkpoint()
	objects := v.active()
	moving := func(s pptx.Shape) bool { return slices.Contains(v.Selected, ShapeID(s)) }
	switch how {
	case "top", "bottom":
		var selected, other []pptx.Shape
		for _, s := range *objects {
			if moving(s) {
				selected = append(selected, s)
			} else {
				other = append(other, s)
			}
		}
		if how == "top" {
			*objects = append(other, selected...)
		} else {
			*objects = append(selected, other...)
		}
	case "forward":
		for i := len(*objects) - 2; i >= 0; i-- {
			if moving((*objects)[i]) && !moving((*objects)[i+1]) {
				(*objects)[i], (*objects)[i+1] = (*objects)[i+1], (*objects)[i]
			}
		}
	case "backward":
		for i := 1; i < len(*objects); i++ {
			if moving((*objects)[i]) && !moving((*objects)[i-1]) {
				(*objects)[i], (*objects)[i-1] = (*objects)[i-1], (*objects)[i]
			}
		}
	}
	v.Slide.Touch()
	return true
}

func (v *View) Add(shape pptx.Shape) {
	list := v.active()
	v.Slide.AddShape(shape)
	if len(v.parents) > 0 {
		v.Slide.Shapes = v.Slide.Shapes[:len(v.Slide.Shapes)-1]
		*list = append(*list, shape)
	}
	v.Selected = []int{ShapeID(shape)}
}

func (v *View) Delete() bool {
	if len(v.Selected) == 0 {
		return false
	}
	v.Checkpoint()
	for _, id := range v.Selected {
		v.Slide.RemoveShape(id)
	}
	v.Selected = nil
	return true
}

func (v *View) Copy() []pptx.Shape {
	var list []pptx.Shape
	for _, s := range v.Shapes() {
		if slices.Contains(v.Selected, ShapeID(s)) {
			list = append(list, s)
		}
	}
	return CloneShapes(list)
}
func (v *View) Paste(shapes []pptx.Shape, duplicate bool) bool {
	if len(shapes) == 0 {
		return false
	}
	v.Checkpoint()
	var added []int
	for _, s := range CloneShapes(shapes) {
		x := Xfrm(s)
		if x == nil {
			continue
		}
		if duplicate || slices.ContainsFunc(v.Shapes(), func(s pptx.Shape) bool {
			p := Xfrm(s)
			return p != nil && p.OffX == x.OffX && p.OffY == x.OffY
		}) {
			x.OffX += int64(v.Width * .02)
			x.OffY += int64(v.Height * .02)
		}
		if a, ok := s.(*pptx.SpShape); ok {
			a.Placeholder = nil
		}
		v.Add(s)
		added = append(added, ShapeID(s))
	}
	v.Selected = added
	return len(added) > 0
}

func (v *View) Group() bool {
	if len(v.Selected) < 2 {
		return false
	}
	var shapes []pptx.Shape
	var bounds Frame
	list := v.active()
	for _, s := range *list {
		id := ShapeID(s)
		if !slices.Contains(v.Selected, id) || Xfrm(s) == nil {
			continue
		}
		f := v.Frame(id)
		if len(shapes) == 0 {
			bounds = f.Bounds()
		} else {
			bounds = Union(bounds, f.Bounds())
		}
		shapes = append(shapes, s)
	}
	if len(shapes) < 2 {
		return false
	}
	v.Checkpoint()
	for _, s := range shapes {
		v.Frame(ShapeID(s)).Write(Xfrm(s))
	}
	*list = slices.DeleteFunc(*list, func(s pptx.Shape) bool { return slices.Contains(shapes, s) })
	var x dml.Xfrm
	bounds.Write(&x)
	x.ChildOffX, x.ChildOffY, x.ChildExtCX, x.ChildExtCY = x.OffX, x.OffY, x.ExtCX, x.ExtCY
	v.Add(&pptx.Group{Name: i18n.T("slides.anim.group"), Xfrm: x, Shapes: shapes})
	return true
}

func (v *View) Ungroup() bool {
	if len(v.Selected) != 1 {
		return false
	}
	g, ok := v.Shape(v.Selected[0]).(*pptx.Group)
	if !ok {
		return false
	}
	v.Checkpoint()
	for _, child := range g.Shapes {
		x := Xfrm(child)
		if x == nil {
			continue
		}
		f := FrameOf(*x)
		p := groupWorld(g.Xfrm, f.Center())
		u := groupWorld(g.Xfrm, f.World(Point{f.W, f.H / 2})).Sub(p)
		q := groupWorld(g.Xfrm, f.World(Point{f.W / 2, f.H})).Sub(p)
		w, h := math.Hypot(u.X, u.Y)*2, math.Hypot(q.X, q.Y)*2
		f = Frame{X: p.X - w/2, Y: p.Y - h/2, W: w, H: h, Rotation: math.Mod(math.Atan2(u.Y, u.X)*180/math.Pi+360, 360)}
		f.Write(x)
		x.FlipH = x.FlipH != g.Xfrm.FlipH
		x.FlipV = x.FlipV != g.Xfrm.FlipV
	}
	list := v.active()
	i := slices.Index(*list, pptx.Shape(g))
	*list = slices.Replace(*list, i, i+1, g.Shapes...)
	v.Selected = nil
	for _, s := range g.Shapes {
		v.Selected = append(v.Selected, ShapeID(s))
	}
	v.Slide.Touch()
	return true
}

func (v *View) EqualSize(dimension string) bool {
	if len(v.Selected) < 2 {
		return false
	}
	ref := v.Frame(v.Selected[len(v.Selected)-1])
	if ref.W == 0 || ref.H == 0 {
		return false
	}
	v.Checkpoint()
	for _, id := range v.Selected[:len(v.Selected)-1] {
		if Xfrm(v.Shape(id)) == nil {
			continue
		}
		frame := v.Frame(id)
		if dimension != "Height" {
			frame.W = ref.W
		}
		if dimension != "Width" {
			frame.H = ref.H
		}
		v.SetFrame(id, frame)
	}
	return true
}
