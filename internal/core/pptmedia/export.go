package pptmedia

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type VideoTrack struct {
	Path string
	Rect image.Rectangle
	Loop bool
}

type VideoSlide struct {
	Duration time.Duration
	Tracks   []VideoTrack
}

type RenderFrame func(context.Context, int, time.Duration) (image.Image, error)

const mediaInputFormats = "aac,aiff,asf,avi,flac,matroska,webm,mov,mp3,mpeg,mpegts,ogg,wav"

func mediaInput(path string) []string {
	return []string{"-protocol_whitelist", "file,pipe", "-format_whitelist", mediaInputFormats, "-i", path}
}

func (b Bundle) Export(ctx context.Context, target string, width, height, fps int, pages []VideoSlide, render RenderFrame, progress func(int)) error {
	if err := requireComponent(b.FFmpeg, "视频编码组件"); err != nil {
		return err
	}
	if target == "" || width < 2 || height < 2 || width%2 != 0 || height%2 != 0 || fps < 1 || fps > 120 || len(pages) == 0 || render == nil {
		return errors.New("没有可导出的幻灯片或视频尺寸无效")
	}
	dir, err := os.MkdirTemp("", "onepage-office-video-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var list strings.Builder
	for i, slide := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		part := fmt.Sprintf("%06d.mp4", i)
		if err := b.exportSlide(ctx, filepath.Join(dir, part), width, height, fps, i, slide, render); err != nil {
			return fmt.Errorf("导出第 %d 张幻灯片：%w", i+1, err)
		}
		fmt.Fprintf(&list, "file %s\n", part)
		if progress != nil {
			progress(i + 1)
		}
	}
	catalogue := filepath.Join(dir, "segments.txt")
	if err := os.WriteFile(catalogue, []byte(list.String()), 0600); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".onepage-office-video-*.mp4")
	if err != nil {
		return err
	}
	pending := tmp.Name()
	tmp.Close()
	defer os.Remove(pending)
	cmd := exec.CommandContext(ctx, b.FFmpeg, "-hide_banner", "-v", "error", "-nostdin", "-y",
		"-f", "concat", "-safe", "1", "-i", catalogue, "-c", "copy", "-movflags", "+faststart", pending)
	if out, err := cmd.CombinedOutput(); err != nil {
		return ffmpegError(ctx, err, out)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(pending, target)
}

func (b Bundle) exportSlide(ctx context.Context, target string, width, height, fps, index int, slide VideoSlide, render RenderFrame) error {
	count := max(1, int((slide.Duration*time.Duration(fps)+time.Second-1)/time.Second))
	length := strconv.FormatFloat(float64(count)/float64(fps), 'f', 8, 64)
	args := []string{"-hide_banner", "-v", "error", "-nostdin", "-y", "-filter_complex_threads", "1",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", width, height), "-r", strconv.Itoa(fps), "-i", "pipe:0"}
	filter := []string{"[0:v]format=yuv420p[v0]"}
	v := "v0"
	var audios []string
	for i, track := range slide.Tracks {
		input := i + 1
		if track.Loop {
			args = append(args, "-stream_loop", "-1")
		}
		args = append(args, mediaInput(track.Path)...)
		if !track.Rect.Empty() {
			next := fmt.Sprintf("v%d", input)
			filter = append(filter, fmt.Sprintf("[%d:v:0]scale=%d:%d:force_original_aspect_ratio=decrease,setsar=1[m%d]",
				input, track.Rect.Dx(), track.Rect.Dy(), input))
			filter = append(filter, fmt.Sprintf("[%s][m%d]overlay=x=%d+(%d-w)/2:y=%d+(%d-h)/2:eof_action=pass[%s]",
				v, input, track.Rect.Min.X, track.Rect.Dx(), track.Rect.Min.Y, track.Rect.Dy(), next))
			v = next
		}
		if track.Rect.Empty() || b.hasAudio(ctx, track.Path) {
			name := fmt.Sprintf("[a%d]", input)
			filter = append(filter, fmt.Sprintf("[%d:a:0]aresample=48000,apad%s", input, name))
			audios = append(audios, name)
		}
	}
	if len(audios) == 0 {
		filter = append(filter, "anullsrc=r=48000:cl=stereo[a]")
	} else {
		filter = append(filter, strings.Join(audios, "")+fmt.Sprintf("amix=inputs=%d:normalize=0[a]", len(audios)))
	}
	args = append(args, "-filter_complex", strings.Join(filter, ";"), "-map", "["+v+"]", "-map", "[a]", "-t", length,
		"-c:v", "mpeg4", "-q:v", "4", "-pix_fmt", "yuv420p", "-c:a", "aac", "-ac", "2", "-ar", "48000", target)
	cmd := exec.CommandContext(ctx, b.FFmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	frame := image.NewRGBA(image.Rect(0, 0, width, height))
	writeErr := writeFrames(ctx, in, frame, render, index, fps, count)
	in.Close()
	if writeErr != nil && !errors.Is(writeErr, os.ErrClosed) {
		_ = cmd.Process.Kill()
	}
	if err := cmd.Wait(); err != nil && (stderr.Len() > 0 || writeErr == nil || ctx.Err() != nil) {
		return ffmpegError(ctx, err, stderr.Bytes())
	}
	return writeErr
}

func writeFrames(ctx context.Context, in io.Writer, frame *image.RGBA, render RenderFrame, index, fps, count int) error {
	for i := range count {
		if err := ctx.Err(); err != nil {
			return err
		}
		img, err := render(ctx, index, time.Duration(i)*time.Second/time.Duration(fps))
		if err != nil {
			return err
		}
		if img.Bounds().Size() != frame.Bounds().Size() {
			return errors.New("幻灯片帧尺寸不匹配")
		}
		draw.Draw(frame, frame.Bounds(), img, img.Bounds().Min, draw.Src)
		if _, err := in.Write(frame.Pix); err != nil {
			return err
		}
	}
	return nil
}

func (b Bundle) hasAudio(ctx context.Context, path string) bool {
	args := append([]string{"-v", "error", "-nostdin"}, mediaInput(path)...)
	args = append(args, "-map", "0:a:0", "-frames:a", "1", "-f", "null", "-")
	return exec.CommandContext(ctx, b.FFmpeg, args...).Run() == nil
}

func ffmpegError(ctx context.Context, err error, log []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	message := strings.TrimSpace(string(log))
	if message != "" {
		return fmt.Errorf("%w: %s", err, message)
	}
	return err
}
