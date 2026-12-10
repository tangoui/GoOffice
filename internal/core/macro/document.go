// Package macro runs document automation against a detached view of the active
// document. The caller applies successful results through the editor's history.
package macro

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
)

var (
	ErrDisabled = errors.New("macros are disabled for this document")
	ErrBlocked  = errors.New("macros are disabled by policy")
	ErrChanged  = errors.New("document changed while the macro was running")
)

type Permission struct{ enabled, blocked bool }

func (p *Permission) Enable() { p.enabled = !p.blocked }
func (p *Permission) SetBlocked(blocked bool) {
	p.blocked = blocked
	if blocked {
		p.enabled = false
	}
}
func (p Permission) Check() error {
	if p.blocked {
		return ErrBlocked
	}
	if !p.enabled {
		return ErrDisabled
	}
	return nil
}

type worksheetSnapshot struct {
	name  string
	cells map[sheet.Ref]sheet.Cell
}

type shapeText struct {
	id         int
	name, text string
}

// Document is an immutable snapshot. Capture it on the editor's owning
// goroutine before passing it to RunJS or RunVBA.
type Document struct {
	sheets     []worksheetSnapshot
	active     string
	paragraphs []ParagraphChange
	slides     [][]shapeText
}

type CellChange struct {
	Ref           sheet.Ref
	Before, After sheet.Cell
}

type ParagraphChange struct {
	Block        int
	Before, Text string
}

type ShapeChange struct {
	Slide, ID    int // Slide index is zero-based.
	Before, Text string
}

type Result struct {
	Cells      []CellChange
	Paragraphs []ParagraphChange
	Shapes     []ShapeChange
	Messages   []string
}

func FromWorkbook(book *sheet.Workbook) *Document {
	d := &Document{active: book.ActiveSheet().Name()}
	for _, s := range book.Sheets() {
		entry := worksheetSnapshot{name: s.Name(), cells: make(map[sheet.Ref]sheet.Cell)}
		rows, cols := s.Bounds()
		if rows > 0 && cols > 0 {
			s.IterStyled(sheet.Range{Start: sheet.Ref{}, End: sheet.Ref{Row: rows - 1, Col: cols - 1}}, func(r, c int, cell sheet.Cell) bool {
				entry.cells[sheet.Ref{Row: r, Col: c}] = cell
				return true
			})
		}
		d.sheets = append(d.sheets, entry)
	}
	return d
}

func FromWord(word *docx.Document) *Document {
	d := &Document{paragraphs: make([]ParagraphChange, 0)}
	for i, block := range word.Body {
		if paragraph, ok := block.(*docx.Paragraph); ok {
			content := paragraph.Text()
			d.paragraphs = append(d.paragraphs, ParagraphChange{Block: i, Before: content, Text: content})
		}
	}
	return d
}

func FromPresentation(deck *pptx.Presentation) *Document {
	d := &Document{slides: make([][]shapeText, len(deck.Slides))}
	for i, slide := range deck.Slides {
		for _, shape := range slide.Shapes {
			if s, ok := shape.(*pptx.SpShape); ok {
				var content string
				if s.Text != nil {
					content = s.Text.PlainText()
				}
				d.slides[i] = append(d.slides[i], shapeText{s.ID, s.Name, content})
			}
		}
	}
	return d
}

func (r Result) ApplyWorkbook(book *sheet.Workbook) error {
	ops := make([]sheet.Op, 0, len(r.Cells))
	for _, edit := range r.Cells {
		s := book.Sheet(edit.Ref.Sheet)
		if s == nil || s.Cell(edit.Ref.Row, edit.Ref.Col) != edit.Before {
			return ErrChanged
		}
		if s.Protected() {
			return fmt.Errorf("%w: %s", ErrBlocked, s.Name())
		}
		ops = append(ops, sheet.SetCells{Sheet: s.Name(), At: edit.Ref, Cells: [][]sheet.Cell{{edit.After}}})
	}
	return book.Do(ops...)
}

type session struct {
	doc        *Document
	cells      map[sheet.Ref]int
	paragraphs map[int]int
	shapes     map[[2]int]int
	result     Result
}

func newSession(d *Document) *session {
	if d == nil {
		d = &Document{}
	}
	return &session{doc: d, cells: map[sheet.Ref]int{}, paragraphs: map[int]int{}, shapes: map[[2]int]int{}}
}

func (s *session) worksheet(name string) *worksheetSnapshot {
	for i := range s.doc.sheets {
		if strings.EqualFold(name, s.doc.sheets[i].name) {
			return &s.doc.sheets[i]
		}
	}
	return nil
}

func (s *session) cell(ref sheet.Ref) sheet.Cell {
	if idx, ok := s.cells[ref]; ok {
		return s.result.Cells[idx].After
	}
	return s.worksheet(ref.Sheet).cells[sheet.Ref{Row: ref.Row, Col: ref.Col}]
}

const maxChanges = 100000

func (s *session) setCell(ref sheet.Ref, cell sheet.Cell) error {
	if idx, ok := s.cells[ref]; ok {
		s.result.Cells[idx].After = cell
		return nil
	}
	if len(s.result.Cells) >= maxChanges {
		return errors.New("macro edits too many cells")
	}
	s.cells[ref] = len(s.result.Cells)
	s.result.Cells = append(s.result.Cells, CellChange{ref, s.worksheet(ref.Sheet).cells[sheet.Ref{Row: ref.Row, Col: ref.Col}], cell})
	return nil
}

func (s *session) paragraphText(i int) string {
	if idx, ok := s.paragraphs[i]; ok {
		return s.result.Paragraphs[idx].Text
	}
	return s.doc.paragraphs[i].Text
}

func (s *session) setParagraph(i int, content string) {
	if idx, ok := s.paragraphs[i]; ok {
		s.result.Paragraphs[idx].Text = content
		return
	}
	edit := s.doc.paragraphs[i]
	edit.Text = content
	s.paragraphs[i] = len(s.result.Paragraphs)
	s.result.Paragraphs = append(s.result.Paragraphs, edit)
}

func (s *session) shapeText(slide int, sh shapeText) string {
	if idx, ok := s.shapes[[2]int{slide, sh.id}]; ok {
		return s.result.Shapes[idx].Text
	}
	return sh.text
}

func (s *session) setShape(slide int, sh shapeText, content string) {
	key := [2]int{slide, sh.id}
	if idx, ok := s.shapes[key]; ok {
		s.result.Shapes[idx].Text = content
		return
	}
	s.shapes[key] = len(s.result.Shapes)
	s.result.Shapes = append(s.result.Shapes, ShapeChange{slide, sh.id, sh.text, content})
}

func (s *session) finish() Result {
	r := s.result
	r.Cells = slices.DeleteFunc(r.Cells, func(c CellChange) bool { return c.Before == c.After })
	r.Paragraphs = slices.DeleteFunc(r.Paragraphs, func(c ParagraphChange) bool { return c.Before == c.Text })
	r.Shapes = slices.DeleteFunc(r.Shapes, func(c ShapeChange) bool { return c.Before == c.Text })
	return r
}
