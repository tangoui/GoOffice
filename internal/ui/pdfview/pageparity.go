package pdfview

import (
	"context"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
)

func (s *Session) ReversePages() error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		n := s.doc.PageCount()
		if n < 2 {
			return errUnchanged
		}
		order := make([]int, n)
		for i := range order {
			order[i] = n - i
		}
		return ops.Reorder(ctx, in, out, order)
	})
}

func (s *Session) AddPDFFormField(index int, bounds engine.Rect, field ops.FormField) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		if index < 0 || index >= s.doc.PageCount() {
			return engine.ErrPage
		}
		if s.doc.PageRotation(index) != 0 {
			return i18n.Error("pdf.parity.formRotatedPage")
		}
		w, h := s.doc.PageSize(index)
		if bounds.Min.X < 0 || bounds.Min.Y < 0 || bounds.Max.X > w || bounds.Max.Y > h ||
			bounds.Min.X >= bounds.Max.X || bounds.Min.Y >= bounds.Max.Y ||
			math.IsNaN(bounds.Min.X+bounds.Min.Y+bounds.Max.X+bounds.Max.Y) {
			return engine.ErrPage
		}
		field.Page = index + 1
		field.X, field.Y = bounds.Min.X, h-bounds.Max.Y
		field.Width, field.Height = bounds.Max.X-bounds.Min.X, bounds.Max.Y-bounds.Min.Y
		input, err := os.Open(in)
		if err != nil {
			return err
		}
		defer input.Close()
		return atomicfile.Write(ctx, out, func(w io.Writer) error {
			return ops.WriteForm(ctx, input, w, []ops.FormField{field})
		})
	})
}

func (s *Session) ResizePages(pages []int, width, height float64) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		return ops.ResizePages(ctx, in, out, pages, width, height)
	})
}

func (s *Session) ReplacePages(pages []int, path string) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		n := s.doc.PageCount()
		if err := validatePages(pages, n); err != nil {
			return err
		}
		source, err := s.eng.Open(ctx, path, "")
		if err != nil {
			return err
		}
		count := source.PageCount()
		if err := source.Close(); err != nil {
			return err
		}
		if count != len(pages) {
			return i18n.Error("pdf.parity.maximumPages")
		}
		merged := filepath.Join(filepath.Dir(out), "merged.pdf")
		defer os.Remove(merged)
		if err := ops.Merge(ctx, merged, in, path); err != nil {
			return err
		}
		removed := filepath.Join(filepath.Dir(out), "removed.pdf")
		defer os.Remove(removed)
		if err := ops.Delete(ctx, merged, removed, pages); err != nil {
			return err
		}
		order := make([]int, n)
		retained, inserted := 0, n-count
		for i := range order {
			if slices.Contains(pages, i+1) {
				inserted++
				order[i] = inserted
			} else {
				retained++
				order[i] = retained
			}
		}
		return ops.Reorder(ctx, removed, out, order)
	})
}

func (s *Session) SplitPage(page int, vertical bool) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		n := s.doc.PageCount()
		if page < 1 || page > n {
			return engine.ErrPage
		}
		part := filepath.Join(filepath.Dir(out), "part.pdf")
		defer os.Remove(part)
		if err := ops.Extract(ctx, in, part, []int{page}); err != nil {
			return err
		}
		doubled := filepath.Join(filepath.Dir(out), "doubled.pdf")
		defer os.Remove(doubled)
		if err := s.insertPDFs(ctx, in, doubled, n, page, []string{part}); err != nil {
			return err
		}
		doc, err := s.eng.Open(ctx, doubled, s.password)
		if err != nil {
			return err
		}
		w, h := doc.PageSize(page - 1)
		first := engine.Rect{Max: engine.Point{X: w, Y: h}}
		second := first
		if vertical {
			first.Max.X, second.Min.X = w/2, w/2
		} else {
			first.Max.Y, second.Min.Y = h/2, h/2
		}
		data, err := engine.CropPDFPages(ctx, doc, []int{page - 1}, first)
		_ = doc.Close()
		if err != nil {
			return err
		}
		doc, err = s.eng.OpenBytes(ctx, data, s.password)
		if err != nil {
			return err
		}
		defer doc.Close()
		data, err = engine.CropPDFPages(ctx, doc, []int{page}, second)
		if err != nil {
			return err
		}
		return atomicfile.Write(ctx, out, func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		})
	})
}

func (s *Session) ImportBookmarks(path string) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		return ops.ReplaceBookmarks(ctx, path, in, out)
	})
}

func (s *Session) EditBookmarks(edit func([]pdfcpu.Bookmark) ([]pdfcpu.Bookmark, error)) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		bookmarks, err := ops.ReadBookmarks(ctx, in)
		if err != nil {
			return err
		}
		bookmarks, err = edit(bookmarks)
		if err != nil {
			return err
		}
		return ops.WriteBookmarks(ctx, in, out, bookmarks)
	})
}
