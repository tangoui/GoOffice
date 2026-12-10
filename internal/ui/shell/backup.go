package shell

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/history"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/odf"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type autoBackup struct {
	next     time.Time
	interval time.Duration
	copies   map[string][sha256.Size]byte
	recovery map[*workspace.Doc]string
}

func (s *Shell) backupDirectory(v store.Settings) string {
	if v.BackupDirectory != "" {
		return v.BackupDirectory
	}
	if s.st.DataDir() == "" {
		return ""
	}
	return filepath.Join(s.st.DataDir(), "versions")
}

func (s *Shell) changeBackupDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	settings := s.st.Settings()
	settings.BackupDirectory = dir
	err := s.st.SaveSettings(settings)
	s.versions = history.NewDirectory(dir)
	s.backup = autoBackup{}
	if s.history.path != "" {
		s.history.restore = false
		s.history.selected = ""
		s.refreshHistory(s.history.path)
	}
	return err
}

func (s *Shell) tickBackup(c *ui.Context) {
	if next := s.backupAt(c.Now()); !next.IsZero() {
		c.WakeAt(next)
	}
}

func (s *Shell) backupAt(now time.Time) time.Time {
	prefs := s.st.Settings()
	state := &s.backup
	dir := s.backupDirectory(prefs)
	if prefs.DisableAutoBackup || dir == "" {
		state.next = time.Time{}
		return time.Time{}
	}
	docs := s.ws.Docs()
	dirty := false
	for _, doc := range docs {
		dirty = dirty || backupEligible(doc)
	}
	if !dirty {
		state.next = time.Time{}
		return time.Time{}
	}
	interval := prefs.BackupInterval()
	if state.next.IsZero() || interval != state.interval {
		state.next, state.interval = now.Add(interval), interval
	} else if !now.Before(state.next) {
		state.next = now.Add(interval)
		for _, doc := range docs {
			if backupEligible(doc) {
				if err := s.backupDocument(doc, dir, now); err != nil {
					widget.Toast(i18n.T("shell.version_history.couldnTKeepVersionHistory") + err.Error())
				}
			}
		}
	}
	return state.next
}

func (s *Shell) removeRecoveryCopy(doc *workspace.Doc) {
	if path := s.backup.recovery[doc]; path != "" {
		_ = os.Remove(path)
		delete(s.backup.recovery, doc)
	}
}

func backupEligible(doc *workspace.Doc) bool {
	if !doc.Dirty {
		return false
	}
	switch v := doc.Payload.(type) {
	case *wordDocument:
		return v.editor != nil
	case *xlsDocument:
		return v.book != nil && !v.calculating && v.edit == nil
	case *pptDocument:
		return v.p != nil
	case *pdfDocument:
		return v.Session != nil && v.fixed == nil
	}
	return false
}

func (s *Shell) backupDocument(doc *workspace.Doc, root string, now time.Time) error {
	path := doc.Path
	state := &s.backup
	var recovery string
	if path == "" || doc.ConvertOnSave {
		recovery = state.recovery[doc]
		if recovery == "" {
			ext := backupExtension(doc)
			dir := filepath.Join(root, "recovery")
			if err := os.MkdirAll(dir, 0700); err != nil {
				return err
			}
			recovery = filepath.Join(dir, now.UTC().Format("20060102T150405.000000000Z")+"-"+doc.ID+ext)
		}
		path = recovery
	}
	ctx := context.Background()
	if recovery != "" {
		if err := s.writeBackupCopy(ctx, doc, recovery); err != nil {
			return err
		}
		if state.recovery == nil {
			state.recovery = make(map[*workspace.Doc]string)
		}
		state.recovery[doc] = recovery
		return nil
	}
	dir, err := os.MkdirTemp("", "onepage-office-backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	copyPath := filepath.Join(dir, filepath.Base(path))
	if err := s.writeBackupCopy(ctx, doc, copyPath); err != nil {
		return err
	}
	hash, err := backupHash(copyPath)
	if err != nil {
		return err
	}
	if state.copies[path] == hash {
		return nil
	}
	if err := s.versions.Record(path, copyPath, history.Backup, now, s.historyLimit()); err != nil {
		return err
	}
	if state.copies == nil {
		state.copies = make(map[string][sha256.Size]byte)
	}
	state.copies[path] = hash
	if s.history.path == path {
		s.refreshHistory(path)
	}
	return nil
}

func backupExtension(doc *workspace.Doc) string {
	switch v := doc.Payload.(type) {
	case *wordDocument:
		if ext := wordMacroExtension(v.editor.Document); ext != "" {
			return ext
		}
	case *xlsDocument:
		if ext := sheetMacroExtension(v.book); ext != "" {
			return ext
		}
	}
	return map[kind.Kind]string{kind.DOC: ".docx", kind.XLS: ".xlsx", kind.PPT: ".pptx", kind.PDF: ".pdf"}[doc.Kind]
}

func backupHash(path string) ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return sum, err
	}
	hash.Sum(sum[:0])
	return sum, nil
}

func (s *Shell) writeBackupCopy(ctx context.Context, doc *workspace.Doc, path string) error {
	password := s.officePasswords[doc]
	switch v := doc.Payload.(type) {
	case *wordDocument:
		return writeWordFile(ctx, path, v.editor.Document, v.textEncoding, password)
	case *xlsDocument:
		if password != "" && !strings.HasSuffix(strings.ToLower(path), "xlsx") && !strings.HasSuffix(strings.ToLower(path), "xlsm") {
			return openFormatPasswordError
		}
		switch extension(path) {
		case ".ods":
			return odf.SaveSheet(ctx, path, v.book)
		case ".xls":
			return v.book.WriteBIFF8Copy(ctx, path)
		}
		return v.book.WriteCopyWithPassword(ctx, path, password)
	case *pptDocument:
		return writePresentationFile(ctx, path, v.p, password)
	case *pdfDocument:
		return v.Session.WriteCopy(ctx, path)
	}
	return nil
}
