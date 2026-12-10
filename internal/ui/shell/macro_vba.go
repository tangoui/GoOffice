package shell

import (
	"context"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/macro"
)

type vbaStorage interface {
	HasVBAProject() bool
	VBAProject() []byte
}

func macroStorageHasScripts(storage macroStorage) bool {
	if storage == nil {
		return false
	}
	vba, _ := storage.(vbaStorage)
	return storage.HasMacroData() || vba != nil && vba.HasVBAProject()
}

func (m *macroShell) loadVBAMacros(storage macroStorage) {
	projects, ok := storage.(vbaStorage)
	if !ok || !projects.HasVBAProject() {
		return
	}
	modules, err := macro.ReadVBAProject(projects.VBAProject())
	if err != nil {
		m.status = i18n.T("macro.vbaReadError", "error", err.Error())
		return
	}
	for _, module := range modules {
		for _, name := range macro.ListVBAProcedures(module.Source) {
			m.entries = append(m.entries, macroEntry{
				name: module.Name + "." + name, source: module.Source, readOnly: true,
				run: func(ctx context.Context, doc *macro.Document) (macro.Result, error) {
					return macro.RunVBA(ctx, module.Source, name, doc)
				},
			})
		}
	}
}
