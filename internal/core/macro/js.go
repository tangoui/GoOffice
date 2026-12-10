package macro

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
	"onepage-office/internal/core/sheet"
)

const (
	SlowAfter       = 5 * time.Second
	runLimit        = 30 * time.Second
	MaxSourceBytes  = 1 << 20
	maxCellText     = 32767
	maxDocumentText = 1 << 20
)

// RunJS evaluates source in a fresh VM with only document capabilities. Its
// result is empty on errors or cancellation. It never commits edits itself.
func RunJS(ctx context.Context, source string, doc *Document) (Result, error) {
	if len(source) > MaxSourceBytes {
		return Result{}, errors.New("macro source is too large")
	}
	return runJS(ctx, source, doc)
}

func runJS(ctx context.Context, source string, doc *Document) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, runLimit)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	vm := goja.New()
	vm.SetParserOptions(parser.WithDisableSourceMaps)
	vm.SetMaxCallStackSize(256)
	s := &jsSession{session: newSession(doc), vm: vm, ctx: ctx}
	s.bind()
	stop := context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	defer stop()
	_, err := vm.RunString(source)
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if err != nil {
		return Result{}, err
	}
	return s.finish(), nil
}

type jsSession struct {
	*session
	vm  *goja.Runtime
	ctx context.Context
}

func (s *jsSession) bind() {
	app := s.vm.NewObject()
	if s.doc.paragraphs != nil {
		word := s.word()
		_ = app.Set("ActiveDocument", word)
		_ = s.vm.Set("ActiveDocument", word)
	}
	if s.doc.slides != nil {
		deck := s.deck()
		_ = app.Set("ActivePresentation", deck)
		_ = s.vm.Set("ActivePresentation", deck)
	}
	if len(s.doc.sheets) > 0 {
		book := s.workbook()
		_ = app.Set("ActiveWorkbook", book)
		_ = app.Set("Workbook", book)
		_ = s.vm.Set("ActiveWorkbook", book)
		_ = s.vm.Set("Workbook", book)
		for _, key := range []string{"Worksheets", "ActiveSheet", "Range", "Cells"} {
			_ = app.Set(key, book.Get(key))
			_ = s.vm.Set(key, book.Get(key))
		}
	}
	_ = s.vm.Set("Application", app)
	_ = s.vm.Set("MsgBox", func(call goja.FunctionCall) goja.Value {
		s.message(s.text(call.Argument(0), maxCellText))
		return s.vm.ToValue(1)
	})
}

func (s *session) message(text string) {
	if len(s.result.Messages) < 20 {
		s.result.Messages = append(s.result.Messages, text)
	}
}

func (s *jsSession) accessor(o *goja.Object, name string, get func() goja.Value, set func(goja.Value)) {
	getter := s.vm.ToValue(func(goja.FunctionCall) goja.Value { return get() })
	setter := s.vm.ToValue(func(c goja.FunctionCall) goja.Value {
		set(c.Argument(0))
		return goja.Undefined()
	})
	_ = o.DefineAccessorProperty(name, getter, setter, goja.FLAG_FALSE, goja.FLAG_TRUE)
}

func (s *jsSession) collection(count int, item func(goja.Value) goja.Value) *goja.Object {
	o := s.vm.ToValue(func(c goja.FunctionCall) goja.Value { return item(c.Argument(0)) }).ToObject(s.vm)
	_ = o.Set("Item", o)
	_ = o.Set("Count", count)
	return o
}

func (s *jsSession) index(v goja.Value, count int) int {
	n := v.ToInteger()
	if n < 1 || n > int64(count) {
		panic(s.vm.NewTypeError("index out of range"))
	}
	return int(n) - 1
}

func (s *jsSession) text(v goja.Value, limit int) string {
	if goja.IsNull(v) || goja.IsUndefined(v) {
		return ""
	}
	str := v.String()
	if len(str) > limit {
		panic(s.vm.NewTypeError("text exceeds %d bytes", limit))
	}
	return str
}

func (s *jsSession) workbook() *goja.Object {
	o := s.vm.NewObject()
	active := s.sheetObject(s.doc.active)
	_ = o.Set("ActiveSheet", active)
	_ = o.Set("Range", active.Get("Range"))
	_ = o.Set("Cells", active.Get("Cells"))
	_ = o.Set("Worksheets", s.collection(len(s.doc.sheets), func(v goja.Value) goja.Value {
		if name, ok := v.Export().(string); ok {
			if sheet := s.worksheet(name); sheet != nil {
				return s.sheetObject(sheet.name)
			}
			panic(s.vm.NewTypeError("unknown worksheet %q", name))
		}
		return s.sheetObject(s.doc.sheets[s.index(v, len(s.doc.sheets))].name)
	}))
	return o
}

func (s *jsSession) sheetObject(name string) *goja.Object {
	o := s.vm.NewObject()
	_ = o.Set("Name", name)
	_ = o.Set("Range", func(c goja.FunctionCall) goja.Value {
		rng, err := sheet.ParseRange(s.text(c.Argument(0), 512))
		if err != nil {
			panic(s.vm.NewGoError(err))
		}
		if rng.Start.Sheet != "" && !strings.EqualFold(rng.Start.Sheet, name) {
			panic(s.vm.NewTypeError("range is on another worksheet"))
		}
		rng.Start.Sheet, rng.End.Sheet = name, name
		return s.rangeObject(rng)
	})
	_ = o.Set("Cells", func(c goja.FunctionCall) goja.Value {
		ref := sheet.Ref{Sheet: name, Row: s.index(c.Argument(0), sheet.MaxRows), Col: s.index(c.Argument(1), sheet.MaxCols)}
		return s.rangeObject(sheet.Range{Start: ref, End: ref})
	})
	return o
}

func (s *jsSession) rangeObject(rng sheet.Range) *goja.Object {
	rows, cols := rng.End.Row-rng.Start.Row+1, rng.End.Col-rng.Start.Col+1
	if rows <= 0 || cols <= 0 || rows > maxChanges/cols {
		panic(s.vm.NewTypeError("range is too large"))
	}
	refAt := func(row, col int) sheet.Ref {
		return sheet.Ref{Sheet: rng.Start.Sheet, Row: rng.Start.Row + row, Col: rng.Start.Col + col}
	}
	o := s.vm.NewObject()
	for _, key := range []string{"Value", "Formula"} {
		formula := key == "Formula"
		s.accessor(o, key, func() goja.Value {
			read := func(row, col int) goja.Value {
				cell := s.cell(refAt(row, col))
				if formula && cell.Formula != "" {
					return s.vm.ToValue("=" + cell.Formula)
				}
				return s.cellValue(cell.Value)
			}
			if rows == 1 && cols == 1 {
				return read(0, 0)
			}
			matrix := make([]any, rows)
			for row := range rows {
				values := make([]any, cols)
				for col := range cols {
					values[col] = read(row, col)
				}
				matrix[row] = s.vm.NewArray(values...)
			}
			return s.vm.NewArray(matrix...)
		}, func(input goja.Value) {
			matrix, isMatrix := input.(*goja.Object)
			isMatrix = isMatrix && matrix.ClassName() == "Array"
			pending := make([]sheet.Cell, 0, rows*cols)
			if isMatrix && matrix.Get("length").ToInteger() != int64(rows) {
				panic(s.vm.NewTypeError("array height does not match range"))
			}
			for row := range rows {
				if err := s.ctx.Err(); err != nil {
					panic(s.vm.NewGoError(err))
				}
				var arr *goja.Object
				if isMatrix {
					arr, _ = matrix.Get(fmt.Sprint(row)).(*goja.Object)
					if arr == nil || arr.ClassName() != "Array" || arr.Get("length").ToInteger() != int64(cols) {
						panic(s.vm.NewTypeError("array width does not match range"))
					}
				}
				for col := range cols {
					v := input
					if isMatrix {
						v = arr.Get(fmt.Sprint(col))
						if v == nil {
							v = goja.Undefined()
						}
					}
					cell := s.cell(refAt(row, col))
					cell.Formula = ""
					if formula {
						if value := s.text(v, maxCellText); strings.HasPrefix(value, "=") {
							cell.Formula, cell.Value = strings.TrimPrefix(value, "="), sheet.Value{}
							pending = append(pending, cell)
							continue
						}
					}
					cell.Value = s.value(v)
					pending = append(pending, cell)
				}
			}
			additional := 0
			for i := range pending {
				if _, ok := s.cells[refAt(i/cols, i%cols)]; !ok {
					additional++
				}
			}
			if len(s.result.Cells)+additional > maxChanges {
				panic(s.vm.NewTypeError("macro edits too many cells"))
			}
			for i, cell := range pending {
				if err := s.setCell(refAt(i/cols, i%cols), cell); err != nil {
					panic(s.vm.NewGoError(err))
				}
			}
		})
	}
	return o
}

func (s *jsSession) cellValue(v sheet.Value) goja.Value {
	switch v.Kind {
	case sheet.String, sheet.Error:
		return s.vm.ToValue(v.Str)
	case sheet.Number:
		return s.vm.ToValue(v.Num)
	case sheet.Bool:
		return s.vm.ToValue(v.Bool)
	default:
		return goja.Null()
	}
}

func (s *jsSession) value(v goja.Value) sheet.Value {
	if goja.IsNull(v) || goja.IsUndefined(v) {
		return sheet.Value{}
	}
	if _, object := v.(*goja.Object); object {
		panic(s.vm.NewTypeError("expected a cell value"))
	}
	switch x := v.Export().(type) {
	case int64:
		return sheet.Value{Kind: sheet.Number, Num: float64(x)}
	case float64:
		return sheet.Value{Kind: sheet.Number, Num: x}
	case bool:
		return sheet.Value{Kind: sheet.Bool, Bool: x}
	case string:
		return sheet.Value{Kind: sheet.String, Str: s.text(v, maxCellText)}
	default:
		panic(s.vm.NewTypeError("expected a cell value"))
	}
}

func (s *jsSession) word() *goja.Object {
	o := s.vm.NewObject()
	_ = o.Set("Paragraphs", s.collection(len(s.doc.paragraphs), func(v goja.Value) goja.Value {
		i := s.index(v, len(s.doc.paragraphs))
		p, r := s.vm.NewObject(), s.vm.NewObject()
		s.accessor(r, "Text", func() goja.Value { return s.vm.ToValue(s.paragraphText(i)) }, func(v goja.Value) { s.setParagraph(i, s.text(v, maxDocumentText)) })
		_ = p.Set("Range", r)
		return p
	}))
	whole := s.vm.ToValue(func(c goja.FunctionCall) goja.Value {
		first, last := c.Argument(0), c.Argument(1)
		if goja.IsUndefined(first) && goja.IsUndefined(last) {
			return s.wordRange(s.vm.NewObject(), 0, -1)
		}
		start, end := first.ToInteger(), last.ToInteger()
		if start < 0 || end < start || end > int64(len([]rune(s.wordText()))) {
			panic(s.vm.NewTypeError("invalid document range"))
		}
		return s.wordRange(s.vm.NewObject(), int(start), int(end))
	}).ToObject(s.vm)
	s.wordRange(whole, 0, -1)
	_ = o.Set("Range", whole)
	_ = o.Set("Content", whole)
	return o
}

func (s *jsSession) wordText() string {
	parts := make([]string, len(s.doc.paragraphs))
	for i := range parts {
		parts[i] = s.paragraphText(i)
	}
	return strings.Join(parts, "\n")
}

func (s *jsSession) wordRange(o *goja.Object, start, end int) *goja.Object {
	getRange := func() (string, int, int) {
		content := []rune(s.wordText())
		last := end
		if last < 0 {
			last = len(content)
		}
		first, last := min(start, len(content)), min(last, len(content))
		return string(content), len(string(content[:first])), len(string(content[:last]))
	}
	s.accessor(o, "Text", func() goja.Value {
		content, first, last := getRange()
		return s.vm.ToValue(content[first:last])
	}, func(v goja.Value) {
		content, first, last := getRange()
		replacement := s.text(v, maxDocumentText)
		if strings.Count(content[first:last], "\n") != strings.Count(replacement, "\n") {
			panic(s.vm.NewTypeError("document range must keep the same paragraph count"))
		}
		parts := strings.Split(content[:first]+replacement+content[last:], "\n")
		if len(parts) != len(s.doc.paragraphs) {
			panic(s.vm.NewTypeError("document range includes an embedded line break"))
		}
		for i, content := range parts {
			if content != s.paragraphText(i) {
				s.setParagraph(i, content)
			}
		}
	})
	return o
}

func (s *jsSession) deck() *goja.Object {
	deck := s.vm.NewObject()
	_ = deck.Set("Slides", s.collection(len(s.doc.slides), func(v goja.Value) goja.Value {
		i := s.index(v, len(s.doc.slides))
		slide := s.vm.NewObject()
		_ = slide.Set("Shapes", s.collection(len(s.doc.slides[i]), func(v goja.Value) goja.Value {
			shapes := s.doc.slides[i]
			if name, ok := v.Export().(string); ok {
				for _, sh := range shapes {
					if strings.EqualFold(sh.name, name) {
						return s.shapeObject(i, sh)
					}
				}
				panic(s.vm.NewTypeError("unknown shape %q", name))
			}
			return s.shapeObject(i, shapes[s.index(v, len(shapes))])
		}))
		return slide
	}))
	return deck
}

func (s *jsSession) shapeObject(slide int, sh shapeText) *goja.Object {
	o, frame, r := s.vm.NewObject(), s.vm.NewObject(), s.vm.NewObject()
	_ = o.Set("Name", sh.name)
	_ = frame.Set("TextRange", r)
	_ = o.Set("TextFrame", frame)
	s.accessor(r, "Text", func() goja.Value { return s.vm.ToValue(s.shapeText(slide, sh)) }, func(v goja.Value) { s.setShape(slide, sh, s.text(v, maxDocumentText)) })
	return o
}
