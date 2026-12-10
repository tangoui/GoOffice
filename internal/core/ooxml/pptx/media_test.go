package pptx

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"onepage-office/internal/core/ooxml/dml"
)

func TestMediaRoundTrip(t *testing.T) {
	ctx := context.Background()
	p := New()
	s := p.Slides[0]
	videoData := []byte("video package payload")
	audioData := []byte("audio package payload")
	video, err := s.AddMedia(VideoMedia, "演示.mp4", videoData, nil, dml.Xfrm{OffX: 100, ExtCX: 800, ExtCY: 450})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMedia(AudioMedia, "声音.wav", audioData, nil, dml.Xfrm{ExtCX: 50, ExtCY: 50}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetNarration("旁白.wav", audioData); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTransitionSound("切换.wav", audioData); err != nil {
		t.Fatal(err)
	}
	s.SetAdvanceTime(1450 * time.Millisecond)
	p.DuplicateSlide(0)
	name := filepath.Join(t.TempDir(), "media.pptx")
	if err := p.Save(ctx, name); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.Slides) != 2 {
		t.Fatalf("slides = %d", len(reopened.Slides))
	}
	for _, page := range reopened.Slides {
		media := page.Media()
		if len(media) != 3 || media[0].Kind != VideoMedia || media[0].Picture.ID != video.ID || media[1].Kind != AudioMedia || media[2].Kind != NarrationMedia {
			t.Fatalf("media = %+v", media)
		}
		if !bytes.Equal(media[0].Asset.Data(), videoData) || !bytes.Equal(media[2].Asset.Data(), audioData) {
			t.Fatal("media parts changed")
		}
		if sound := page.TransitionAudio(); sound.Name != "切换.wav" || !bytes.Equal(sound.Data(), audioData) {
			t.Fatalf("sound = %+v", sound)
		}
		if duration, ok := page.AdvanceTime(); !ok || duration != 1450*time.Millisecond {
			t.Fatalf("advance = %s (%t)", duration, ok)
		}
	}
	page := reopened.Slides[0]
	if err := page.SetNarration("新旁白.wav", []byte("new narration")); err != nil {
		t.Fatal(err)
	}
	if err := page.SetTransitionSound("", nil); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Save(ctx, name); err != nil {
		t.Fatal(err)
	}
	updated, err := Open(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	page = updated.Slides[0]
	if media := page.Media(); len(media) != 3 || string(media[2].Asset.Data()) != "new narration" {
		t.Fatalf("narration replacement = %+v", media)
	}
	if sound := page.TransitionAudio(); len(sound.Data()) != 0 {
		t.Fatal("removed transition sound reopened")
	}
}

func TestCopyTransitionKeepsDestinationTiming(t *testing.T) {
	p := New()
	from := p.Slides[0]
	to := p.AddSlide(nil, 1)
	from.SetAdvanceTime(2 * time.Second)
	to.SetAdvanceTime(5 * time.Second)
	if err := from.SetTransitionSound("切换.wav", []byte("slide sound")); err != nil {
		t.Fatal(err)
	}
	from.Transition.Kind = "fade"
	if err := to.CopyTransitionEffect(from); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "copy.pptx")
	if err := p.Save(ctx, file); err != nil {
		t.Fatal(err)
	}
	out, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	second := out.Slides[1]
	if duration, _ := second.AdvanceTime(); duration != 5*time.Second || second.Transition.Kind != "fade" || string(second.TransitionAudio().Data()) != "slide sound" {
		t.Fatalf("transition = %+v, duration = %s", second.Transition, duration)
	}
}
