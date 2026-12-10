package formula

import "onepage-office/internal/core/sheet/internal/address"

// A Formula pairs a cell with its references after sheet names are resolved.
type Formula struct {
	Cell address.Ref
	Refs []address.Range
}

type area struct {
	owner address.Ref
	rng   address.Range
}

// Graph indexes dependencies in both directions. Range references are stored
// as rectangles, so even a full-column reference requires constant storage.
type Graph struct {
	edges  map[address.Ref][]address.Ref
	points map[address.Ref][]address.Ref
	areas  map[string][]area
}

func NewGraph(formulas []Formula) *Graph {
	g := &Graph{
		edges:  make(map[address.Ref][]address.Ref, len(formulas)),
		points: make(map[address.Ref][]address.Ref),
		areas:  make(map[string][]area),
	}
	bySheet := make(map[string][]address.Ref)
	for _, f := range formulas {
		bySheet[f.Cell.Sheet] = append(bySheet[f.Cell.Sheet], f.Cell)
		g.edges[f.Cell] = nil
	}
	for _, f := range formulas {
		for _, rng := range f.Refs {
			if rng.Start == rng.End {
				g.points[rng.Start] = append(g.points[rng.Start], f.Cell)
				if g.Has(rng.Start) {
					g.edges[f.Cell] = append(g.edges[f.Cell], rng.Start)
				}
				continue
			}
			g.areas[rng.Start.Sheet] = append(g.areas[rng.Start.Sheet], area{f.Cell, rng})
			for _, cell := range bySheet[rng.Start.Sheet] {
				if contains(rng, cell) {
					g.edges[f.Cell] = append(g.edges[f.Cell], cell)
				}
			}
		}
	}
	return g
}

func (g *Graph) Has(r address.Ref) bool {
	_, ok := g.edges[r]
	return ok
}

func (g *Graph) Dependencies(r address.Ref) []address.Ref { return g.edges[r] }

func contains(rng address.Range, p address.Ref) bool {
	top, left, bottom, right := rng.Limits()
	return p.Row >= top && p.Row <= bottom && p.Col >= left && p.Col <= right
}

// Affected returns formulas reachable from the supplied dirty cells. Nil
// dirtiness is a full recalculation.
func (g *Graph) Affected(dirty []address.Ref) []address.Ref {
	if dirty == nil {
		all := make([]address.Ref, 0, len(g.edges))
		for cell := range g.edges {
			all = append(all, cell)
		}
		return all
	}
	seen := make(map[address.Ref]bool)
	queue := make([]address.Ref, 0, len(dirty))
	add := func(cell address.Ref) {
		if !seen[cell] {
			seen[cell] = true
			queue = append(queue, cell)
		}
	}
	for _, cell := range dirty {
		add(cell)
	}
	for i := 0; i < len(queue); i++ {
		cell := queue[i]
		for _, dst := range g.points[cell] {
			add(dst)
		}
		for _, a := range g.areas[cell.Sheet] {
			if contains(a.rng, cell) {
				add(a.owner)
			}
		}
	}
	out := queue[:0]
	for _, cell := range queue {
		if g.Has(cell) {
			out = append(out, cell)
		}
	}
	return out
}

// Cycles returns the formulas in strongly connected components, including
// self-references. A formula that only depends on a cycle is excluded.
func (g *Graph) Cycles() map[address.Ref]bool {
	next := 1
	indices := make(map[address.Ref]int)
	low := make(map[address.Ref]int)
	pending := make(map[address.Ref]bool)
	cyclic := make(map[address.Ref]bool)
	var stack []address.Ref
	var visit func(address.Ref)
	visit = func(cell address.Ref) {
		indices[cell], low[cell] = next, next
		next++
		stack = append(stack, cell)
		pending[cell] = true
		self := false
		for _, dep := range g.edges[cell] {
			self = self || cell == dep
			if indices[dep] == 0 {
				visit(dep)
				low[cell] = min(low[cell], low[dep])
			} else if pending[dep] {
				low[cell] = min(low[cell], indices[dep])
			}
		}
		if low[cell] != indices[cell] {
			return
		}
		last := len(stack) - 1
		isCycle := stack[last] != cell || self
		for ; last >= 0; last-- {
			member := stack[last]
			delete(pending, member)
			if isCycle {
				cyclic[member] = true
			}
			if member == cell {
				break
			}
		}
		stack = stack[:last]
	}
	for cell := range g.edges {
		if indices[cell] == 0 {
			visit(cell)
		}
	}
	return cyclic
}
