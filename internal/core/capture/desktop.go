package capture

import (
	"context"
	"image"
	"io"
	"sync"

	"github.com/tangoui/tango/sys/screencap"
)

// Bitmap takes ownership of the pixels by converting BGRA into Go image data.
func Bitmap(frame screencap.Frame) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, frame.Width, frame.Height))
	for y := range frame.Height {
		in := frame.BGRA[y*frame.Stride:][:frame.Width*4]
		out := img.Pix[y*img.Stride:][:frame.Width*4]
		for x := 0; x < len(in); x += 4 {
			out[x], out[x+1], out[x+2], out[x+3] = in[x+2], in[x+1], in[x], in[x+3]
		}
	}
	return img
}

// Stream adapts a native callback to the encoder's fixed-rate frame source.
// A quiet desktop reuses its latest image until the native source stops.
type Stream struct {
	mu     sync.Mutex
	latest image.Image
	err    error
	ready  chan struct{}
	done   chan struct{}
	stop   context.CancelFunc
}

func NewStream(ctx context.Context, run func(context.Context, func(screencap.Frame) error) error) *Stream {
	ctx, stop := context.WithCancel(ctx)
	s := &Stream{ready: make(chan struct{}), done: make(chan struct{}), stop: stop}
	go func() {
		err := run(ctx, func(frame screencap.Frame) error {
			img := Bitmap(frame)
			s.mu.Lock()
			if s.latest == nil {
				close(s.ready)
			}
			s.latest = img
			s.mu.Unlock()
			return nil
		})
		if err == nil {
			err = io.EOF
		}
		s.mu.Lock()
		s.err = err
		close(s.done)
		s.mu.Unlock()
	}()
	return s
}

func (s *Stream) Frame(ctx context.Context) (image.Image, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.ready:
	case <-s.done:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latest, s.err
}

func (s *Stream) Close() error {
	s.stop()
	<-s.done
	return nil
}
