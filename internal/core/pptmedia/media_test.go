package pptmedia

import (
	"context"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBundleLayout(t *testing.T) {
	base := t.TempDir()
	for _, test := range []struct{ platform, executable, ffmpeg, mpv string }{
		{"darwin", "App.app/Contents/MacOS/onepage-office", "App.app/Contents/Helpers/ffmpeg", "App.app/Contents/Frameworks/libmpv.2.dylib"},
		{"windows", "GoOffice/onepage-office.exe", "GoOffice/ffmpeg.exe", "GoOffice/libmpv-2.dll"},
		{"linux", "bin/onepage-office", "bin/ffmpeg", "bin/libmpv.so.2"},
	} {
		bundle := bundleAt(test.platform, filepath.Join(base, test.executable))
		if bundle.FFmpeg != filepath.Join(base, test.ffmpeg) || bundle.LibMPV != filepath.Join(base, test.mpv) {
			t.Errorf("%s: %+v", test.platform, bundle)
		}
	}
}

func TestExportMP4WithEmbeddedSoundAndVideo(t *testing.T) {
	ffmpeg := os.Getenv("ONEPAGE_TEST_FFMPEG")
	if ffmpeg == "" {
		t.Skip("set ONEPAGE_TEST_FFMPEG to the absolute test FFmpeg path")
	}
	ctx := t.Context()
	dir := t.TempDir()
	video, audio := filepath.Join(dir, "sample.mp4"), filepath.Join(dir, "sample.wav")
	for _, args := range [][]string{
		{"-f", "lavfi", "-i", "color=c=red:s=32x24:r=10", "-t", "0.4", "-c:v", "mpeg4", video},
		{"-f", "lavfi", "-i", "sine=frequency=620:duration=0.45", "-c:a", "pcm_s16le", audio},
	} {
		if out, err := exec.CommandContext(ctx, ffmpeg, append([]string{"-v", "error"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	path := filepath.Join(dir, "show.mp4")
	got := []time.Duration{}
	render := func(_ context.Context, index int, at time.Duration) (image.Image, error) {
		got = append(got, at)
		frame := image.NewRGBA(image.Rect(0, 0, 80, 60))
		for y := range 60 {
			for x := range 80 {
				frame.SetRGBA(x, y, color.RGBA{B: byte(150 + index*25), A: 255})
			}
		}
		return frame, nil
	}
	pages := []VideoSlide{
		{Duration: 600 * time.Millisecond, Tracks: []VideoTrack{{Path: video, Rect: image.Rect(0, 0, 40, 30)}, {Path: audio}}},
		{Duration: 400 * time.Millisecond},
	}
	if err := (Bundle{FFmpeg: ffmpeg}).Export(ctx, path, 80, 60, 10, pages, render, nil); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(ctx, ffmpeg, "-i", path, "-f", "null", "-").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Duration: 00:00:01.0") ||
		!strings.Contains(string(out), "Video: mpeg4") || !strings.Contains(string(out), "Audio: aac") || len(got) != 10 {
		t.Fatalf("frames=%v, err=%v, output=%s", got, err, out)
	}
	signal, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-i", path, "-vn", "-af", "volumedetect", "-f", "null", "-").CombinedOutput()
	if err != nil || strings.Contains(string(signal), "max_volume: -91.0 dB") || !strings.Contains(string(signal), "max_volume:") {
		t.Fatalf("exported audio is silent: %v: %s", err, signal)
	}
}
