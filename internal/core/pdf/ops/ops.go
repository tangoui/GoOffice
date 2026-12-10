// Package ops handles page-level PDF operations with pdfcpu.
//
// The functions are safe to call concurrently. Each output file is published
// with a same-directory rename. Concurrent writers to a path use last-writer
// semantics. Page numbers are one-based.
package ops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"onepage-office/internal/core/pdf/atomicfile"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

type passwordContextKey struct{}

// WithPassword supplies the open password for PDF operations in ctx.
func WithPassword(ctx context.Context, password string) context.Context {
	if password == "" {
		return ctx
	}
	return context.WithValue(ctx, passwordContextKey{}, password)
}

func pageConfig() *model.Configuration {
	cfg := model.NewStatelessConfiguration()
	cfg.Optimize = false
	cfg.OptimizeBeforeWriting = false
	cfg.OptimizeResourceDicts = false
	cfg.Offline = true
	return cfg
}

func pageConfigWithPassword(ctx context.Context) *model.Configuration {
	cfg := pageConfig()
	cfg.UserPW, _ = ctx.Value(passwordContextKey{}).(string)
	cfg.OwnerPW = cfg.UserPW
	return cfg
}

// Validate checks a PDF before it is staged for a batch operation.
func Validate(ctx context.Context, path string) error {
	return api.ValidateFile(ctx, path, pageConfigWithPassword(ctx), nil)
}

// Merge joins source documents in caller order.
func Merge(ctx context.Context, out string, in ...string) error {
	return MergeWithBookmarks(ctx, out, true, in...)
}

func MergeWithBookmarks(ctx context.Context, out string, preserve bool, in ...string) error {
	if len(in) == 0 {
		return errors.New("pdf: merge requires an input")
	}
	cfg := pageConfigWithPassword(ctx)
	if preserve {
		cfg.MergeBookmarkMode = model.MergeBookmarkModePreserve
	} else {
		cfg.CreateBookmarks = false
	}
	return atomicfile.Write(ctx, out, func(w io.Writer) error {
		return api.Merge(ctx, "", in, w, cfg, false)
	})
}

// Split writes one PDF for each inclusive page range. It stages all ranges
// before publishing. If publishing fails partway through, the returned paths
// identify the files already published.
func Split(ctx context.Context, in, outDir string, ranges [][2]int) ([]string, error) {
	if len(ranges) == 0 {
		return nil, nil
	}
	f, n, err := openCounted(ctx, in)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	base := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
	type output struct {
		path    string
		publish func() error
	}
	staged := make([]output, 0, len(ranges))
	seen := make(map[[2]int]bool)
	for _, r := range ranges {
		if r[0] < 1 || r[1] < r[0] || r[1] > n || seen[r] {
			return nil, fmt.Errorf("pdf: invalid or duplicate split range %v for %d pages", r, n)
		}
		seen[r] = true
		dest := filepath.Join(outDir, fmt.Sprintf("%s-pages-%d-%d.pdf", base, r[0], r[1]))
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		publish, abort, err := atomicfile.Prepare(ctx, dest, func(w io.Writer) error {
			return api.Collect(ctx, f, w, []string{fmt.Sprintf("%d-%d", r[0], r[1])}, pageConfigWithPassword(ctx))
		})
		if err != nil {
			return nil, err
		}
		defer abort()
		staged = append(staged, output{dest, publish})
	}
	paths := make([]string, 0, len(staged))
	for _, entry := range staged {
		if err := entry.publish(); err != nil {
			return paths, err
		}
		paths = append(paths, entry.path)
	}
	return paths, nil
}

// Rotate adds the specified clockwise rotation to the selected pages.
func Rotate(ctx context.Context, in, out string, pages []int, deg int) error {
	if deg != 0 && deg != 90 && deg != 180 && deg != 270 {
		return fmt.Errorf("pdf: unsupported rotation %d", deg)
	}
	return selected(ctx, in, out, pages, false, func(r io.ReadSeeker, w io.Writer, selection []string) error {
		return api.Rotate(ctx, r, w, deg, selection, pageConfigWithPassword(ctx))
	})
}

// Delete removes the selected pages.
func Delete(ctx context.Context, in, out string, pages []int) error {
	return selected(ctx, in, out, pages, false, func(r io.ReadSeeker, w io.Writer, selection []string) error {
		return api.RemovePages(ctx, r, w, selection, pageConfigWithPassword(ctx))
	})
}

// Extract writes the requested pages in caller order.
func Extract(ctx context.Context, in, out string, pages []int) error {
	return selected(ctx, in, out, pages, false, func(r io.ReadSeeker, w io.Writer, selection []string) error {
		return api.Collect(ctx, r, w, selection, pageConfigWithPassword(ctx))
	})
}

// Reorder writes a permutation of all pages.
func Reorder(ctx context.Context, in, out string, order []int) error {
	return selected(ctx, in, out, order, true, func(r io.ReadSeeker, w io.Writer, _ []string) error {
		doc, err := api.ReadContext(ctx, r, pageConfigWithPassword(ctx))
		if err != nil {
			return err
		}
		doc.PageCount = len(order)
		rootRef, err := doc.Pages()
		if err != nil {
			return err
		}
		root, err := doc.DereferenceDict(*rootRef)
		if err != nil {
			return err
		}
		kids := make(types.Array, 0, len(order))
		for _, page := range order {
			dict, ref, attrs, err := doc.PageDict(ctx, page, false)
			if err != nil {
				return err
			}
			if dict["Parent"] != *rootRef {
				// A page moved to the root must keep the effective attributes
				// inherited from its former parent.
				if dict["MediaBox"] == nil && attrs.MediaBox != nil {
					dict["MediaBox"] = attrs.MediaBox.Array()
				}
				if dict["CropBox"] == nil && attrs.CropBox != nil {
					dict["CropBox"] = attrs.CropBox.Array()
				}
				if dict["Resources"] == nil && attrs.Resources != nil {
					dict["Resources"] = attrs.Resources
				}
				if dict["Rotate"] == nil {
					dict["Rotate"] = types.Integer(attrs.Rotate)
				}
				dict["Parent"] = *rootRef
				doc.Write.ObjNrs = append(doc.Write.ObjNrs, ref.ObjectNumber.Value())
			}
			kids = append(kids, *ref)
		}
		root["Kids"] = kids
		doc.Write.ObjNrs = append(doc.Write.ObjNrs, rootRef.ObjectNumber.Value())
		if _, err := r.Seek(0, io.SeekStart); err != nil {
			return err
		}
		offset, err := io.Copy(w, checkedReader{ctx, r})
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
		doc.Write.Increment, doc.Write.Offset = true, offset+1
		return api.WriteIncrement(ctx, doc, w)
	})
}

// InsertBlank inserts one page after the given page. Zero inserts at the front.
func InsertBlank(ctx context.Context, in, out string, after int, w, h float64) error {
	if w <= 0 || h <= 0 || math.IsNaN(w) || math.IsNaN(h) || math.IsInf(w, 0) || math.IsInf(h, 0) {
		return errors.New("pdf: blank page dimensions must be positive and finite")
	}
	before := after == 0
	return selected(ctx, in, out, []int{max(1, after)}, false, func(r io.ReadSeeker, dest io.Writer, selection []string) error {
		if after < 0 {
			return fmt.Errorf("pdf: invalid insertion page %d", after)
		}
		config := &pdfcpu.PageConfiguration{PageDim: &types.Dim{Width: w, Height: h}, UserDim: true, InpUnit: types.POINTS}
		return api.InsertPages(ctx, r, dest, selection, before, config, pageConfigWithPassword(ctx))
	})
}

func openCounted(ctx context.Context, path string) (*os.File, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	n, err := api.PageCount(ctx, f, pageConfigWithPassword(ctx))
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, n, nil
}

func selected(ctx context.Context, in, out string, pages []int, all bool, transform func(io.ReadSeeker, io.Writer, []string) error) error {
	f, n, err := openCounted(ctx, in)
	if err != nil {
		return err
	}
	defer f.Close()
	if len(pages) == 0 {
		return errors.New("pdf: no pages selected")
	}
	if all && len(pages) != n {
		return fmt.Errorf("pdf: page order requires %d distinct pages", n)
	}
	nums := make([]string, 0, len(pages))
	seen := make(map[int]bool, len(pages))
	for _, page := range pages {
		if page < 1 || page > n || seen[page] {
			return fmt.Errorf("pdf: invalid or duplicate page %d for %d pages", page, n)
		}
		seen[page] = true
		nums = append(nums, strconv.Itoa(page))
	}
	return atomicfile.Write(ctx, out, func(w io.Writer) error {
		if err := transform(f, w, nums); err != nil {
			return err
		}
		// Windows requires the input handle to be closed before replacement.
		return f.Close()
	})
}

// Compress optimizes the PDF without rasterizing pages. If the optimized file
// grows, it publishes the original bytes instead.
func Compress(ctx context.Context, in, out string) (before, after int64, err error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	f, err := os.Open(in)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	before = st.Size()
	err = atomicfile.Write(ctx, out, func(w io.Writer) error {
		dest := w.(*os.File)
		cfg := pageConfigWithPassword(ctx)
		cfg.Optimize = true
		if err := api.Optimize(ctx, f, dest, cfg, nil); err != nil {
			return err
		}
		optimized, err := dest.Stat()
		if err != nil {
			return err
		}
		after = optimized.Size()
		if after <= before {
			return f.Close()
		}
		if err := dest.Truncate(0); err != nil {
			return err
		}
		if _, err := dest.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		after, err = io.Copy(dest, checkedReader{ctx, f})
		if err != nil {
			return err
		}
		return f.Close()
	})
	if err != nil {
		return before, 0, err
	}
	return before, after, nil
}

type checkedReader struct {
	ctx context.Context
	io.Reader
}

func (r checkedReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

func Unlock(ctx context.Context, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return atomicfile.Write(ctx, to, func(w io.Writer) error {
		return api.Decrypt(ctx, in, w, pageConfigWithPassword(ctx))
	})
}
