package sheet

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/ooxml/xmlx"
)

// SetPrintLayout changes only the supplied print settings.
type SetPrintLayout struct {
	Sheet                      string
	Margins                    *PrintMargins
	Paper, FitWidth, FitHeight *int
	Scale                      *uint
	Landscape, Grid, Headings  *bool
}

func (op SetPrintLayout) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	return w.sheetLayout(ws.name, func(name string) error {
		if m := op.Margins; m != nil {
			if err := w.file.SetPageMargins(name, &excelize.PageLayoutMarginsOptions{
				Left: &m.Left, Right: &m.Right, Top: &m.Top, Bottom: &m.Bottom,
			}); err != nil {
				return err
			}
		}
		layout := excelize.PageLayoutOptions{Size: op.Paper, FitToWidth: op.FitWidth, FitToHeight: op.FitHeight, AdjustTo: op.Scale}
		if op.Landscape != nil {
			orientation := "portrait"
			if *op.Landscape {
				orientation = "landscape"
			}
			layout.Orientation = &orientation
		}
		if err := w.file.SetPageLayout(name, &layout); err != nil {
			return err
		}
		if op.FitWidth != nil && op.FitHeight != nil {
			fit := *op.FitWidth != 0 || *op.FitHeight != 0
			if err := w.file.SetSheetProps(name, &excelize.SheetPropsOptions{FitToPage: &fit}); err != nil {
				return err
			}
		}
		if op.Grid == nil && op.Headings == nil {
			return nil
		}
		return w.setPrintOptions(ws, op.Grid, op.Headings)
	})
}

func (w *Workbook) setPrintOptions(ws *Sheet, grid, headings *bool) error {
	if _, err := w.file.WriteToBuffer(); err != nil {
		return err
	}
	part, ok := w.file.Pkg.Load(ws.part)
	if !ok {
		return fmt.Errorf("missing worksheet part %q", ws.part)
	}
	root, err := xmlx.Parse(part.([]byte))
	if err != nil {
		return err
	}
	ns := root.Namespace()
	options := root.Child(ns, "printOptions")
	if options == nil {
		// CT_Worksheet places printOptions immediately before pageMargins.
		afterOptions := []string{"pageMargins", "pageSetup", "headerFooter", "rowBreaks", "colBreaks",
			"customProperties", "cellWatches", "ignoredErrors", "smartTags", "drawing", "legacyDrawing",
			"legacyDrawingHF", "picture", "oleObjects", "controls", "webPublishItems", "tableParts", "extLst"}
		index := slices.IndexFunc(root.Children, func(n xmlx.Node) bool {
			return n.Kind == xmlx.Element && n.Namespace() == ns && slices.Contains(afterOptions, n.Name.Local)
		})
		if index < 0 {
			index = len(root.Children)
		}
		root.Children = slices.Insert(root.Children, index, xmlx.NewElement(root, ns, root.Name.Space, "printOptions"))
		options = &root.Children[index]
	}
	if grid != nil {
		options.SetAttr("", "", "gridLines", strconv.FormatBool(*grid))
	}
	if headings != nil {
		options.SetAttr("", "", "headings", strconv.FormatBool(*headings))
	}
	var data bytes.Buffer
	if err := root.Encode(&data); err != nil {
		return err
	}
	w.file.Pkg.Store(ws.part, data.Bytes())
	w.file.Sheet.Delete(ws.part)
	return nil
}

// SetPrintArea replaces the worksheet's print area. A nil range clears it.
type SetPrintArea struct {
	Sheet  string
	Range  *Range
	Append bool
}

func (op SetPrintArea) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	name := excelize.DefinedName{Name: "_xlnm.Print_Area", Scope: ws.name}
	if op.Range != nil {
		region, err := localRange(*op.Range, ws)
		if err != nil {
			return nil, err
		}
		a, b := region.Start, region.End
		a.Sheet, a.AbsRow, a.AbsCol = ws.name, true, true
		b.AbsRow, b.AbsCol = true, true
		name.RefersTo = FormatRef(a) + ":" + FormatRef(b)
		if op.Append {
			for _, previous := range w.file.GetDefinedName() {
				if strings.EqualFold(previous.Name, name.Name) && strings.EqualFold(previous.Scope, name.Scope) && previous.RefersTo != "" {
					name.RefersTo = previous.RefersTo + "," + name.RefersTo
					break
				}
			}
		}
	}
	return w.sheetLayout(ws.name, func(string) error {
		for _, previous := range w.file.GetDefinedName() {
			if strings.EqualFold(previous.Name, name.Name) && strings.EqualFold(previous.Scope, name.Scope) {
				if err := w.file.DeleteDefinedName(&previous); err != nil {
					return err
				}
			}
		}
		if op.Range == nil {
			return nil
		}
		return w.file.SetDefinedName(&name)
	})
}

type ChangePageBreak struct {
	Sheet  string
	At     Ref
	Remove bool
}

type SetPrintTitles struct {
	Sheet         string
	Rows, Columns PrintTracks
}

func (op SetPrintTitles) Apply(w *Workbook) (Op, error) {
	return w.sheetLayout(op.Sheet, func(name string) error {
		defined := excelize.DefinedName{Name: "_xlnm.Print_Titles", Scope: name}
		for _, previous := range w.file.GetDefinedName() {
			if strings.EqualFold(previous.Name, defined.Name) && strings.EqualFold(previous.Scope, name) {
				if err := w.file.DeleteDefinedName(&previous); err != nil {
					return err
				}
			}
		}
		prefix := "'" + strings.ReplaceAll(name, "'", "''") + "'!"
		var parts []string
		if op.Rows.First != 0 {
			parts = append(parts, prefix+op.Rows.Format(true))
		}
		if op.Columns.First != 0 {
			parts = append(parts, prefix+op.Columns.Format(false))
		}
		if len(parts) == 0 {
			return nil
		}
		defined.RefersTo = strings.Join(parts, ",")
		return w.file.SetDefinedName(&defined)
	})
}

type SetPrintHeaderFooter struct {
	Sheet, Header, Footer string
}

func (op SetPrintHeaderFooter) Apply(w *Workbook) (Op, error) {
	return w.sheetLayout(op.Sheet, func(name string) error {
		opts, err := w.file.GetHeaderFooter(name)
		if err != nil {
			return err
		}
		if opts == nil {
			opts = &excelize.HeaderFooterOptions{}
		}
		opts.OddHeader, opts.OddFooter = op.Header, op.Footer
		return w.file.SetHeaderFooter(name, opts)
	})
}

func (op ChangePageBreak) Apply(w *Workbook) (Op, error) {
	return w.sheetLayout(op.Sheet, func(name string) error {
		at := FormatRef(Ref{Row: op.At.Row, Col: op.At.Col})
		if op.Remove {
			return w.file.RemovePageBreak(name, at)
		}
		return w.file.InsertPageBreak(name, at)
	})
}

// ResetPageBreaks restores automatic pagination for a worksheet.
type ResetPageBreaks struct{ Sheet string }

func (op ResetPageBreaks) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	return w.editWorksheetXML(ws, Range{}, func(root *xmlx.Node) error {
		ns := root.Namespace()
		root.Children = slices.DeleteFunc(root.Children, func(node xmlx.Node) bool {
			return node.Is(ns, "rowBreaks") || node.Is(ns, "colBreaks")
		})
		return nil
	})
}
