package pptx

import (
	"bytes"
	"context"
	"maps"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/opc"
)

func openFixture(t testing.TB, name string) *Presentation {
	t.Helper()
	p, err := Open(context.Background(), filepath.Join("..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func saveFixture(t testing.TB, p *Presentation) *Presentation {
	t.Helper()
	path := filepath.Join(t.TempDir(), "saved.pptx")
	if err := p.Save(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return reopened
}

func getParts(p *opc.Package) map[string][]byte {
	out := map[string][]byte{}
	for _, part := range p.Parts() {
		out[part.Name] = part.Data()
	}
	return out
}

func TestReadBasic(t *testing.T) {
	p := openFixture(t, "basic.pptx")
	if len(p.Slides) != 3 || len(p.Masters) != 1 || len(p.Layouts) != 2 || p.SlideWEMU != 12192000 ||
		p.Theme.Colors["accent1"].Value != "336699" || p.Layouts[0].Master != p.Masters[0] {
		t.Fatalf("presentation: %+v", p)
	}
	first := p.Slides[0]
	if first.Layout.Kind != "title" || first.Shapes[0].(*SpShape).Placeholder.Type != "title" ||
		first.Shapes[1].(*Pic).RelID != "rIdImage" || first.Notes != "Speaker notes for slide 1" ||
		first.Transition.Kind != "fade" || len(first.Timing.Effects) != 1 {
		t.Fatalf("first slide: %+v", first)
	}
	if e := first.Timing.Effects[0]; e.Shape != 2 || e.Kind != "entr" || e.Trigger != "onClick" || e.DurMs != 500 {
		t.Fatalf("effect: %+v", e)
	}
	second := p.Slides[1]
	rect, ellipse := second.Shapes[0].(*SpShape), second.Shapes[1].(*SpShape)
	if second.Layout.Kind != "obj" || rect.Geom != "rect" || ellipse.Geom != "ellipse" ||
		rect.Xfrm.RotDeg60k != 1800000 || rect.Fill.Color.Value != "accent1" || rect.Line.WidthEMU != 12700 {
		t.Fatalf("shapes: %+v, %+v", rect, ellipse)
	}
	if paras := rect.Text.Paras; len(paras) != 2 || paras[1].Level != 1 || paras[1].Bullet != "•" ||
		paras[1].Runs[0].Font != "Aptos" || paras[1].Runs[0].SizeHundredthPt != 2400 {
		t.Fatalf("text: %+v", rect.Text)
	}
	table := p.Slides[2].Shapes[0].(*GraphicFrame).Table
	if len(table.ColumnWidthsEMU) != 2 || len(table.Rows) != 2 || len(table.Rows[0].Cells) != 2 ||
		table.Rows[1].Cells[1].Text.Paras[0].Runs[0].Text != "D" {
		t.Fatalf("table: %+v", table)
	}
}

func TestRoundTripIdentity(t *testing.T) {
	for _, name := range []string{"basic.pptx", "ext.pptx"} {
		t.Run(name, func(t *testing.T) {
			p := openFixture(t, name)
			if !maps.EqualFunc(getParts(p.pkg), getParts(saveFixture(t, p).pkg), bytes.Equal) {
				t.Fatal("part bytes changed")
			}
		})
	}
}

func TestEditSlideKeepsOthers(t *testing.T) {
	p := openFixture(t, "ext.pptx")
	before := getParts(p.pkg)
	slide := p.Slides[0]
	s := slide.Shapes[0].(*SpShape)
	s.Xfrm.OffX = 123456
	s.Xfrm.ExtCX = 800000
	s.Text.Paras[0].Runs[0].Text = "Updated"
	slide.Touch()
	out := saveFixture(t, p)
	shape := out.Slides[0].Shapes[0].(*SpShape)
	if shape.Xfrm.OffX != 123456 || shape.Text.Paras[0].Runs[0].Text != "Updated" {
		t.Fatalf("shape edits did not persist: %+v", shape)
	}
	chart := out.Slides[0].Shapes[2].(*GraphicFrame)
	if chart.RelID != "rIdChart" || !bytes.Contains(out.pkg.Part(slide.part).Data(), []byte("p14:creationId")) {
		t.Fatal("chart or p14 extension missing")
	}
	for name, data := range before {
		if name != slide.part && !bytes.Equal(data, out.pkg.Part(name).Data()) {
			t.Errorf("%s changed", name)
		}
	}
}

func TestSlideOps(t *testing.T) {
	p := openFixture(t, "ext.pptx")
	original := p.Slides[0]
	p.DuplicateSlide(0)
	if len(p.Slides) != 4 {
		t.Fatalf("slides = %d", len(p.Slides))
	}
	p = saveFixture(t, p)
	copy := p.Slides[1]
	if copy.part == original.part || copy.notesPart == original.notesPart || copy.Notes != original.Notes ||
		copy.Shapes[2].(*GraphicFrame).RelID != "rIdChart" || copy.Layout != p.Slides[0].Layout {
		t.Fatalf("duplicate: %+v", copy)
	}
	if !bytes.Contains(p.pkg.Part(copy.part).Data(), []byte("p14:creationId")) {
		t.Fatal("duplicate lost extension")
	}
	if owner := opc.Resolve(copy.notesPart, p.pkg.Rels(copy.notesPart)[0].Target); owner != copy.part {
		t.Fatal("copied notes point to wrong slide")
	}
	p.DeleteSlide(0)
	p.MoveSlide(0, 2)
	p = saveFixture(t, p)
	if len(p.Slides) != 3 || p.Slides[2].part != copy.part || p.pkg.Part(original.part) != nil {
		t.Fatalf("wrong slide order or deleted part still exists")
	}
	newSlide := p.AddSlide(p.Layouts[1], 1)
	newSlide.AddShape(&SpShape{Name: "New rectangle", Geom: "rect"})
	if len(newSlide.Shapes) != 1 || newSlide.Shapes[0].(*SpShape).ID <= 1 {
		t.Fatal("shape ID not allocated")
	}
	newSlide.RemoveShape(newSlide.Shapes[0].(*SpShape).ID)
	newSlide.AddShape(&SpShape{Name: "New ellipse", Geom: "ellipse"})
	if out := saveFixture(t, p); out.Slides[1].Layout.Kind != "obj" ||
		len(out.Slides[1].Shapes) != 1 || out.Slides[1].Shapes[0].(*SpShape).Geom != "ellipse" {
		t.Fatal("new slide/shape edits did not persist")
	}
}

func TestTouchPreservesUntouchedSlideXML(t *testing.T) {
	for _, name := range []string{"basic.pptx", "ext.pptx"} {
		p := openFixture(t, name)
		before := getParts(p.pkg)
		for _, s := range p.Slides {
			s.Touch()
		}
		if !maps.EqualFunc(before, getParts(saveFixture(t, p).pkg), bytes.Equal) {
			t.Fatalf("%s: touching without an edit changed a part", name)
		}
	}
}

func TestNotesAndEffectsEdits(t *testing.T) {
	p := openFixture(t, "basic.pptx")
	first := p.Slides[0]
	first.Notes = "Revised note\nSecond line"
	first.Timing.Effects[0].DurMs = 750
	first.Timing.Effects[0].DelayMs = 125
	first.Touch()
	second := p.Slides[1]
	second.Notes = "New note"
	second.Touch()
	out := saveFixture(t, p)
	for i, want := range []string{first.Notes, second.Notes} {
		if out.Slides[i].Notes != want {
			t.Fatalf("slide %d notes = %q", i, out.Slides[i].Notes)
		}
	}
	e := out.Slides[0].Timing.Effects[0]
	if e.DurMs != 750 || e.DelayMs != 125 {
		t.Fatalf("updated effect = %+v", e)
	}
}

func TestTouchKeepsEmbeddedPictureFallback(t *testing.T) {
	p := openFixture(t, "basic.pptx")
	slide := p.Slides[0]
	part := p.pkg.Part(slide.part)
	data := bytes.Replace(part.Data(), []byte(`r:embed="rIdImage"`), []byte(`r:embed="rIdImage" r:link="rIdLinked"`), 1)
	part.SetData(data)
	if p.pkg.AddRelationship(slide.part, opc.Rel{ID: "rIdLinked", Type: p.r + "/image", Target: "https://example.test/image.png", External: true}) == "" {
		t.Fatal("link not added")
	}
	root, err := p.readPart(context.Background(), slide.part)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := p.readSlide(context.Background(), root, slide.part)
	if err != nil {
		t.Fatal(err)
	}
	updated.id, updated.relID, updated.listEntry, updated.Layout = slide.id, slide.relID, slide.listEntry, slide.Layout
	p.Slides[0] = updated
	updated.Touch()
	out := saveFixture(t, p)
	if !bytes.Equal(data, out.pkg.Part(slide.part).Data()) {
		t.Fatal("unmodified picture data changed")
	}
}

func TestRemoveAnimatedShape(t *testing.T) {
	p := openFixture(t, "basic.pptx")
	s := p.Slides[0]
	s.RemoveShape(2)
	out := saveFixture(t, p)
	if timing := out.Slides[0].Timing; timing != nil && len(timing.Effects) != 0 {
		t.Fatal("animation still refers to removed shape")
	}
}
