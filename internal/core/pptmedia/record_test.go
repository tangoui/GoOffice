package pptmedia

import (
	"bytes"
	"os"
	"testing"
	"time"
)

func TestRecordAudioProducesPlayableWAV(t *testing.T) {
	ffmpeg := os.Getenv("GOOFFICE_TEST_FFMPEG")
	if ffmpeg == "" {
		t.Skip("set GOOFFICE_TEST_FFMPEG to the absolute test FFmpeg path")
	}
	record, err := (Bundle{FFmpeg: ffmpeg}).startRecord([]string{"-re", "-f", "lavfi", "-i", "sine=440"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond)
	data, err := record.Finish()
	if err != nil || len(data) < 1024 || !bytes.HasPrefix(data, []byte("RIFF")) || string(data[8:12]) != "WAVE" {
		t.Fatalf("recorded %d bytes, error %v", len(data), err)
	}
}

func TestDefaultDirectShowDevice(t *testing.T) {
	log := []byte("[dshow @ 0001] \"Camera\" (video)\r\n[dshow @ 0001] \"麦克风 (USB)\" (audio)\r\n[dshow @ 0001]   Alternative name \"@device_cm_1\"\r\n")
	if device := directShowAudio(log); device != "麦克风 (USB)" {
		t.Fatalf("device = %q", device)
	}
}
