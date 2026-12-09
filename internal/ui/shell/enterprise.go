package shell

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/i18n"
	"gooffice/internal/core/kind"
	"gooffice/internal/core/plugin"
	"gooffice/internal/core/policy"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/ribbon"
	"gooffice/internal/ui/widget"
)

// PluginRunner executes the script through the macro sandbox against target.
// The bridge is responsible for document edits, undo and a bounded runtime.
type PluginRunner interface {
	RunPlugin(ctx context.Context, invocation plugin.Invocation, target *workspace.Doc) error
}

type pluginState struct {
	runner PluginRunner
	items  []plugin.Plugin
}

func (s *Shell) BindPluginRunner(runner PluginRunner) {
	s.plugins = pluginState{}
	if runner == nil || s.st.Policy().DisablePlugins {
		return
	}
	entries, err := plugin.Load(filepath.Join(s.st.DataDir(), "plugins"))
	if err != nil {
		widget.Toast(fmt.Sprintf(i18n.T("policy.pluginLoadError"), err.Error()))
	}
	s.plugins = pluginState{runner: runner, items: entries}
}

func (s *Shell) MacrosAllowed() bool      { return !s.st.Policy().DisableMacros }
func (s *Shell) TranslationAllowed() bool { return !s.st.Policy().DisableTranslation }

func (s *Shell) registerPlugins(add func(command.Command)) {
	add(command.Command{ID: "plugin", Label: i18n.T("policy.plugins"),
		Enabled: func() bool { return s.plugins.runner != nil && !s.st.Policy().DisablePlugins },
		Run:     s.runPlugin,
	})
}

func (s *Shell) pluginRibbonItems(d *workspace.Doc) []ribbon.Item {
	if d.RibbonTab != "ribbon.tab.home" || s.plugins.runner == nil || s.st.Policy().DisablePlugins {
		return nil
	}
	var buttons []ribbon.Item
	for _, p := range s.plugins.items {
		for _, b := range p.Buttons {
			if b.AppliesTo(d.Kind) {
				if len(buttons) == 0 {
					buttons = append(buttons, ribbon.Sep())
				}
				buttons = append(buttons, ribbon.B(b.Label(i18n.Locale()), "box", "plugin:"+p.ID+"/"+b.ID))
			}
		}
	}
	return buttons
}

func (s *Shell) runPlugin(id string) {
	runner, target := s.plugins.runner, s.ws.Active()
	if runner == nil || s.st.Policy().DisablePlugins {
		return
	}
	for _, p := range s.plugins.items {
		for _, b := range p.Buttons {
			if id == p.ID+"/"+b.ID && b.AppliesTo(target.Kind) {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := runner.RunPlugin(ctx, p.Invoke(b), target); err != nil {
					widget.Toast(fmt.Sprintf(i18n.T("policy.pluginRunError"), err.Error()))
				}
				return
			}
		}
	}
}

func (s *Shell) managedSaveExtension(k kind.Kind, fallback string) string {
	open := s.st.Policy().DefaultSaveFormat
	if open == "" {
		return fallback
	}
	var office, document string
	switch k {
	case kind.DOC:
		office, document = ".docx", ".odt"
	case kind.XLS:
		office, document = ".xlsx", ".ods"
	case kind.PPT:
		office, document = ".pptx", ".odp"
	}
	if open == policy.OpenDocument {
		return document
	}
	return office
}

func (s *Shell) drawManagedSaveFormat(c *ui.Context) bool {
	format := s.st.Policy().DefaultSaveFormat
	if format == "" {
		return false
	}
	value := i18n.T("policy.officeOpenXML")
	if format == policy.OpenDocument {
		value = i18n.T("policy.openDocument")
	}
	s.settingRow(c, i18n.T("settings.defaultFileFormat"), "", func() {
		label(c, value, 13, s.palette().Ink2)
		s.drawPolicyLock(c)
	})
	return true
}

func (s *Shell) drawManagedFeatures(c *ui.Context) {
	rules := s.st.Policy()
	for _, recorded := range []struct {
		name     string
		disabled bool
	}{
		{i18n.T("policy.autoUpdate"), rules.DisableAutoUpdate},
		{i18n.T("policy.macros"), rules.DisableMacros},
		{i18n.T("policy.translation"), rules.DisableTranslation},
		{i18n.T("policy.plugins"), rules.DisablePlugins},
	} {
		if recorded.disabled {
			s.settingRow(c, recorded.name, "", func() {
				label(c, i18n.T("policy.disabled"), 13, s.palette().Ink2)
				s.drawPolicyLock(c)
			})
		}
	}
}

func (s *Shell) drawPolicyLock(c *ui.Context) {
	p := s.palette()
	ui.Row(c, func() {
		s.symbol(c, "lock", 14, p.Ink3)
		label(c, i18n.T("policy.locked"), 11, p.Ink3)
	}, layout.Middle(), layout.Gap(4))
}
