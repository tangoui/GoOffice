package store

import (
	"reflect"
	"testing"
	"time"

	"onepage-office/internal/core/policy"
)

func TestOfficePreferencesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st, _ := Open(dir)
	v := st.Settings()
	if v.BackupInterval() != time.Minute || v.DisableAutoBackup || v.DisableLiveSpelling || v.DisableChineseQuotes || v.DisableAutoLists {
		t.Fatal("editing and backup defaults should be enabled")
	}
	v.OpenLastFile, v.RibbonIconsOnly = true, true
	v.DefaultSaveFormat, v.InterfaceFontSize = policy.OpenDocument, 16
	v.DisableAutoBackup, v.BackupMinutes, v.BackupDirectory = true, 5, dir
	v.DisableLiveSpelling, v.DisableChineseQuotes, v.DisableAutoLists = true, true, true
	if err := st.SaveSettings(v); err != nil {
		t.Fatal(err)
	}
	reopened, warnings := Open(dir)
	if len(warnings) != 0 || !reflect.DeepEqual(reopened.Settings(), v) {
		t.Fatalf("reloaded settings = %+v, warnings %v", reopened.Settings(), warnings)
	}
}
