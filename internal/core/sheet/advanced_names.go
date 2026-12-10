package sheet

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/sheet/formula"
)

// EditDefinedName creates, updates, or deletes a scoped name.
type EditDefinedName struct {
	Before, After *DefinedName
}

func (op EditDefinedName) Apply(w *Workbook) (Op, error) {
	var before, after *excelize.DefinedName
	names := w.file.GetDefinedName()
	if op.Before != nil {
		for _, name := range names {
			if sameDefinedName(name, *op.Before) && !builtInName(name.Name) {
				before = &name
				break
			}
		}
		if before == nil {
			return nil, fmt.Errorf("名称 %q 已不存在", op.Before.Name)
		}
	}
	if op.After != nil {
		name := *op.After
		name.Name = strings.TrimSpace(name.Name)
		name.Ref = strings.TrimPrefix(strings.TrimSpace(name.Ref), "=")
		if name.Name == "" || name.Ref == "" || builtInName(name.Name) {
			return nil, fmt.Errorf("请输入有效的名称和引用")
		}
		if name.Scope == "" || strings.EqualFold(name.Scope, "Workbook") {
			name.Scope = ""
		} else {
			scope := w.Sheet(name.Scope)
			if scope == nil {
				return nil, fmt.Errorf("作用域工作表 %q 不存在", name.Scope)
			}
			name.Scope = scope.Name()
		}
		for _, candidate := range names {
			if sameDefinedName(candidate, name) && (before == nil || candidate != *before) {
				return nil, fmt.Errorf("此作用域内已经有名称 %q", name.Name)
			}
		}
		after = &excelize.DefinedName{Name: name.Name, Scope: name.Scope, RefersTo: name.Ref}
		if before != nil {
			after.Comment = before.Comment
		}
	}
	if before == nil && after == nil {
		return nil, nil
	}
	return w.reshape(Change{Structural: true}, [2]string{}, func() error {
		if before != nil {
			if err := w.file.DeleteDefinedName(before); err != nil {
				return err
			}
		}
		if after != nil {
			if err := w.file.SetDefinedName(after); err != nil {
				return err
			}
			if before != nil && before.Name != after.Name && strings.EqualFold(before.Scope, excelizeDefinedNameScope(after.Scope)) {
				resolve := func(scope string) bool {
					for _, candidate := range names {
						if strings.EqualFold(candidate.Name, before.Name) && strings.EqualFold(candidate.Scope, scope) {
							return candidate == *before
						}
					}
					return before.Scope == "Workbook"
				}
				return w.rewriteFormulas(func(ref Ref, expression string) (Ref, string, bool) {
					updated := formula.RenameDefinedName(expression, before.Name, after.Name, func(scope string) bool {
						if scope == "" {
							scope = ref.Sheet
						}
						return resolve(scope)
					})
					return ref, updated, updated != expression
				})
			}
		}
		return nil
	})
}

func sameDefinedName(actual excelize.DefinedName, name DefinedName) bool {
	return strings.EqualFold(actual.Name, name.Name) && strings.EqualFold(actual.Scope, excelizeDefinedNameScope(name.Scope))
}

func excelizeDefinedNameScope(scope string) string {
	if scope == "" {
		return "Workbook"
	}
	return scope
}

func builtInName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, "_xlnm.") || strings.HasPrefix(lower, strings.ToLower(subtotalNamePrefix))
}
