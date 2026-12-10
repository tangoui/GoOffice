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
		plan = append(plan, RenamePDF{Source: path, Target: target})
	}
	for _, file := range plan {
		if !seen[file.Target] {
			if err := checkPDFRenameTarget(file.Target); err != nil {
				return nil, err
			}
		}
	}
	return plan, nil
}

// RenamePDFs stages overlapping names and falls back to a checked rename
// on filesystems that cannot create a hard link.
func RenamePDFs(ctx context.Context, plan []RenamePDF) error {
	return renamePDFs(ctx, plan, os.Link)
}

func renamePDFs(ctx context.Context, plan []RenamePDF, link func(string, string) error) error {
	sources := make(map[string]bool, len(plan))
	for _, file := range plan {
		if file.Source != file.Target {
			sources[file.Source] = true
		}
	}
	moves := plan
	for _, file := range plan {
		if file.Source == file.Target || !sources[file.Target] {
			continue
		}
		dirs := make(map[string]string)
		defer func() {
			for _, dir := range dirs {
				// Keep any staged file whose rollback failed.
				_ = os.Remove(dir)
			}
		}()
		var err error
		moves, err = stagePDFRenameMoves(ctx, plan, dirs)
		if err != nil {
			return err
		}
		break
	}
	renamed := make([]RenamePDF, 0, len(moves))
	for _, file := range moves {
		if file.Source == file.Target {
			continue
		}
		err := ctx.Err()
		if err == nil {
			err = renamePDFExclusive(file.Source, file.Target, link)
		}
		if err == nil {
			renamed = append(renamed, file)
			continue
		}
		for i := len(renamed) - 1; i >= 0; i-- {
			item := renamed[i]
			err = errors.Join(err, renamePDFExclusive(item.Target, item.Source, link))
		}
		return err
	}
	return nil
}

func stagePDFRenameMoves(ctx context.Context, plan []RenamePDF, dirs map[string]string) ([]RenamePDF, error) {
	stages := make([]RenamePDF, 0, len(plan)*2)
	publish := make([]RenamePDF, 0, len(plan))
	for i, file := range plan {
		if file.Source == file.Target {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		parent := filepath.Dir(file.Source)
		dir := dirs[parent]
		if dir == "" {
			var err error
			dir, err = os.MkdirTemp(parent, ".onepage-pdf-rename-")
			if err != nil {
				return nil, err
			}
			dirs[parent] = dir
		}
		temp := filepath.Join(dir, fmt.Sprintf("%d.pdf", i))
		stages = append(stages, RenamePDF{Source: file.Source, Target: temp})
		publish = append(publish, RenamePDF{Source: temp, Target: file.Target})
	}
	return append(stages, publish...), nil
}

func checkPDFRenameTarget(path string) error {
	_, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err == nil:
		return fmt.Errorf("%s: %w", path, os.ErrExist)
	default:
		return err
	}
}

func renamePDFExclusive(from, to string, link func(string, string) error) error {
	if linkErr := link(from, to); linkErr != nil {
		if err := checkPDFRenameTarget(to); err != nil {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			return errors.Join(linkErr, err)
		}
		return nil
	}
	if err := os.Remove(from); err != nil {
		return errors.Join(err, os.Remove(to))
	}
	return nil
}
