// Package atomicfile stages PDF output beside its destination.
package atomicfile

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Write is safe to call concurrently. Successful writes to the same path
// publish complete files, with the last rename determining the final contents.
func Write(ctx context.Context, path string, write func(io.Writer) error) error {
	publish, abort, err := Prepare(ctx, path, write)
	if err != nil {
		return err
	}
	defer abort()
	return publish()
}

// Prepare stages a complete file. Call abort to clean up, even after publish.
// The returned functions must be called serially.
func Prepare(ctx context.Context, path string, write func(io.Writer) error) (publish func() error, abort func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".onepage-office-pdf-*.tmp")
	if err != nil {
		return nil, nil, err
	}
	name := f.Name()
	abort = func() { os.Remove(name) }
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(name)
		}
	}()
	if st, err := os.Lstat(path); err == nil && st.Mode().IsRegular() {
		if err := f.Chmod(st.Mode().Perm()); err != nil {
			return nil, nil, err
		}
	}
	if err := write(f); err != nil {
		return nil, nil, err
	}
	if err := f.Sync(); err != nil {
		return nil, nil, err
	}
	if err := f.Close(); err != nil {
		return nil, nil, err
	}
	publish = func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.Rename(name, path); err != nil {
			return fmt.Errorf("publish PDF %s: %w", path, err)
		}
		return nil
	}
	return publish, abort, nil
}
