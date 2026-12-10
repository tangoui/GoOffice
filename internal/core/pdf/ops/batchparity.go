package ops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"onepage-office/internal/core/i18n"
)

type RenamePDF struct{ Source, Target string }

func PlanPDFRename(files []string, prefix string) ([]RenamePDF, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" || strings.ContainsAny(prefix, "/\\:*?\"<>|\x00") || prefix == "." || prefix == ".." {
		return nil, i18n.Error("pdf.parity.renamePrefix")
	}
	plan := make([]RenamePDF, 0, len(files))
	seen := make(map[string]bool, len(files))
	for i, name := range files {
		path, err := filepath.Abs(name)
		if err != nil {
			return nil, err
		}
		if seen[path] || !strings.EqualFold(filepath.Ext(path), ".pdf") {
			return nil, i18n.Error("pdf.toolpage.selectAPdfFile")
		}
		seen[path] = true
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, i18n.Error("pdf.toolpage.selectAPdfFile")
		}
		target := filepath.Join(filepath.Dir(path), fmt.Sprintf("%s-%02d.pdf", prefix, i+1))
		if path != target {
			if _, err := os.Lstat(target); err == nil {
				return nil, fmt.Errorf("%s: %w", target, os.ErrExist)
			} else if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
		plan = append(plan, RenamePDF{Source: path, Target: target})
	}
	return plan, nil
}

// RenamePDFs uses an exclusive hard link before unlinking the original so a
// file created after the preview cannot be overwritten.
func RenamePDFs(ctx context.Context, plan []RenamePDF) error {
	renamed := make([]RenamePDF, 0, len(plan))
	for _, file := range plan {
		if file.Source == file.Target {
			continue
		}
		err := ctx.Err()
		if err == nil {
			err = renamePDFExclusive(file.Source, file.Target)
		}
		if err == nil {
			renamed = append(renamed, file)
			continue
		}
		for i := len(renamed) - 1; i >= 0; i-- {
			item := renamed[i]
			err = errors.Join(err, renamePDFExclusive(item.Target, item.Source))
		}
		return err
	}
	return nil
}

func renamePDFExclusive(from, to string) error {
	if err := os.Link(from, to); err != nil {
		return err
	}
	if err := os.Remove(from); err != nil {
		return errors.Join(err, os.Remove(to))
	}
	return nil
}
