package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/uihost"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/perfmeasure"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/shell"
)

var nativePPTPath = flag.String("perf-native-ppt", "", "100-slide deck for the Windows GPU window benchmark")

type nativePPTResult struct {
	Renderer    string
	Frames      []time.Duration
	Wait        []time.Duration
	Draw        []time.Duration
	Enqueue     []time.Duration
	Draws       int
	ExtraFrames int
}

const pptMarker = "ONEPAGE_NATIVE_PPT "

func TestPerfNativePPT(t *testing.T) {
	if *nativePPTPath == "" || runtime.GOOS != "windows" {
		t.Skip("Windows desktop benchmark")
	}
	path, err := filepath.Abs(*nativePPTPath)
	if err != nil {
		t.Fatal(err)
	}
	output := *nativeOutput
	if output == "" {
		output = os.Getenv("XTEST_ARTIFACT_DIR")
	}
	if output == "" {
		t.Fatal("set -perf-native-output or XTEST_ARTIFACT_DIR")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary)
	cmd.Env = append(os.Environ(), "ONEPAGE_NATIVE_PPT_PATH="+path,
		"ONEPAGE_DATA_DIR="+t.TempDir(), "TANGO_LAUNCH_BACKGROUND=1",
		"TANGO_RENDERER=auto", "TANGO_FRAME_TRACE=1")
	data, err := cmd.CombinedOutput()
	t.Logf("%s", data)
	if err != nil {
		t.Fatalf("native PPT child: %v", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if payload, ok := strings.CutPrefix(line, pptMarker); ok {
			var result nativePPTResult
			if err := json.Unmarshal([]byte(payload), &result); err != nil {
				t.Fatal(err)
			}
			rows := []perfmeasure.Row{{Case: "pptx/stress", Metric: "native.scroll_to_submit",
				Time: perfmeasure.Summarize(result.Frames), Detail: result.Renderer + " non-activating Windows panel"}}
			rows = append(rows,
				perfmeasure.Row{Case: "pptx/stress", Metric: "native.wait_for_draw", Time: perfmeasure.Summarize(result.Wait),
					Detail: fmt.Sprintf("%d builds and %d intervening frames over %d scroll events", result.Draws, result.ExtraFrames, len(result.Frames))},
				perfmeasure.Row{Case: "pptx/stress", Metric: "native.enqueue", Time: perfmeasure.Summarize(result.Enqueue)},
				perfmeasure.Row{Case: "pptx/stress", Metric: "native.draw_to_submit", Time: perfmeasure.Summarize(result.Draw)})
			if err := perfmeasure.Write(output, "native-ppt", rows); err != nil {
				t.Fatal(err)
			}
			if result.Renderer != "gpu" {
				t.Fatalf("Tango selected %q, expected Direct3D", result.Renderer)
			}
			if len(result.Frames) != 120 {
				t.Fatalf("got %d scroll samples", len(result.Frames))
			}
			return
		}
	}
	t.Fatal("native PPT result marker missing")
}

func runNativePPT() int {
	st, warnings := store.Open(os.Getenv("ONEPAGE_DATA_DIR"))
	if len(warnings) != 0 {
		fmt.Fprintln(os.Stderr, warnings)
		return 1
	}
	ws, reg := workspace.New(), command.New()
	s := shell.New(reg, ws, st)
	shell.RegisterCommands(reg, s)
	app := tango.New(tango.Options{Name: "GoOffice PPT benchmark", ID: "onepage-office.perf.ppt"})
	result := nativePPTResult{}
	var runErr error
	var measured, pending bool
	var lastFrame time.Time
	app.OnReady(func() {
		var r *ui.Runner
		var afterDraw func(time.Time)
		var err error
		r, surface, err := uihost.Open(app, uihost.Options{
			Surface: tango.SurfaceOptions{Title: "GoOffice PPT benchmark", Kind: tango.KindPanel,
				Width: 1400, Height: 900, Centered: true, Appearance: tango.Appearance{TitleBar: tango.TitleBarNone}},
			Flavor: shell.NewTangoTheme,
		}, func(c *ui.Context) {
			if measured {
				result.Draws++
				if now := c.Now(); !pending && now != lastFrame {
					result.ExtraFrames++
				}
				lastFrame = c.Now()
			}
			if afterDraw != nil {
				callback, started := afterDraw, time.Now()
				afterDraw = nil
				app.Post(func() { callback(started) })
			}
			s.Draw(c)
		}, ui.RunnerOptions{NoAnimations: true})
		if err != nil {
			runErr = err
			app.Quit()
			return
		}
		s.BindRunner(r)
		s.OpenPaths([]string{os.Getenv("ONEPAGE_NATIVE_PPT_PATH")})
		if ws.Active().Kind != kind.PPT {
			runErr = fmt.Errorf("presentation did not open")
			app.Quit()
			return
		}
		go func() {
			time.Sleep(2 * time.Second)
			for i := -10; i < 120; i++ {
				finished := make(chan error, 1)
				start := time.Now()
				app.Post(func() {
					if surface.IsFocused() {
						finished <- fmt.Errorf("benchmark window took focus")
						return
					}
					before := thumbImagePositions(r.List())
					delta := float32(115)
					if (max(0, i)/5)%2 != 0 {
						delta = -delta
					}
					measured, pending = i >= 0, true
					afterDraw = func(drawn time.Time) {
						submitted := time.Now()
						pending = false
						if i >= 0 {
							if i == 0 && slices.Equal(before, thumbImagePositions(r.List())) {
								finished <- fmt.Errorf("the wheel event did not move the thumbnail strip")
								return
							}
							result.Frames = append(result.Frames, submitted.Sub(start))
							result.Wait = append(result.Wait, drawn.Sub(start))
							result.Draw = append(result.Draw, submitted.Sub(drawn))
						}
						result.Renderer = uihost.Renderer(r)
						finished <- nil
					}
					enqueue := time.Now()
					r.HandleEvent(input.Scroll{Pos: geom.Pt(100, 480), DY: delta})
					if i >= 0 {
						result.Enqueue = append(result.Enqueue, time.Since(enqueue))
					}
				})
				if err := <-finished; err != nil {
					app.Post(func() { runErr = err; app.Quit() })
					return
				}
				if rest := time.Second/60 - time.Since(start); rest > 0 {
					time.Sleep(rest)
				}
			}
			app.Post(app.Quit)
		}()
	})
	if err := app.Run(); err != nil {
		runErr = err
	}
	if runErr != nil {
		fmt.Fprintln(os.Stderr, runErr)
		return 1
	}
	data, err := json.Marshal(result)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(pptMarker + string(data))
	return 0
}

func thumbImagePositions(list *paint.List) []float32 {
	var positions []float32
	for _, op := range list.Ops {
		if img, ok := op.(paint.Image); ok && img.Rect.X > 0 && img.Rect.Right() < 235 && img.Rect.W > 100 {
			positions = append(positions, img.Rect.Y)
		}
	}
	return positions
}
