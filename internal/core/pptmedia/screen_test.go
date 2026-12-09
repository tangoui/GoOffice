package pptmedia

import (
	"context"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/pptx"
)

type testScreen struct {
	closed bool
	mu     sync.Mutex
}

func (s *testScreen) Frame(context.Context) (image.Image, error) {
	bitmap := image.NewRGBA(image.Rect(0, 0, 17, 17))
	bitmap.SetRGBA(2, 2, color.RGBA{R: 255, A: 255})
	return bitmap, nil
}
func (s *testScreen) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	return nil
}

func TestScreenRecordInsertsVideo(t *testing.T) {
	ffmpeg := os.Getenv("GOOFFICE_TEST_FFMPEG")
	if ffmpeg == "" {
		var err error
		ffmpeg, err = exec.LookPath("ffmpeg")
		if err != nil {
			t.Skip("FFmpeg is required")
		}
	}
	source := &testScreen{}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rec, err := (Bundle{FFmpeg: ffmpeg}).RecordScreen(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	video, err := rec.Finish()
	if err != nil {
		t.Fatal(err)
	}
	p := pptx.New()
	_, err = p.Slides[0].AddMedia(pptx.VideoMedia, "capture.mp4", video, nil, dml.Xfrm{ExtCX: 100, ExtCY: 100})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "capture.pptx")
	if err := p.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	out, err := pptx.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Slides[0].Media()) != 1 || !source.closed {
		t.Fatal("recorded video did not round trip or the capture remained open")
	}
}
