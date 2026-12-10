package pptmedia

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/tangoui/tango/sys/screencap"
)

// CaptureSource supplies snapshots of a fixed-size screen. Frame must return
// promptly when its context is canceled. RecordScreen takes ownership.
type CaptureSource interface {
	Frame(context.Context) (image.Image, error)
	Close() error
}

type ScreenRecording struct {
	cancel context.CancelFunc
	done   chan struct{}
	result []byte
	err    error
	finish sync.Once
}

const ScreenFPS = 15

func (b Bundle) RecordScreen(ctx context.Context, source CaptureSource) (*ScreenRecording, error) {
	return b.RecordScreenFor(ctx, source, 60*time.Minute)
}

func (b Bundle) RecordScreenFor(ctx context.Context, source CaptureSource, limit time.Duration) (*ScreenRecording, error) {
	if source == nil {
		return nil, errors.New("missing screen capture source")
	}
	if err := requireComponent(b.FFmpeg, "FFmpeg"); err != nil {
		_ = source.Close()
		return nil, err
	}
	theFirst, err := source.Frame(ctx)
	if err != nil && !errors.Is(err, screencap.ErrDisplayChanged) || theFirst == nil || theFirst.Bounds().Empty() {
		_ = source.Close()
		if err == nil {
			err = errors.New("empty screen capture")
		}
		return nil, err
	}
	firstErr := err
	dim := theFirst.Bounds().Size()
	if dim.X > 16384 || dim.Y > 16384 || int64(dim.X)*int64(dim.Y) > 64<<20 {
		_ = source.Close()
		return nil, errors.New("screen capture dimensions are too large")
	}
	dir, err := os.MkdirTemp("", "onepage-office-screen-")
	if err != nil {
		_ = source.Close()
		return nil, err
	}
	path := filepath.Join(dir, "recording.mp4")
	even := image.Pt((dim.X+1)&^1, (dim.Y+1)&^1)
	cmd := exec.CommandContext(ctx, b.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-f", "rawvideo", "-pixel_format", "rgba", "-video_size", strconv.Itoa(even.X)+"x"+strconv.Itoa(even.Y),
		"-framerate", strconv.Itoa(ScreenFPS), "-i", "pipe:0",
		"-an", "-c:v", "mpeg4", "-q:v", "5", "-pix_fmt", "yuv420p", "-fs", "240M", path)
	configureScreenEncoder(cmd)
	var log bytes.Buffer
	cmd.Stderr = &log
	input, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		_ = source.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	recordCtx, stop := context.WithTimeout(ctx, limit)
	recording := &ScreenRecording{cancel: stop, done: make(chan struct{})}
	go func() {
		defer close(recording.done)
		defer stop()
		defer source.Close()
		defer os.RemoveAll(dir)
		recording.err = streamFrames(recordCtx, input, source, theFirst, firstErr, even)
		_ = input.Close()
		if err := cmd.Wait(); err != nil {
			recording.err = ffmpegError(ctx, err, log.Bytes())
		}
		if recording.err == nil || errors.Is(recording.err, screencap.ErrDisplayChanged) {
			data, err := os.ReadFile(path)
			if err != nil {
				recording.err = err
			} else {
				recording.result = data
			}
		}
	}()
	return recording, nil
}

func streamFrames(ctx context.Context, input io.Writer, source CaptureSource, first image.Image, firstErr error, size image.Point) error {
	bounds := first.Bounds()
	buffer := image.NewRGBA(image.Rectangle{Max: size})
	write := func(frame image.Image) error {
		if frame == nil || frame.Bounds().Size() != bounds.Size() {
			return screencap.ErrDisplayChanged
		}
		draw.Draw(buffer, image.Rectangle{Max: bounds.Size()}, frame, frame.Bounds().Min, draw.Src)
		_, err := input.Write(buffer.Pix)
		return err
	}
	if err := write(first); err != nil {
		return err
	}
	if firstErr != nil {
		return firstErr
	}
	tick := time.NewTicker(time.Second / ScreenFPS)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			frame, err := source.Frame(ctx)
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := write(frame); err != nil {
				return err
			}
		}
	}
}

func (r *ScreenRecording) Done() <-chan struct{} { return r.done }

func (r *ScreenRecording) Finish() ([]byte, error) {
	r.finish.Do(r.cancel)
	<-r.done
	return r.result, r.err
}
