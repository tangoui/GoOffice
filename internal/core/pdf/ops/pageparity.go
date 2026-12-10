package ops

import (
	"context"
	"io"
	"os"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"onepage-office/internal/core/pdf/atomicfile"
)

// ResizePages fits selected pages to the given dimensions, in PDF points.
func ResizePages(ctx context.Context, in, out string, pages []int, width, height float64) error {
	resize := &model.Resize{PageDim: &types.Dim{Width: width, Height: height}, UserDim: true, EnforceOrient: true}
	return selected(ctx, in, out, pages, false, func(r io.ReadSeeker, w io.Writer, selection []string) error {
		return api.Resize(ctx, r, w, selection, resize, pageConfigWithPassword(ctx))
	})
}

// ReplaceBookmarks copies a bookmark tree from a PDF and replaces the
// destination tree. Page numbers are relative to the destination.
func ReplaceBookmarks(ctx context.Context, source, in, out string) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	bookmarks, err := api.Bookmarks(ctx, f, pageConfig())
	if err != nil {
		return err
	}
	return WriteBookmarks(ctx, in, out, bookmarks)
}

func ReadBookmarks(ctx context.Context, path string) ([]pdfcpu.Bookmark, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return api.Bookmarks(ctx, f, pageConfigWithPassword(ctx))
}

func WriteBookmarks(ctx context.Context, in, out string, bookmarks []pdfcpu.Bookmark) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	conf := pageConfigWithPassword(ctx)
	return atomicfile.Write(ctx, out, func(w io.Writer) error {
		if len(bookmarks) == 0 {
			return api.RemoveBookmarks(ctx, f, w, conf)
		}
		return api.AddBookmarks(ctx, f, w, bookmarks, true, conf)
	})
}
