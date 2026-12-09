package shell

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"gooffice/internal/core/i18n"
	"gooffice/internal/core/kind"
	"gooffice/internal/core/plugin"
	"gooffice/internal/core/policy"
	"gooffice/internal/core/store"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/command"
)

func TestPolicyLocksSettings(t *testing.T) {
	rules := policy.Rules{Language: "en", DefaultSaveFormat: policy.OpenDocument,
		DisableAutoUpdate: true, DisableMacros: true, DisableTranslation: true, DisablePlugins: true}
	st, warnings := store.OpenWithPolicy(t.TempDir(), rules)
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	settings := st.Settings()
	settings.Locale = "ja"
	if err := st.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	if st.Settings().Locale != "en" || st.Settings().DefaultSaveFormat != policy.OpenDocument {
		t.Fatalf("effective settings = %+v", st.Settings())
	}
	reg := command.New()
	s := New(reg, workspace.New(), st)
	RegisterCommands(reg, s)
	if got := s.managedSaveExtension(kind.DOC, ".docx"); got != ".odt" || s.MacrosAllowed() || s.TranslationAllowed() {
		t.Fatalf("policy: default=%s, macros=%v, translation=%v", got, s.MacrosAllowed(), s.TranslationAllowed())
	}
	old := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocale(old) })
	i18n.SetLocale("en")
	s.openSettings(0)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1280, Height: 800, Accessibility: true})
	d.Settle()
	for _, name := range []string{i18n.T("policy.locked"), i18n.T("policy.openDocument")} {
		if _, ok := d.A11yFind(a11y.RoleText, name); !ok {
			t.Errorf("settings has no visible lock state %q", name)
		}
	}
}

func TestTranslationPolicyBlocksWordCommand(t *testing.T) {
	st, warnings := store.OpenWithPolicy(t.TempDir(), policy.Rules{DisableTranslation: true})
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	reg, ws := command.New(), workspace.New()
	ws.New(kind.DOC)
	s := New(reg, ws, st)
	RegisterCommands(reg, s)
	d := driverFor(s)
	d.Settle()
	if !s.wordReady() {
		t.Fatal("expected editable Word document")
	}
	if err := reg.Run("d:translate"); err == nil {
		t.Fatal("translation opened while disabled by policy")
	}
}

type recordPluginRunner struct {
	invocation plugin.Invocation
	target     *workspace.Doc
}

func (p *recordPluginRunner) RunPlugin(_ context.Context, invocation plugin.Invocation, target *workspace.Doc) error {
	p.invocation, p.target = invocation, target
	return nil
}

func TestPluginAddsRibbonButton(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	dir := filepath.Join(s.st.DataDir(), "plugins", "sample")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`{"id":"sample","script":"main.js","buttons":[{"id":"insert","label":{"en":"Insert sample","zh-CN":"插入样例"},"documents":["doc"]}]}`)
	for name, content := range map[string][]byte{"manifest.json": manifest, "main.js": []byte("Application.ActiveDocument;")} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	runner := &recordPluginRunner{}
	s.BindPluginRunner(runner)
	name := "插入样例"
	old := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocale(old) })
	i18n.SetLocale("zh-CN")
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	d.Settle()
	button, ok := d.A11yFind(a11y.RoleButton, name)
	if !ok {
		t.Fatal("localized plugin ribbon button is missing")
	}
	d.Click(center(button.Bounds))
	d.Settle()
	if runner.invocation.PluginID != "sample" || runner.invocation.ButtonID != "insert" ||
		runner.invocation.Script != "Application.ActiveDocument;" || runner.target != s.ws.Active() {
		t.Fatalf("plugin invocation = %+v, target = %v", runner.invocation, runner.target)
	}
}
