// Package diagram models OnePage Office flowcharts and mind maps.
package diagram

import (
	"encoding/json"
	"errors"
	"io"
)

type Type string
type Shape string

const (
	Flow Type = "flow"
	Mind Type = "mind"

	Process    Shape = "process"
	Decision   Shape = "decision"
	Terminator Shape = "terminator"
	Data       Shape = "data"

	NodeWidth     = 144
	NodeHeight    = 60
	MaxNodes      = 250
	maxEdges      = 500
	maxCoordinate = 8096
	maxFileSize   = 2 << 20
)

type Point struct{ X, Y int }
type Rect struct{ X, Y, W, H int }

func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.Y >= r.Y && p.X <= r.X+r.W && p.Y <= r.Y+r.H
}

type Node struct {
	ID        int    `json:"id"`
	Parent    int    `json:"parent,omitempty"`
	Shape     Shape  `json:"shape"`
	Label     string `json:"label"`
	Position  Point  `json:"position"`
	Collapsed bool   `json:"collapsed,omitempty"`
}

type Edge struct {
	From int `json:"from"`
	To   int `json:"to"`
}

type Document struct {
	Version int    `json:"version"`
	Type    Type   `json:"type"`
	Nodes   []Node `json:"nodes"`
	Edges   []Edge `json:"edges,omitempty"`
}

func New(mode Type) *Document {
	return &Document{Version: 1, Type: mode, Nodes: []Node{}}
}

func Read(r io.Reader, mode Type) (*Document, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, errors.New("diagram exceeds size limit")
	}
	var d Document
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	if !d.valid(mode) {
		return nil, errors.New("invalid diagram structure")
	}
	return &d, nil
}

func (d *Document) Write(w io.Writer) error {
	if !d.valid(d.Type) {
		return errors.New("invalid diagram structure")
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(d)
}

func (d *Document) valid(mode Type) bool {
	if d.Version != 1 || d.Type != mode || (mode != Flow && mode != Mind) ||
		len(d.Nodes) > MaxNodes || len(d.Edges) > maxEdges {
		return false
	}
	ids := make(map[int]bool, len(d.Nodes))
	for i, n := range d.Nodes {
		if n.ID <= 0 || n.ID >= 1<<30 || ids[n.ID] || len(n.Label) > 2048 ||
			n.Position != clampPoint(n.Position) {
			return false
		}
		switch n.Shape {
		case Process, Decision, Terminator, Data:
		default:
			return false
		}
		if mode == Flow && (n.Parent != 0 || n.Collapsed) ||
			mode == Mind && (i == 0 && n.Parent != 0 || i > 0 && !ids[n.Parent]) {
			return false
		}
		ids[n.ID] = true
	}
	if mode == Mind {
		return len(d.Edges) == 0
	}
	edges := make(map[Edge]bool, len(d.Edges))
	for _, e := range d.Edges {
		if !ids[e.From] || !ids[e.To] || e.From == e.To || edges[e] {
			return false
		}
		edges[e] = true
	}
	return true
}

func (d *Document) Find(id int) *Node {
	for i := range d.Nodes {
		if d.Nodes[i].ID == id {
			return &d.Nodes[i]
		}
	}
	return nil
}

func (d *Document) Add(parent int, shape Shape, label string, p Point) int {
	if len(d.Nodes) >= MaxNodes {
		return 0
	}
	if d.Type == Mind && len(d.Nodes) > 0 {
		n := d.Find(parent)
		if n == nil {
			return 0
		}
		n.Collapsed = false
	}
	id := 1
	for _, n := range d.Nodes {
		id = max(id, n.ID+1)
	}
	if id >= 1<<30 {
		return 0
	}
	d.Nodes = append(d.Nodes, Node{ID: id, Parent: parent, Shape: shape, Label: label, Position: clampPoint(p)})
	return id
}

func (d *Document) Connect(from, to int) bool {
	if d.Type != Flow || from == to || d.Find(from) == nil || d.Find(to) == nil || len(d.Edges) >= maxEdges {
		return false
	}
	e := Edge{from, to}
	for _, existing := range d.Edges {
		if e == existing {
			return false
		}
	}
	d.Edges = append(d.Edges, e)
	return true
}

func (d *Document) Toggle(id int) bool {
	n := d.Find(id)
	if n == nil || d.Type != Mind {
		return false
	}
	for _, child := range d.Nodes {
		if child.Parent == id {
			n.Collapsed = !n.Collapsed
			return true
		}
	}
	return false
}

func (d *Document) Remove(id int) bool {
	if d.Find(id) == nil {
		return false
	}
	removed := map[int]bool{id: true}
	nodes := d.Nodes[:0]
	for _, n := range d.Nodes {
		if removed[n.ID] || removed[n.Parent] {
			removed[n.ID] = true
		} else {
			nodes = append(nodes, n)
		}
	}
	d.Nodes = nodes
	edges := d.Edges[:0]
	for _, e := range d.Edges {
		if !removed[e.From] && !removed[e.To] {
			edges = append(edges, e)
		}
	}
	d.Edges = edges
	return true
}

func clampPoint(p Point) Point {
	return Point{min(max(p.X, 0), maxCoordinate), min(max(p.Y, 0), maxCoordinate)}
}

// Snap aligns each axis independently to the closest nearby node or grid line.
func (d *Document) Snap(p Point, exclude int) Point {
	p = clampPoint(p)
	out := Point{(p.X + 4) / 8 * 8, (p.Y + 4) / 8 * 8}
	dx, dy := 7, 7
	for _, n := range d.Nodes {
		if n.ID == exclude {
			continue
		}
		for _, x := range []int{n.Position.X - NodeWidth, n.Position.X, n.Position.X + NodeWidth} {
			if delta := abs(p.X - x); x >= 0 && x <= maxCoordinate && delta < dx {
				out.X, dx = x, delta
			}
		}
		for _, y := range []int{n.Position.Y - NodeHeight, n.Position.Y, n.Position.Y + NodeHeight} {
			if delta := abs(p.Y - y); y >= 0 && y <= maxCoordinate && delta < dy {
				out.Y, dy = y, delta
			}
		}
	}
	return clampPoint(out)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
