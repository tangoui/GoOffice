package sheet

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
)

func (w *Workbook) TabColor(name string) string {
	ws := w.Sheet(name)
	if ws == nil {
		return ""
	}
	rgb := ws.tabColor
	if len(rgb) == 8 {
		return rgb[2:]
	}
	return rgb
}

func (w *Workbook) SheetVisible(name string) bool {
	visible, _ := w.file.GetSheetVisible(name)
	return visible
}

type SetSheetVisible struct {
	Name    string
	Visible bool
}

func (op SetSheetVisible) Apply(w *Workbook) (Op, error) {
	if w.structureLocked {
		return nil, ErrWorkbookStructureLocked
	}
	s, err := w.requireSheet(op.Name)
	if err != nil {
		return nil, err
	}
	if !op.Visible && w.ActiveSheet() == s {
		return nil, fmt.Errorf("不能隐藏当前工作表")
	}
	return w.sheetLayout(s.name, func(name string) error {
		return w.file.SetSheetVisible(name, op.Visible)
	})
}

type DuplicateSheet struct{ From, Name string }

type DefinedName struct{ Name, Ref, Scope string }

func (w *Workbook) DefinedNames() []DefinedName {
	names := w.file.GetDefinedName()
	out := make([]DefinedName, 0, len(names))
	for _, value := range names {
		if !strings.HasPrefix(value.Name, "_xlnm.") {
			out = append(out, DefinedName{value.Name, value.RefersTo, value.Scope})
		}
	}
	return out
}

type ProtectSheet struct {
	Name, Password string
	Enable         bool
}

func (op ProtectSheet) Apply(w *Workbook) (Op, error) {
	return w.sheetLayout(op.Name, func(name string) error {
		if op.Enable {
			return w.file.ProtectSheet(name, &excelize.SheetProtectionOptions{
				AlgorithmName: "SHA-512", Password: op.Password,
				SelectLockedCells: true, SelectUnlockedCells: true,
			})
		}
		return w.file.UnprotectSheet(name, op.Password)
	})
}

func (op DuplicateSheet) Apply(w *Workbook) (Op, error) {
	if w.structureLocked {
		return nil, ErrWorkbookStructureLocked
	}
	src, err := w.requireSheet(op.From)
	if err != nil {
		return nil, err
	}
	if w.Sheet(op.Name) != nil {
		return nil, fmt.Errorf("已有同名工作表")
	}
	return w.reshape(Change{Structural: true}, [2]string{}, func() error {
		from, err := w.file.GetSheetIndex(src.name)
		if err != nil {
			return err
		}
		target, err := w.file.NewSheet(op.Name)
		if err != nil {
			return err
		}
		return w.file.CopySheet(from, target)
	})
}

type SetTabColor struct {
	Sheet string
	RGB   string
}

var ErrWorkbookStructureLocked = i18n.Error("sheet.workbook.structureLocked")

func (w *Workbook) StructureLocked() bool { return w.structureLocked }

type ProtectWorkbook struct {
	Password string
	Enable   bool
}

func (op ProtectWorkbook) Apply(w *Workbook) (Op, error) {
	if op.Enable == w.structureLocked {
		return nil, nil
	}
	return w.reshape(Change{Structural: true}, [2]string{}, func() error {
		if op.Enable {
			return w.file.ProtectWorkbook(&excelize.WorkbookProtectionOptions{LockStructure: true, Password: op.Password})
		}
		return w.file.UnprotectWorkbook(op.Password)
	})
}

func (op SetTabColor) Apply(w *Workbook) (Op, error) {
	return w.sheetLayout(op.Sheet, func(name string) error {
		color := strings.TrimPrefix(op.RGB, "#")
		if len(color) == 6 {
			color = "FF" + color
		}
		return w.file.SetSheetProps(name, &excelize.SheetPropsOptions{TabColorRGB: &color})
	})
}
