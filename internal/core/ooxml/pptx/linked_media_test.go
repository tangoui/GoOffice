package pptx

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
)

func TestLinkedMediaRoundTrip(t *testing.T) {
	deck := New()
	slide := deck.Slides[0]
	recording := filepath.Join(t.TempDir(), "linked clip.mp4")
	pic, err := slide.AddLinkedMedia(VideoMedia, recording, dml.Xfrm{ExtCX: 1000000, ExtCY: 1000000})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "linked.pptx")
	if err := deck.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	media := reopened.Slides[0].Media()
	if len(media) != 1 || media[0].Picture.ID != pic.ID || media[0].Kind != VideoMedia || media[0].Asset.FileURL == "" || len(media[0].Asset.Data()) != 0 || media[0].Auto {
		t.Fatalf("reopened media = %+v", media)
	}
}

func TestBackgroundMusicRoundTrip(t *testing.T) {
	deck := New()
	if deck.AddSlide(deck.Layouts[1], 1) == nil {
		t.Fatal("add second slide")
	}
	data := []byte("embedded audio")
	if err := deck.SetBackgroundMusic("sound.mp3", data, false); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(t.TempDir(), "embedded-background.pptx")
	if err := deck.Save(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), first)
	if err != nil {
		t.Fatal(err)
	}
	asset, ok := reopened.BackgroundMusic()
	if !ok || string(asset.Data()) != string(data) {
		t.Fatalf("embedded soundtrack = %+v", asset)
	}
	if err := reopened.SetBackgroundMusic(filepath.Join(t.TempDir(), "link.wav"), nil, true); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(t.TempDir(), "linked-background.pptx")
	if err := reopened.Save(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	deck, err = Open(t.Context(), second)
	if err != nil {
		t.Fatal(err)
	}
	asset, ok = deck.BackgroundMusic()
	if !ok || asset.FileURL == "" || asset.Extension != ".wav" || len(deck.Slides[0].Media()) != 1 {
		t.Fatalf("linked soundtrack = %+v", asset)
	}
}
