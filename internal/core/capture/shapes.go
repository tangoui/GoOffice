package capture

import (
	"errors"
	"image"
	"image/color"
)

// ShapedRegion crops and masks a screenshot, with transparent pixels outside the shape.
func ShapedRegion(source image.Image, region image.Rectangle, marks []image.Rectangle, shape string, vertices []image.Point) (*image.RGBA, error) {
	if shape == "polygon" {
		if len(vertices) < 3 {
			return nil, errors.New("capture: select at least three vertices")
		}
		region = image.Rectangle{}
		for _, p := range vertices {
			region = region.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
		}
	}
	out, err := Region(source, region, marks)
	if err != nil {
		return nil, err
	}
	if shape != "polygon" && shape != "ellipse" && shape != "rounded" {
		return out, nil
	}
	origin := region.Intersect(source.Bounds()).Min
	w, h := float64(out.Bounds().Dx()), float64(out.Bounds().Dy())
	radius := min(w, h) / 6
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			px, py := float64(x)+.5, float64(y)+.5
			inside := true
			switch shape {
			case "ellipse":
				dx, dy := 2*px/w-1, 2*py/h-1
				inside = dx*dx+dy*dy <= 1
			case "rounded":
				dx, dy := px-min(max(px, radius), w-radius), py-min(max(py, radius), h-radius)
				inside = dx*dx+dy*dy <= radius*radius
			case "polygon":
				inside = insidePolygon(px+float64(origin.X), py+float64(origin.Y), vertices)
			}
			if !inside {
				out.SetRGBA(x, y, color.RGBA{})
			}
		}
	}
	return out, nil
}

func insidePolygon(x, y float64, vertices []image.Point) bool {
	inside := false
	previous := vertices[len(vertices)-1]
	for _, current := range vertices {
		ax, ay := float64(previous.X), float64(previous.Y)
		bx, by := float64(current.X), float64(current.Y)
		if ((ay > y) != (by > y)) && x < (bx-ax)*(y-ay)/(by-ay)+ax {
			inside = !inside
		}
		previous = current
	}
	return inside
}
