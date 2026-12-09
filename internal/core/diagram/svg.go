package diagram

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
)

const (
	FlowFill = "#eef2ff"
	MindFill = "#eef8f2"
	Stroke   = "#5d78bc"
	Ink      = "#1d2129"
)

func (s Scene) Fill() string {
	if s.Type == Mind {
		return MindFill
	}
	return FlowFill
}

func (s Scene) WriteSVG(w io.Writer) error {
	var b bytes.Buffer
	r := s.Bounds
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"%d %d %d %d\" width=\"%d\" height=\"%d\">\n", r.X, r.Y, r.W, r.H, r.W, r.H)
	fmt.Fprintf(&b, "<rect x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" fill=\"white\"/>\n", r.X, r.Y, r.W, r.H)
	for _, edge := range s.Edges {
		fmt.Fprintf(&b, "<polyline fill=\"none\" stroke=\"%s\" stroke-width=\"2\" points=\"", Stroke)
		svgPoints(&b, edge)
		b.WriteString("\"/>\n")
		if s.Type == Flow {
			arrow := Arrow(edge)
			fmt.Fprintf(&b, "<polygon fill=\"%s\" points=\"", Stroke)
			svgPoints(&b, arrow[:])
			b.WriteString("\"/>\n")
		}
	}
	for _, n := range s.Nodes {
		r := n.Bounds
		if points := Outline(n.Shape, r); points != nil {
			fmt.Fprintf(&b, "<polygon fill=\"%s\" stroke=\"%s\" points=\"", s.Fill(), Stroke)
			svgPoints(&b, points)
			b.WriteString("\"/>\n")
		} else {
			radius := 5
			if n.Shape == Terminator {
				radius = r.H / 2
			}
			fmt.Fprintf(&b, "<rect x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"%d\" fill=\"%s\" stroke=\"%s\"/>\n", r.X, r.Y, r.W, r.H, radius, s.Fill(), Stroke)
		}
		fmt.Fprintf(&b, "<svg x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" overflow=\"hidden\">", r.X+16, r.Y+12, r.W-32, r.H-24)
		fmt.Fprintf(&b, "<text x=\"50%%\" y=\"50%%\" dominant-baseline=\"central\" text-anchor=\"middle\" font-family=\"sans-serif\" font-size=\"13\" fill=\"%s\">", Ink)
		if err := xml.EscapeText(&b, []byte(n.Label)); err != nil {
			return err
		}
		b.WriteString("</text></svg>\n")
	}
	b.WriteString("</svg>\n")
	_, err := w.Write(b.Bytes())
	return err
}

func svgPoints(w *bytes.Buffer, points []Point) {
	for i, p := range points {
		if i > 0 {
			w.WriteByte(' ')
		}
		fmt.Fprintf(w, "%d,%d", p.X, p.Y)
	}
}
