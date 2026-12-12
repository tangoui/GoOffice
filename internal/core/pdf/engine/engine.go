// Package engine opens and edits PDF documents using WebAssembly PDFium.
package engine

import (
	"context"
	"errors"
	"image"
	"image/color"
	"time"

	"github.com/tetratelabs/wazero"
)

var (
	ErrPassword = errors.New("pdf: password required or incorrect")
	ErrCorrupt  = errors.New("pdf: corrupt or incomplete document")
	ErrClosed   = errors.New("pdf: engine or document closed")
	ErrPage     = errors.New("pdf: page index out of range")
)

type Options struct {
	CompilationCache wazero.CompilationCache // Optional WASM compilation cache owned by the caller.
	Instances        int                     // Maximum simultaneous PDFium operations. Zero defaults to 2.
	Interpreter      bool                    // Minimize cold start time for interactive viewers.
}

// Engine may be used by multiple goroutines. Close releases all open documents.
type Engine interface {
	Open(ctx context.Context, path string, password string) (Doc, error)
	OpenBytes(ctx context.Context, data []byte, password string) (Doc, error)
	Close() error
}

// Doc must be used serially. Separate documents may be used concurrently.
// Page indices are zero-based. Coordinates are in points from the top left of
// the displayed page, including its crop and rotation.
type Doc interface {
	PageCount() int
	PageSize(i int) (w, h float64)
	PageRotation(i int) int
	Outline() []OutlineItem
	Metadata() Metadata
	Render(ctx context.Context, i int, scale float64, opt RenderOpt) (*image.RGBA, error)
	Text(ctx context.Context, i int) (PageText, error)
	Search(ctx context.Context, q string, opt SearchOpt) ([]Hit, error)
	Annotations(ctx context.Context, i int) ([]Annot, error)
	AddAnnot(ctx context.Context, i int, a Annot) (id string, err error)
	UpdateAnnot(ctx context.Context, i int, a Annot) error
	DeleteAnnot(ctx context.Context, i int, id string) error
	Save(ctx context.Context, path string) error
	Close() error
}

type OutlineItem struct {
	Title    string
	Page     int // -1 for entries without a local page destination.
	X, Y     float64
	Children []OutlineItem
}

type Metadata struct {
	Title, Author, Subject, Producer string
	Created, Modified                time.Time
}

type Point struct{ X, Y float64 }

// Rect uses ordered minimum and maximum corners.
type Rect struct{ Min, Max Point }

type RenderOpt struct {
	Annotations bool
	Background  color.NRGBA
	MaxPixels   int
	PixelSize   image.Point     // Optional exact raster size, subject to the pixel limit.
	PixelClip   image.Rectangle // Optional device-pixel region within PixelSize.
	SkipCache   bool            // Caller retains the raster in its own cache.
}

type PageText struct {
	Runes    []rune
	Boxes    []Rect
	rotation int
}

type SearchOpt struct{ MatchCase, WholeWord bool }

type Hit struct {
	Page, Start, End int
	Rects            []Rect
}

type Annot struct {
	ID, Type, Author, Contents string
	Color                      color.NRGBA
	Fill                       color.NRGBA
	Width, Opacity             float64
	FontSize                   float64
	Rect                       Rect
	Line                       [2]Point // zero uses the rectangle diagonal
	Ink                        [][]Point
	QuadRects                  []Rect
	URI                        string
	Destination                int // one-based, zero for no local destination
	Comment                    string
	ReplyTo                    string // Existing annotation ID when creating a reply.
	ReplyCount                 int    // Number of direct replies when reading the parent.
	Replies                    []AnnotReply
	Resolved                   bool
	Image                      []byte
	Modified                   time.Time
}

type AnnotReply struct {
	ID, Author, Text string
	Modified         time.Time
}
