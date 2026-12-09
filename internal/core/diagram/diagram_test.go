package diagram

import (
	"bytes"
	"encoding/xml"
	"testing"
)

func TestFlowAutoRoute(t *testing.T) {
	d := New(Flow)
	a := d.Add(0, Process, "Start", Point{32, 96})
	b := d.Add(0, Process, "End", Point{480, 96})
	block := d.Add(0, Process, "Obstacle", Point{248, 96})
	if !d.Connect(a, b) {
		t.Fatal("failed to connect two nodes")
	}
	scene := d.Layout()
	path := scene.Edges[0]
	if len(path) < 4 || path[0].X != 32+NodeWidth || path[len(path)-1].X != 480 {
		t.Fatalf("route did not use facing sides and go around the obstacle: %v", path)
	}
	r := scene.Nodes[2].Bounds
	for i := 1; i < len(path); i++ {
		if intersects(path[i-1], path[i], r) {
			t.Fatalf("route intersects node %d: %v", block, path)
		}
	}
	if p := d.Snap(Point{38, 99}, b); p != (Point{32, 96}) {
		t.Fatalf("snap = %v", p)
	}
}

func TestMindLayout(t *testing.T) {
	d := New(Mind)
	root := d.Add(0, Process, "Root", Point{})
	first := d.Add(root, Process, "First", Point{})
	second := d.Add(root, Process, "Second", Point{})
	d.Add(first, Process, "Leaf", Point{})
	scene := d.Layout()
	if len(scene.Nodes) != 4 || scene.Nodes[0].Bounds.X >= scene.Nodes[1].Bounds.X {
		t.Fatalf("unexpected hierarchy: %+v", scene)
	}
	if !d.Toggle(first) {
		t.Fatal("could not collapse branch")
	}
	scene = d.Layout()
	if len(scene.Nodes) != 3 || scene.Nodes[2].ID != second || len(scene.Edges) != 2 {
		t.Fatalf("collapsed descendant is still visible: %+v", scene)
	}
}

func TestExportSvg(t *testing.T) {
	d := New(Flow)
	a := d.Add(0, Decision, "A < B & C", Point{8, 16})
	b := d.Add(0, Terminator, "完成", Point{224, 16})
	d.Connect(a, b)
	var out bytes.Buffer
	if err := d.Layout().WriteSVG(&out); err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		XMLName xml.Name
		Labels  []string `xml:"svg>text"`
	}
	if err := xml.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.XMLName.Local != "svg" || len(parsed.Labels) != 2 || parsed.Labels[0] != "A < B & C" ||
		!bytes.Contains(out.Bytes(), []byte("<polyline")) || !bytes.Contains(out.Bytes(), []byte("<polygon")) {
		t.Fatalf("unexpected SVG: %s", out.Bytes())
	}
}

func TestDiagramRoundTrip(t *testing.T) {
	d := New(Mind)
	root := d.Add(0, Process, "Root", Point{})
	child := d.Add(root, Process, "子", Point{})
	d.Toggle(root)
	var out bytes.Buffer
	if err := d.Write(&out); err != nil {
		t.Fatal(err)
	}
	data := out.Bytes()
	restored, err := Read(bytes.NewReader(data), Mind)
	if err != nil || restored.Nodes[1].ID != child || len(restored.Layout().Nodes) != 1 {
		t.Fatalf("read = %+v, %v", restored, err)
	}
	if _, err := Read(bytes.NewReader(data), Flow); err == nil {
		t.Fatal("accepted incorrect document type")
	}
}

func FuzzReadDiagram(f *testing.F) {
	f.Add([]byte(`{"version":1,"type":"mind","nodes":[{"id":1,"shape":"process","label":"Root"}]}`))
	f.Add([]byte(`{"version":1,"type":"flow","nodes":[]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, mode := range []Type{Flow, Mind} {
			if d, err := Read(bytes.NewReader(data), mode); err == nil {
				_ = d.Layout()
			}
		}
	})
}
