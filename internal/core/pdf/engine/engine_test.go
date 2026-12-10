package engine_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"onepage-office/internal/core/pdf/engine"
)

var testEngine engine.Engine

func TestMain(m *testing.M) {
	start := time.Now()
	var err error
	testEngine, err = engine.New(engine.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("First engine.New: %v\n", time.Since(start))
	code := m.Run()
	if err := testEngine.Close(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}

func fixture(name string) string {
	return filepath.Join("..", "testdata", name+".pdf")
}

func open(t testing.TB, name string) engine.Doc {
	t.Helper()
	doc, err := testEngine.Open(context.Background(), fixture(name), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := doc.Close(); err != nil {
			t.Error(err)
		}
	})
	return doc
}

func TestOpenSimple(t *testing.T) {
	doc := open(t, "simple")
	if got := doc.PageCount(); got != 3 {
		t.Fatalf("page count = %d", got)
	}
	w, h := doc.PageSize(0)
	if math.Abs(w-595) > 1 || math.Abs(h-842) > 1 {
		t.Errorf("page size = %v × %v", w, h)
	}
	m := doc.Metadata()
	if m.Title != "GoOffice PDF fixture" || m.Author != "GoOffice" || m.Created.Year() != 2026 {
		t.Errorf("metadata = %+v", m)
	}
}

func TestOpenEncrypted(t *testing.T) {
	data, err := os.ReadFile(fixture("encrypted"))
	if err != nil {
		t.Fatal(err)
	}
	for _, password := range []string{"", "1234", "x"} {
		t.Run(password, func(t *testing.T) {
			doc, err := testEngine.OpenBytes(context.Background(), data, password)
			if password != "1234" {
				if !errors.Is(err, engine.ErrPassword) {
					t.Errorf("OpenBytes = %v, want ErrPassword", err)
					if doc != nil {
						doc.Close()
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			if doc.PageCount() != 3 {
				t.Errorf("page count = %d", doc.PageCount())
			}
		})
	}
}

func TestOpenCorrupt(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		doc, err := testEngine.Open(ctx, fixture("corrupt"), "")
		if doc != nil {
			doc.Close()
		}
		result <- err
	}()
	select {
	case err := <-result:
		if !errors.Is(err, engine.ErrCorrupt) {
			t.Fatalf("Open = %v, want ErrCorrupt", err)
		}
	case <-ctx.Done():
		t.Fatal("Open took more than 5 seconds")
	}
}

func TestOutline(t *testing.T) {
	items := open(t, "outline").Outline()
	if len(items) != 1 || len(items[0].Children) != 1 {
		t.Fatalf("outline = %+v", items)
	}
	parent, child := items[0], items[0].Children[0]
	if parent.Title != "Chapter 1" || parent.Page != 0 || parent.Y != 82 ||
		child.Title != "Section 1.1" || child.Page != 1 || child.Y != 107 {
		t.Errorf("outline = %+v", items)
	}
}

func TestRotation(t *testing.T) {
	doc := open(t, "rotated")
	w, h := doc.PageSize(1)
	if doc.PageRotation(1) != 90 || w != 842 || h != 595 {
		t.Errorf("page 2: size %v × %v, rotation %v", w, h, doc.PageRotation(1))
	}
}

func TestParallelDocs(t *testing.T) {
	a, b := open(t, "simple"), open(t, "rotated")
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, doc := range []engine.Doc{a, b} {
		wg.Go(func() {
			<-start
			for range 3 {
				img, err := doc.Render(context.Background(), 0, 0.2, engine.RenderOpt{})
				if err != nil {
					t.Error(err)
					return
				}
				if img.Bounds().Empty() {
					t.Error("empty render")
				}
			}
		})
	}
	close(start)
	wg.Wait()
}

func TestOpenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := testEngine.Open(ctx, fixture("simple"), ""); !errors.Is(err, context.Canceled) {
		t.Errorf("Open = %v, want context.Canceled", err)
	}
}
