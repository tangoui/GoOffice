package shell

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/pptmedia"
)

func TestPPTMediaExportsReopenedRehearsalAndNarration(t *testing.T) {
	ffmpeg := os.Getenv("ONEPAGE_TEST_FFMPEG")
	if ffmpeg == "" {
		t.Skip("set ONEPAGE_TEST_FFMPEG to the absolute test FFmpeg path")
	}
	ctx := t.Context()
	dir := t.TempDir()
	narration := filepath.Join(dir, "voice.wav")
	if out, err := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-f", "lavfi", "-i",
		"sine=frequency=550:duration=0.35", "-c:a", "pcm_s16le", narration).CombinedOutput(); err != nil {
		t.Fatalf("create audio: %v: %s", err, out)
	}
	sound, err := os.ReadFile(narration)
	if err != nil {
		t.Fatal(err)
	}
	deck := pptx.New()
	deck.Slides[0].SetAdvanceTime(500 * time.Millisecond)
	if err := deck.Slides[0].SetNarration("旁白.wav", sound); err != nil {
		t.Fatal(err)
	}
	hidden := deck.AddSlide(nil, 1)
	hidden.Hidden = true
	hidden.Touch()
	path := filepath.Join(dir, "deck.pptx")
	if err := deck.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "export.mp4")
	var rendered int
	if err := exportPPTSnapshot(ctx, pptmedia.Bundle{FFmpeg: ffmpeg}, path, output, dir, func(done int) { rendered = done }); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-i", output,
		"-af", "volumedetect", "-f", "null", "-").CombinedOutput()
	if err != nil || rendered != 1 || !bytes.Contains(out, []byte("Duration: 00:00:00.5")) ||
		!bytes.Contains(out, []byte("Video: mpeg4")) ||
		!bytes.Contains(out, []byte("Audio: aac")) ||
		!bytes.Contains(out, []byte("max_volume:")) || bytes.Contains(out, []byte("max_volume: -91.0 dB")) {
		t.Fatalf("exported %d pages: %v\n%s", rendered, err, out)
	}
}
