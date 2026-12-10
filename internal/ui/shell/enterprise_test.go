package shell

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/macro"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/plugin"
	"onepage-office/internal/core/policy"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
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

func TestInstalledPluginUsesDocumentSandbox(t *testing.T) {
	dir := t.TempDir()
	installTestPlugin(t, dir, `ActiveDocument.Paragraphs(1).Range.Text = "From plugin";`)
	st, warnings := store.OpenWithPolicy(dir, policy.Rules{DisableMacros: true})
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	reg, ws := command.New(), workspace.New()
	ws.New(kind.DOC)
	s := New(reg, ws, st)
	RegisterCommands(reg, s)
	driver := driverFor(s)
	driver.Settle()
	if err := s.macroPermission(ws.Active()).Check(); !errors.Is(err, macro.ErrBlocked) {
		t.Errorf("managed macro policy = %v", err)
	}
	click(t, driver, a11y.RoleButton, "插入样例")
	editor := s.activeDocument().editor
	text := func() string { return editor.Document.Body[0].(*docx.Paragraph).Text() }
	if text() != "From plugin" {
		t.Fatalf("plugin result = %q", text())
	}
	if !editor.Undo() || text() != "" {
		t.Fatal("plugin edit was not undone")
	}
}

type recordPluginRunner struct {
	invocation plugin.Invocation
	target     *workspace.Doc
}

func (p *recordPluginRunner) RunPlugin(invocation plugin.Invocation, target *workspace.Doc) error {
	p.invocation, p.target = invocation, target
	return nil
}

func TestPluginAddsRibbonButton(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	installTestPlugin(t, s.st.DataDir(), "Application.ActiveDocument;")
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

func installTestPlugin(t *testing.T, dataDir, script string) {
	t.Helper()
	dir := filepath.Join(dataDir, "plugins", "sample")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`{"id":"sample","script":"main.js","buttons":[{"id":"insert","label":{"en":"Insert sample","zh-CN":"插入样例"},"documents":["doc"]}]}`)
	for name, content := range map[string][]byte{"manifest.json": manifest, "main.js": []byte(script)} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
