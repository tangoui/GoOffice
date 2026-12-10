// Package history manages compressed local snapshots of saved documents.
package history

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"onepage-office/internal/core/pdf/atomicfile"
)

const DefaultLimit = 500 * 1024 * 1024

type Source string

const (
	Saved  Source = "save"
	Backup Source = "backup"
)

const timestamp = "20060102T150405.000000000Z"

var ErrExternalChange = errors.New("文件已被其他程序修改")

type Version struct {
	ID     string
	Time   time.Time
	Source Source
	Size   int64
}

type Store struct {
	root string
	mu   sync.Mutex
}

func New(dataDir string) *Store {
	if dataDir == "" {
		return NewDirectory("")
	}
	return NewDirectory(filepath.Join(dataDir, "versions"))
}

func NewDirectory(dir string) *Store { return &Store{root: dir} }

func (s *Store) directory(path string) (string, error) {
	if s.root == "" || path == "" {
		return "", errors.New("历史版本目录不可用")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return filepath.Join(s.root, fmt.Sprintf("%x", sha256.Sum256([]byte(path)))), nil
}

func (s *Store) List(path string) ([]Version, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.directory(path)
	if err != nil {
		return nil, err
	}
	return list(dir)
}

func list(dir string) ([]Version, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var versions []Version
	for _, entry := range entries {
		parts := strings.Split(entry.Name(), "-")
		if !entry.Type().IsRegular() || len(parts) != 3 || !strings.HasSuffix(parts[2], ".gz") {
			continue
		}
		when, err := time.Parse(timestamp, parts[0])
		source := Source(parts[1])
		if err != nil || (source != Saved && source != Backup) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		versions = append(versions, Version{entry.Name(), when, source, info.Size()})
	}
	slices.Reverse(versions)
	return versions, nil
}

func (s *Store) Record(path, snapshot string, source Source, now time.Time, limit int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.directory(path)
	if err != nil {
		return err
	}
	if _, err := record(dir, snapshot, source, now, limit); err != nil {
		return err
	}
	return prune(dir, now, limit)
}

func record(dir, snapshot string, source Source, now time.Time, limit int64) (string, error) {
	in, err := os.Open(snapshot)
	if err != nil {
		return "", err
	}
	defer in.Close()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	out, err := os.CreateTemp(dir, ".snapshot-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(out.Name())
	defer out.Close()
	gz := gzip.NewWriter(out)
	_, err = io.Copy(gz, in)
	if err = errors.Join(err, gz.Close()); err != nil {
		return "", err
	}
	info, err := out.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() > limit {
		return "", errors.New("快照超过历史版本大小上限")
	}
	if err := out.Sync(); err != nil {
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	suffix := strings.TrimPrefix(filepath.Base(out.Name()), ".snapshot-")
	id := now.UTC().Format(timestamp) + "-" + string(source) + "-" + suffix + ".gz"
	return id, os.Rename(out.Name(), filepath.Join(dir, id))
}

func prune(dir string, now time.Time, limit int64) error {
	versions, err := list(dir)
	if err != nil {
		return err
	}
	var total int64
	haveBucket := make(map[string]bool)
	for _, v := range versions {
		local := v.Time.In(now.Location())
		var bucket string
		switch age := now.Sub(v.Time); {
		case age < 24*time.Hour:
		case age < 30*24*time.Hour:
			bucket = local.Format(time.DateOnly)
		default:
			year, week := local.ISOWeek()
			bucket = fmt.Sprintf("%d-W%02d", year, week)
		}
		if total+v.Size <= limit && (bucket == "" || !haveBucket[bucket]) {
			total += v.Size
			haveBucket[bucket] = true
			continue
		}
		if err := os.Remove(filepath.Join(dir, v.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s *Store) Extract(ctx context.Context, path, id, out string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.directory(path)
	if err != nil {
		return err
	}
	write, abort, err := prepareExtract(ctx, dir, id, out)
	if err != nil {
		return err
	}
	defer abort()
	return write()
}

func prepareExtract(ctx context.Context, dir, id, out string) (func() error, func(), error) {
	if id != filepath.Base(id) || !strings.HasSuffix(id, ".gz") {
		return nil, nil, errors.New("无效的历史版本")
	}
	in, err := os.Open(filepath.Join(dir, id))
	if err != nil {
		return nil, nil, err
	}
	defer in.Close()
	gz, err := gzip.NewReader(in)
	if err != nil {
		return nil, nil, err
	}
	defer gz.Close()
	return atomicfile.Prepare(ctx, out, func(w io.Writer) error {
		_, err := io.Copy(w, gz)
		return err
	})
}

func (s *Store) Restore(ctx context.Context, path, id, current string, expected os.FileInfo, now time.Time, limit int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.directory(path)
	if err != nil {
		return err
	}
	check := func() error {
		if expected == nil {
			return nil
		}
		stat, err := os.Stat(path)
		if err != nil || !os.SameFile(expected, stat) || expected.Size() != stat.Size() || !expected.ModTime().Equal(stat.ModTime()) {
			return ErrExternalChange
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	write, abort, err := prepareExtract(ctx, dir, id, path)
	if err != nil {
		return err
	}
	defer abort()
	if _, err := record(dir, current, Backup, now, limit); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	if err := write(); err != nil {
		return err
	}
	// The restore is already published, so a pruning error is never reported
	// as a failed restore. The next successful save retries pruning.
	_ = prune(dir, now, limit)
	return nil
}
