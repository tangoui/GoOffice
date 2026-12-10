// Package pptx models editable PresentationML and retains the source XML
// of content outside the model.
package pptx

import (
	"slices"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/ooxml/xmlx"
)

// Presentation, slides and their nodes must be used from one goroutine at a
// time. Independent presentations can be used concurrently.
type Presentation struct {
	SlideWEMU, SlideHEMU int64
	Slides               []*Slide
	Layouts              []*Layout
	Masters              []*Master
	Theme                *dml.Theme
	paperMasters         map[PaperMasterKind]*PaperMaster

	pkg                          *opc.Package
	main                         string
	root                         *xmlx.Node
	p, a, r                      string
	listDirty                    bool
	sectionsDirty                bool
	sections                     []sectionBoundary
	themeDirty                   bool
	detached                     map[*Slide]bool
	nextSlideID                  int
	nextSlidePart, nextNotesPart int
}

type Slide struct {
	SlideStyle
	Layout     *Layout
	Shapes     []Shape
	Notes      string
	Transition *Transition
	Timing     *Timing
	Hidden     bool
	Raw        []xmlx.Node
	ink        []InkStroke
	inkRel     string

	pres                                  *Presentation
	root, listEntry, notesRoot            *xmlx.Node
	part, relID, notesPart, originalNotes string
	id                                    int
	dirty                                 bool
	nextShapeID                           int
}

type Layout struct {
	SlideStyle
	Name, Kind, PartName string
	Shapes               []Shape
	Master               *Master
}

type Master struct {
	SlideStyle
	Name, PartName string
	Shapes         []Shape
	Layouts        []*Layout
	Theme          *dml.Theme
	textStyles     *xmlx.Node
}

type Shape interface{ isShape() }

type SpShape struct {
	OuterShadow             bool
	ClickRelID, ClickAction string
	ID                      int
	Name                    string
	Xfrm                    dml.Xfrm
	Geom                    string
	Fill, Line              dml.Paint
	Text                    *dml.TextBody
	Equation                *docx.Equation
	Placeholder             *PH
	source                  *xmlx.Node
	equationSource          *docx.Equation
	equationWrapper         *xmlx.Node
}

type PH struct {
	Type         string
	Index        int
	Orient, Size string
}

type Pic struct {
	cropOverride *[4]int
	ID           int
	Name, RelID  string
	Linked       bool
	Xfrm         dml.Xfrm
	Placeholder  *PH
	source       *xmlx.Node
}

type GraphicFrame struct {
	SmartArt    *smartart.Diagram
	Attachment  *Attachment
	ID          int
	Name        string
	Xfrm        dml.Xfrm
	URI, RelID  string
	Table       *Table
	Placeholder *PH
	source      *xmlx.Node
}

type Table struct {
	FirstRow, Banded bool
	ColumnWidthsEMU  []int64
	Rows             []TableRow
}

type TableRow struct {
	HeightEMU int64
	Cells     []TableCell
	source    *xmlx.Node
}

type TableCell struct {
	Fill              dml.Paint
	Text              *dml.TextBody
	GridSpan, RowSpan int
	HMerge, VMerge    bool
	source            *xmlx.Node
}

type Group struct {
	ID     int
	Name   string
	Xfrm   dml.Xfrm
	Shapes []Shape
	source *xmlx.Node
}

type RawShape struct {
	ID   int
	Node xmlx.Node
}

func (*SpShape) isShape()      {}
func (*Pic) isShape()          {}
func (*GraphicFrame) isShape() {}
func (*Group) isShape()        {}
func (*RawShape) isShape()     {}

type Transition struct {
	Direction string
	Kind      string
	DurMs     int
	AdvanceMs *int
	Sound     *TransitionSound
}

type Timing struct {
	Effects []Effect
	Raw     []xmlx.Node
}

type Effect struct {
	Shape          int
	Kind           string // entr, emph, exit or path.
	Preset         string // PresentationML preset ID.
	Trigger        string // onClick, withPrev or afterPrev.
	DurMs, DelayMs int
	TextBuild      TextBuild
	source         *xmlx.Node
}

// Touch marks a slide for serialization after editing its public fields.
func (s *Slide) Touch() { s.dirty = true }

// AddShape appends a shape and allocates IDs for new modeled shapes.
func (s *Slide) AddShape(shape Shape) {
	if shape == nil {
		return
	}
	rootID := 1
	if s.pres != nil {
		ns := s.pres.p
		rootID = s.root.Child(ns, "cSld").Child(ns, "spTree").Child(ns, "nvGrpSpPr").Child(ns, "cNvPr").Int("", "id")
	}
	used := map[int]bool{max(1, rootID): true}
	walkShapes(s.Shapes, func(shape Shape) { used[shapeID(shape)] = true })
	walkShapes([]Shape{shape}, func(shape Shape) {
		id := shapeID(shape)
		if id <= 0 || used[id] {
			for {
				s.nextShapeID++
				if !used[s.nextShapeID] {
					break
				}
			}
			id = s.nextShapeID
			setShapeID(shape, id)
		}
		used[id] = true
		s.nextShapeID = max(s.nextShapeID, id)
	})
	s.Shapes = append(s.Shapes, shape)
	s.Touch()
}

// RemoveShape removes a shape by ID, including a shape inside a group.
func (s *Slide) RemoveShape(id int) {
	removed := removeShape(&s.Shapes, id)
	if removed == nil {
		return
	}
	if s.Timing != nil {
		ids := map[int]bool{}
		walkShapes([]Shape{removed}, func(shape Shape) { ids[shapeID(shape)] = true })
		s.Timing.Effects = slices.DeleteFunc(s.Timing.Effects, func(effect Effect) bool {
			return ids[effect.Shape]
		})
	}
	s.Touch()
}

func removeShape(shapes *[]Shape, id int) Shape {
	for i, shape := range *shapes {
		if shapeID(shape) == id {
			*shapes = slices.Delete(*shapes, i, i+1)
			return shape
		}
		if group, ok := shape.(*Group); ok {
			if removed := removeShape(&group.Shapes, id); removed != nil {
				return removed
			}
		}
	}
	return nil
}

func walkShapes(shapes []Shape, visit func(Shape)) {
	for _, shape := range shapes {
		visit(shape)
		if group, ok := shape.(*Group); ok {
			walkShapes(group.Shapes, visit)
		}
	}
}

func shapeID(shape Shape) int {
	switch v := shape.(type) {
	case *SpShape:
		return v.ID
	case *Pic:
		return v.ID
	case *GraphicFrame:
		return v.ID
	case *Group:
		return v.ID
	case *RawShape:
		return v.ID
	}
	return 0
}

func setShapeID(shape Shape, id int) {
	switch v := shape.(type) {
	case *SpShape:
		v.ID = id
	case *Pic:
		v.ID = id
	case *GraphicFrame:
		v.ID = id
	case *Group:
		v.ID = id
	case *RawShape:
		v.ID = id
	}
}

// OwnerPresentation returns the presentation containing this slide.
func (s *Slide) OwnerPresentation() *Presentation { return s.pres }

// ClipboardTheme finds the theme and color mapping active on a slide.
func (s *Slide) ClipboardTheme() (*dml.Theme, map[string]string) {
	var theme *dml.Theme
	var mapping map[string]string
	if s.pres != nil {
		theme = s.pres.Theme
	}
	if s.Layout != nil {
		if master := s.Layout.Master; master != nil {
			if master.Theme != nil {
				theme = master.Theme
			}
			mapping = master.ColorMap
		}
		if len(s.Layout.ColorMap) > 0 {
			mapping = s.Layout.ColorMap
		}
	}
	if len(s.ColorMap) > 0 {
		mapping = s.ColorMap
	}
	return theme, mapping
}
