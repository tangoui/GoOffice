// Package formatio provides bounded archive access and atomic file replacement
// for document format adapters.
package formatio

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	MaxPart  = 64 << 20
	maxTotal = 256 << 20
)

type Archive struct {
	files map[string]*zip.File
}

func OpenArchive(r io.ReaderAt, size int64) (*Archive, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	a := &Archive{files: make(map[string]*zip.File)}
	var total uint64
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !ValidMember(f.Name) {
			return nil, fmt.Errorf("无效的归档路径 %q", f.Name)
		}
		if a.files[f.Name] != nil {
			return nil, fmt.Errorf("重复的归档路径 %q", f.Name)
		}
		if f.UncompressedSize64 > maxTotal || total > maxTotal-f.UncompressedSize64 {
			return nil, fmt.Errorf("归档解压后超过大小限制")
		}
		total += f.UncompressedSize64
		a.files[f.Name] = f
	}
	return a, nil
}

func ValidMember(name string) bool {
	return name != "." && name != ".." && name != "" && !strings.HasPrefix(name, "../") &&
		!strings.ContainsAny(name, "\\:\x00") && !path.IsAbs(name) && path.Clean(name) == name
}

func (a *Archive) Has(name string) bool { return a.files[name] != nil }

func (a *Archive) Read(name string) ([]byte, error) {
	f := a.files[name]
	if f == nil {
		return nil, fmt.Errorf("缺少归档部件 %q", name)
	}
	if f.UncompressedSize64 > MaxPart {
		return nil, fmt.Errorf("归档部件 %q 超过大小限制", name)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, MaxPart+1))
	if len(data) > MaxPart {
		return nil, fmt.Errorf("归档部件 %q 超过大小限制", name)
	}
	return data, err
}

func ReadFile(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxPart+1))
	if len(data) > MaxPart {
		return nil, fmt.Errorf("文件超过大小限制")
	}
	return data, err
}

func ReadArchive(name string, read func(io.ReaderAt, int64) error) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("文件不是普通文档")
	}
	return read(f, st.Size())
}

func Write(ctx context.Context, name string, write func(io.Writer) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".onepage-office-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if st, err := os.Stat(name); err == nil {
		if err := f.Chmod(st.Mode().Perm()); err != nil {
			return err
		}
	}
	if err := write(f); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
