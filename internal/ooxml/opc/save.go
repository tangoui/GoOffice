package opc

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Save writes the package to w and leaves w open.
func (p *Package) Save(w io.Writer) error { return p.SaveContext(context.Background(), w) }

// SaveContext is Save with cancellation between writes.
func (p *Package) SaveContext(ctx context.Context, w io.Writer) error {
	z := zip.NewWriter(w)
	for _, name := range p.order {
		if err := ctx.Err(); err != nil {
			return err
		}
		data := p.entries[name].data
		switch {
		case name == contentTypes:
			data = p.types.data()
		default:
			if source, ok := relSource(name); ok {
				data = p.rels[source].metadata.data()
			}
		}
		out, err := z.Create(name)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		const chunk = 64 * 1024
		for len(data) > 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			n := min(chunk, len(data))
			if _, err := out.Write(data[:n]); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			data = data[n:]
		}
	}
	return z.Close()
}

// SaveFile writes to a sibling temporary file and replaces path on success.
func SaveFile(path string, p *Package) error {
	return SaveFileContext(context.Background(), path, p)
}

// SaveFileContext is SaveFile with cancellation until the final replacement.
func SaveFileContext(ctx context.Context, path string, p *Package) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if info, err := os.Stat(path); err == nil {
		if err := tmp.Chmod(info.Mode().Perm()); err != nil {
			return err
		}
	}
	if err := p.SaveContext(ctx, tmp); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
