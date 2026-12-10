package pptmedia

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Recording struct {
	cmd  *exec.Cmd
	done chan error
	in   io.WriteCloser
	dir  string
	log  bytes.Buffer
}

func (b Bundle) Record(ctx context.Context) (*Recording, error) {
	if err := requireComponent(b.FFmpeg, "录音组件"); err != nil {
		return nil, err
	}
	var input []string
	switch runtime.GOOS {
	case "darwin":
		input = []string{"-f", "avfoundation", "-i", ":default"}
	case "windows":
		out, _ := exec.CommandContext(ctx, b.FFmpeg, "-list_devices", "true", "-f", "dshow", "-i", "dummy").CombinedOutput()
		device := directShowAudio(out)
		if device == "" {
			return nil, errors.New("找不到可用的麦克风")
		}
		input = []string{"-f", "dshow", "-i", "audio=" + device}
	case "linux":
		input = []string{"-f", "pulse", "-i", "default"}
	default:
		return nil, errors.New("此平台暂不支持录音")
	}
	return b.startRecord(input)
}

func directShowAudio(output []byte) string {
	for line := range strings.Lines(string(output)) {
		if !strings.HasSuffix(strings.TrimSpace(line), "(audio)") {
			continue
		}
		first, last := strings.IndexByte(line, '"'), strings.LastIndexByte(line, '"')
		if first >= 0 && last > first {
			return line[first+1 : last]
		}
	}
	return ""
}

func (b Bundle) startRecord(input []string) (*Recording, error) {
	dir, err := os.MkdirTemp("", "onepage-office-voice-")
	if err != nil {
		return nil, err
	}
	rec := &Recording{dir: dir, done: make(chan error, 1)}
	args := append([]string{"-hide_banner", "-v", "error", "-y"}, input...)
	args = append(args, "-t", "1800", "-vn", "-ac", "1", "-ar", "24000", "-c:a", "pcm_s16le", filepath.Join(dir, "narration.wav"))
	rec.cmd = exec.Command(b.FFmpeg, args...)
	rec.cmd.Stderr = &rec.log
	rec.in, err = rec.cmd.StdinPipe()
	if err == nil {
		err = rec.cmd.Start()
	}
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	go func() { rec.done <- rec.cmd.Wait() }()
	return rec, nil
}

func (r *Recording) Finish() ([]byte, error) {
	defer os.RemoveAll(r.dir)
	_, _ = io.WriteString(r.in, "q\n")
	_ = r.in.Close()
	select {
	case err := <-r.done:
		if err != nil {
			return nil, ffmpegError(context.Background(), err, r.log.Bytes())
		}
	case <-time.After(5 * time.Second):
		_ = r.cmd.Process.Kill()
		<-r.done
		return nil, errors.New("录音设备没有响应")
	}
	data, err := os.ReadFile(filepath.Join(r.dir, "narration.wav"))
	if err == nil && len(data) < 128 {
		return nil, errors.New("未录到声音，请检查麦克风权限")
	}
	return data, err
}

func (r *Recording) Discard() {
	_ = r.cmd.Process.Kill()
	<-r.done
	_ = os.RemoveAll(r.dir)
}
