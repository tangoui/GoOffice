package shell

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/history"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/policy"
	"onepage-office/internal/core/store"
)

func TestSettingsControlsPersistAndUseDesktopServices(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.openSettings(0)
	d := driverFor(s)
	picked := t.TempDir()
	var opened string
	var launches int
	s.preferences.defaultPDF = func() error { launches++; return nil }
	s.preferences.openFolder = func(dir string) error { opened = dir; return nil }
	s.preferences.pickFolder = func(string) (string, error) { return picked, nil }
	d.Settle()

	choose := func(label, option string) {
		t.Helper()
		click(t, d, a11y.RoleCombobox, label)
		click(t, d, a11y.RoleOption, option)
	}
	choose("启动时打开", "上次文件")
	choose("默认保存格式", i18n.T("policy.openDocument"))
	click(t, d, a11y.RoleButton, "设为默认")
	if launches != 1 || s.managedSaveExtension(kind.DOC, ".docx") != ".odt" ||
		s.managedSaveExtension(kind.XLS, ".xlsx") != ".ods" || s.managedSaveExtension(kind.PPT, ".pptx") != ".odp" {
		t.Fatal("general controls did not update the active services")
	}
	click(t, d, a11y.RoleButton, "外观")
	choose("界面字号", "16")
	choose("功能区按钮", "仅图标")
	click(t, d, a11y.RoleButton, "保存与备份")
	click(t, d, a11y.RoleSwitch, "自动备份")
	choose("备份间隔", "5 分钟")
	click(t, d, a11y.RoleButton, "更改位置")
	click(t, d, a11y.RoleButton, "打开文件夹")
	if opened != picked {
		t.Fatalf("opened %q, want %q", opened, picked)
	}
	click(t, d, a11y.RoleButton, "编辑")
	for _, title := range []string{"输入时检查拼写", "自动替换为中文引号", "输入时自动编号"} {
		click(t, d, a11y.RoleSwitch, title)
	}
	reopened, warnings := store.Open(s.st.DataDir())
	got := reopened.Settings()
	if len(warnings) != 0 || !got.OpenLastFile || got.DefaultSaveFormat != policy.OpenDocument ||
		got.InterfaceFontSize != 16 || !got.RibbonIconsOnly || !got.DisableAutoBackup ||
		got.BackupMinutes != 5 || got.BackupDirectory != picked ||
		!got.DisableLiveSpelling || !got.DisableChineseQuotes || !got.DisableAutoLists {
		t.Fatalf("reopened settings %+v, warnings %v", got, warnings)
	}
}

func TestStartupFileSkipsMissingRecent(t *testing.T) {
	s := newTestShell(t, kind.Home)
	dir := t.TempDir()
	path := filepath.Join(dir, "report.docx")
	if err := docx.New().Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, filepath.Join(dir, "missing.docx")} {
		if err := s.st.AddRecent(p); err != nil {
			t.Fatal(err)
		}
	}
	if s.StartupFile() != "" {
		t.Fatal("home should be the default")
	}
	v := s.st.Settings()
	v.OpenLastFile = true
	if err := s.st.SaveSettings(v); err != nil {
		t.Fatal(err)
	}
	if got := s.StartupFile(); got != path {
		t.Fatalf("restored file = %q", got)
	}
}

func TestAutoBackupCopiesEditedWordWithoutSavingOriginal(t *testing.T) {
	s := newTestShell(t, kind.Home)
	path := filepath.Join(t.TempDir(), "work.docx")
	if err := docx.New().Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s.OpenPaths([]string{path})
	doc, word := s.ws.Active(), s.activeDocument()
	now := time.Now()
	word.editor.Type("unsaved edit", now)
	s.wordChanged(word)
	root := t.TempDir()
	if err := s.changeBackupDirectory(root); err != nil {
		t.Fatal(err)
	}
	v := s.st.Settings()
	v.DisableAutoBackup, v.BackupMinutes = true, 5
	if err := s.st.SaveSettings(v); err != nil {
		t.Fatal(err)
	}
	if next := s.backupAt(now); !next.IsZero() {
		t.Fatal("disabled backup scheduled a timer")
	}
	v.DisableAutoBackup = false
	if err := s.st.SaveSettings(v); err != nil {
		t.Fatal(err)
	}
	due := now.Add(5 * time.Minute)
	if next := s.backupAt(now); !next.Equal(due) {
		t.Fatalf("backup due at %v, want %v", next, due)
	}
	s.backupAt(due.Add(-time.Second))
	if versions, err := s.versions.List(path); len(versions) != 0 || err != nil {
		t.Fatalf("early backup = %+v, %v", versions, err)
	}
	s.backupAt(due)
	versions, err := history.NewDirectory(root).List(path)
	if err != nil || len(versions) != 1 || versions[0].Source != history.Backup {
		t.Fatalf("backup versions = %+v, %v", versions, err)
	}
	dest := filepath.Join(t.TempDir(), "recovered.docx")
	if err := s.versions.Extract(t.Context(), path, versions[0].ID, dest); err != nil {
		t.Fatal(err)
	}
	recovered, err := docx.Open(t.Context(), dest)
	if err != nil {
		t.Fatal(err)
	}
	if got := recovered.Body[0].(*docx.Paragraph).Text(); got != "unsaved edit" {
		t.Fatalf("recovered %q", got)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) || !doc.Dirty {
		t.Fatal("backup modified the source file or cleared the dirty flag")
	}
}
