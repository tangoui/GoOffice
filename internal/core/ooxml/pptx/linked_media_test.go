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
