package diagram

type PositionedNode struct {
	Node
	Bounds      Rect
	HasChildren bool
}

type Scene struct {
	Type   Type
	Nodes  []PositionedNode
	Edges  [][]Point
	Bounds Rect
}

func (d *Document) Layout() Scene {
	scene := Scene{Type: d.Type, Bounds: Rect{W: 560, H: 320}}
	if d.Type == Mind {
		scene.layoutMind(d.Nodes)
	} else {
		index := make(map[int]int, len(d.Nodes))
		for _, n := range d.Nodes {
			index[n.ID] = len(scene.Nodes)
			scene.add(n, n.Position, false)
		}
		for _, e := range d.Edges {
			path := route(scene.Nodes, index[e.From], index[e.To])
			scene.Edges = append(scene.Edges, path)
			for _, p := range path {
				scene.include(p)
			}
		}
	}
	return scene
}

func (s *Scene) include(p Point) {
	x1, y1 := max(s.Bounds.X+s.Bounds.W, p.X+24), max(s.Bounds.Y+s.Bounds.H, p.Y+24)
	s.Bounds.X, s.Bounds.Y = min(s.Bounds.X, p.X-16), min(s.Bounds.Y, p.Y-16)
	s.Bounds.W, s.Bounds.H = x1-s.Bounds.X, y1-s.Bounds.Y
}

func (s *Scene) add(n Node, p Point, children bool) {
	s.Nodes = append(s.Nodes, PositionedNode{n, Rect{p.X, p.Y, NodeWidth, NodeHeight}, children})
	s.include(p)
	s.include(Point{p.X + NodeWidth, p.Y + NodeHeight})
}

func (s *Scene) layoutMind(nodes []Node) {
	if len(nodes) == 0 {
		return
	}
	children := make(map[int][]Node)
	for _, n := range nodes {
		children[n.Parent] = append(children[n.Parent], n)
	}
	const pitch = NodeHeight + 24
	nextY := 32
	var place func(Node, int) Point
	place = func(node Node, depth int) Point {
		x := 32 + depth*(NodeWidth+64)
		y := nextY
		index := len(s.Nodes)
		s.Nodes = append(s.Nodes, PositionedNode{})
		descendants := children[node.ID]
		if node.Collapsed || len(descendants) == 0 {
			nextY += pitch
		} else {
			points := make([]Point, 0, len(descendants))
			for _, child := range descendants {
				points = append(points, place(child, depth+1))
			}
			y = (points[0].Y + points[len(points)-1].Y) / 2
			for _, p := range points {
				start := Point{x + NodeWidth, y + NodeHeight/2}
				end := Point{p.X, p.Y + NodeHeight/2}
				mid := (start.X + end.X) / 2
				s.Edges = append(s.Edges, []Point{start, {mid, start.Y}, {mid, end.Y}, end})
			}
		}
		s.Nodes[index] = PositionedNode{node, Rect{x, y, NodeWidth, NodeHeight}, len(descendants) > 0}
		s.include(Point{x + NodeWidth, y + NodeHeight})
		return Point{x, y}
	}
	place(nodes[0], 0)
}

func intersects(a, b Point, r Rect) bool {
	return min(a.X, b.X) <= r.X+r.W && max(a.X, b.X) >= r.X &&
		min(a.Y, b.Y) <= r.Y+r.H && max(a.Y, b.Y) >= r.Y
}

func route(nodes []PositionedNode, from, to int) []Point {
	a, b := nodes[from].Bounds, nodes[to].Bounds
	const gap = 16
	// Route in a rotated coordinate system when the vertical separation dominates.
	vertical := abs(b.Y-a.Y) > abs(b.X-a.X)
	transpose := func(r Rect) Rect { return Rect{r.Y, r.X, r.H, r.W} }
	if vertical {
		a, b = transpose(a), transpose(b)
	}
	reversed := a.X > b.X
	if reversed {
		a, b = b, a
	}
	start, end := Point{a.X + a.W, a.Y + a.H/2}, Point{b.X, b.Y + b.H/2}
	if a.X+a.W > b.X {
		if a.Y > b.Y {
			a, b = b, a
			reversed = !reversed
		}
		start, end = Point{a.X + a.W, a.Y + a.H/2}, Point{b.X + b.W, b.Y + b.H/2}
	}
	exit, enter := Point{start.X + gap, start.Y}, Point{end.X - gap, end.Y}
	if end.X == b.X+b.W {
		enter.X = end.X + gap
	}
	var obstacles []Rect
	for i, n := range nodes {
		if i == from || i == to {
			continue
		}
		r := n.Bounds
		if vertical {
			r = transpose(r)
		}
		obstacles = append(obstacles, r)
	}
	clear := func(path []Point) bool {
		for i := 1; i < len(path); i++ {
			for _, r := range obstacles {
				if intersects(path[i-1], path[i], r) {
					return false
				}
			}
		}
		return true
	}
	mid := (exit.X + enter.X) / 2
	best := []Point{start, exit, {mid, exit.Y}, {mid, enter.Y}, enter, end}
	if !clear(best) {
		cost := int(^uint(0) >> 1)
		for _, r := range obstacles {
			for _, y := range []int{r.Y - gap, r.Y + r.H + gap} {
				distance := abs(exit.Y-y) + abs(enter.Y-y)
				candidate := []Point{start, exit, {exit.X, y}, {enter.X, y}, enter, end}
				if distance < cost && clear(candidate) {
					best, cost = candidate, distance
				}
			}
		}
	}
	var result []Point
	for i, p := range best {
		if reversed {
			p = best[len(best)-1-i]
		}
		if vertical {
			p = Point{p.Y, p.X}
		}
		if len(result) == 0 || result[len(result)-1] != p {
			result = append(result, p)
		}
	}
	return result
}

func Arrow(path []Point) [3]Point {
	end, prev := path[len(path)-1], path[len(path)-2]
	dx, dy := end.X-prev.X, end.Y-prev.Y
	length := abs(dx) + abs(dy)
	dx, dy = dx*8/length, dy*8/length
	return [3]Point{end, {end.X - dx - dy/2, end.Y - dy + dx/2}, {end.X - dx + dy/2, end.Y - dy - dx/2}}
}

func Outline(shape Shape, r Rect) []Point {
	switch shape {
	case Decision:
		return []Point{{r.X + r.W/2, r.Y}, {r.X + r.W, r.Y + r.H/2}, {r.X + r.W/2, r.Y + r.H}, {r.X, r.Y + r.H/2}}
	case Data:
		return []Point{{r.X + 14, r.Y}, {r.X + r.W, r.Y}, {r.X + r.W - 14, r.Y + r.H}, {r.X, r.Y + r.H}}
	}
	return nil
}
