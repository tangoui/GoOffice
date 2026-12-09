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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/uihost"

	"gooffice/internal/core/i18n"
	"gooffice/internal/perfmeasure"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/shell"
)

var suiteFixtures = flag.String("perf-startup-fixtures", "", "ordinary and stress documents for native launch")
var suiteBaseline = flag.String("perf-startup-baseline", "", "baseline test executable for A/B measurements")
var suitePairs = flag.Int("perf-startup-pairs", 1, "number of alternating launch pairs")
var suiteHomeOnly = flag.Bool("perf-startup-home-only", false, "measure only homepage and chrome")

const suiteMarker = "GOOFFICE_STARTUP_SAMPLE "

type launchResult struct {
	Entry, Presented, Content time.Time
	Renderer                  string
	Phases                    map[string]time.Duration
	HeapBytes                 uint64
	Process                   perfmeasure.Process
}

func TestPerfStartupSuite(t *testing.T) {
	if *suiteFixtures == "" {
		t.Skip("set -perf-startup-fixtures")
	}
	dir, err := filepath.Abs(*suiteFixtures)
	if err != nil {
		t.Fatal(err)
	}
	out := *nativeOutput
	if out == "" {
		out = os.Getenv("XTEST_ARTIFACT_DIR")
	}
	if out == "" {
		t.Fatal("set -perf-native-output or XTEST_ARTIFACT_DIR")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := os.Environ()
	if runtime.GOOS == "linux" && os.Getenv("GOOFFICE_PERF_PRIVATE_DISPLAY") != "1" {
		env = append(env, "DISPLAY="+perfDisplay(t), "GDK_BACKEND=x11", "WAYLAND_DISPLAY=")
	}
	cases := []string{"", "ordinary.docx", "ordinary.xlsx", "ordinary.pptx", "ordinary.pdf",
		"200-pages.docx", "100000-rows.xlsx", "100-slides.pptx", "500-pages.pdf"}
	if *suiteHomeOnly {
		cases = cases[:1]
	}
	var rows []perfmeasure.Row
	t.Cleanup(func() {
		if err := perfmeasure.Write(out, "startup-suite", rows); err != nil {
			t.Error(err)
		}
	})
	for round := 1; round <= *suitePairs; round++ {
		for _, name := range cases {
			for _, version := range []struct{ label, path string }{{"A", *suiteBaseline}, {"B", binary}} {
				if version.path == "" {
					continue
				}
				path := ""
				if name != "" {
					path = filepath.Join(dir, name)
				}
				result, start := measureNativeLaunch(t, version.path, path, env)
				caseName := fmt.Sprintf("%s/%d/%s", version.label, round, name)
				if name == "" {
					caseName += "home"
				}
				metric := func(label string, d time.Duration) {
					rows = append(rows, perfmeasure.Row{Case: caseName, Metric: label, Time: perfmeasure.Summarize([]time.Duration{d}), Detail: result.Renderer})
				}
				metric("process_to_entry", result.Entry.Sub(start))
				metric("process_to_first_present", result.Presented.Sub(start))
				metric("process_to_content", result.Content.Sub(start))
				for phase, d := range result.Phases {
					metric(phase, d)
				}
				rows = append(rows, perfmeasure.Row{Case: caseName, Metric: "content_heap", MemoryMiB: float64(result.HeapBytes) / (1 << 20)})
				rows = append(rows, perfmeasure.Row{Case: caseName, Metric: "content_resident", MemoryMiB: result.Process.MiB(), Detail: result.Process.MemoryMetric})
				t.Logf("%s content %.2f ms, renderer %s", caseName, float64(result.Content.Sub(start))/float64(time.Millisecond), result.Renderer)
			}
		}
	}
}

func measureNativeLaunch(t *testing.T, binary, path string, env []string) (launchResult, time.Time) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var args []string
	if path != "" {
		args = append(args, path)
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = append(env, "GOOFFICE_STARTUP_SAMPLE=1", "GOOFFICE_STARTUP_PATH="+path,
		"GOOFFICE_DATA_DIR="+t.TempDir(), "TANGO_LAUNCH_BACKGROUND=1", "GOOFFICE_PARITY_CAPTURE=0")
	start := time.Now()
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s launch: %v (%v)\n%s", filepath.Base(path), err, ctx.Err(), data)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, suiteMarker); ok {
			var r launchResult
			if err := json.Unmarshal([]byte(value), &r); err != nil {
				t.Fatal(err)
			}
			return r, start
		}
	}
	t.Fatalf("missing native launch result\n%s", data)
	return launchResult{}, start
}

func runStartupSample() {
	result := launchResult{Entry: time.Now(), Phases: make(map[string]time.Duration)}
	var mu sync.Mutex
	recording := true
	path := os.Getenv("GOOFFICE_STARTUP_PATH")
	if runtime.GOOS == "windows" {
		startupSurfaceKind = tango.KindPanel
	}
	startupObserve = func(phase string, d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		if !recording {
			return
		}
		if strings.HasSuffix(phase, "_marker") {
			result.Phases[phase] = time.Since(result.Entry)
		} else {
			result.Phases[phase] += d
		}
	}
	startupFirstPresent = func(p uihost.FirstPresent) { result.Presented = p.ReturnedAt }
	startupReadyHook = func(app *tango.App, surface *tango.Surface, r *ui.Runner, s *shell.Shell, reg *command.Registry) {
		// A background window can be occluded. Drive its actual native runner
		// when its platform display link does not request a frame.
		go func() {
			tick := time.NewTicker(12 * time.Millisecond)
			defer tick.Stop()
			for range tick.C {
				done := make(chan bool, 1)
				app.Post(func() {
					privateX11 := runtime.GOOS == "linux" && os.Getenv("GOOFFICE_PERF_PRIVATE_DISPLAY") == "1"
					if !privateX11 && surface.IsFocused() {
						fmt.Fprintln(os.Stderr, "benchmark window took focus")
						os.Exit(1)
					}
					if err := r.Frame(); err != nil {
						fmt.Fprintln(os.Stderr, err)
						os.Exit(1)
					}
					if result.Presented.IsZero() || !s.StartupContentReady(path) {
						done <- false
						return
					}
					result.Content = time.Now()
					result.Renderer = uihost.Renderer(r)
					mu.Lock()
					recording = false
					mu.Unlock()
					if path == "" {
						if err := probeNativeChrome(r, reg, result.Phases); err != nil {
							fmt.Fprintln(os.Stderr, err)
							os.Exit(1)
						}
					}
					runtime.GC()
					var mem runtime.MemStats
					runtime.ReadMemStats(&mem)
					result.HeapBytes = mem.HeapAlloc
					result.Process, _ = perfmeasure.ReadProcess()
					mu.Lock()
					jsonResult, err := json.Marshal(result)
					mu.Unlock()
					if err != nil {
						fmt.Fprintln(os.Stderr, err)
						os.Exit(1)
					}
					fmt.Println(suiteMarker + string(jsonResult))
					os.Exit(0)
				})
				if <-done {
					return
				}
			}
		}()
	}
	main()
}

func probeNativeChrome(r *ui.Runner, reg *command.Registry, phases map[string]time.Duration) error {
	r.EnableAccessibility(true)
	if err := r.Frame(); err != nil {
		return err
	}
	measure := func(name string, run func() error) error {
		start := time.Now()
		if err := run(); err != nil {
			return err
		}
		if err := r.Frame(); err != nil {
			return err
		}
		phases[name] = time.Since(start)
		return nil
	}
	click := func(name string) error {
		n := r.AccessibilityTree().Find(a11y.RoleButton, i18n.T(name))
		if n == nil {
			return fmt.Errorf("button %s missing", name)
		}
		at := geom.Pt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
		for _, kind := range []input.PointerKind{input.Move, input.Press, input.Release} {
			r.HandleEvent(input.Pointer{Kind: kind, Pos: at, Button: input.ButtonLeft})
		}
		return nil
	}
	if err := measure("home_palette", func() error { return reg.Run("palette") }); err != nil {
		return err
	}
	if r.AccessibilityTree().Find(a11y.RoleTextbox, i18n.T("palette.findACommandOrFile")) == nil {
		return fmt.Errorf("home command palette did not open")
	}
	r.HandleEvent(input.KeyEvent{Key: input.KeyEscape, Down: true})
	if err := r.Frame(); err != nil {
		return err
	}
	if err := reg.Run("settings"); err != nil {
		return err
	}
	if err := r.Frame(); err != nil {
		return err
	}
	if err := measure("home_about", func() error { return click("settings.about") }); err != nil {
		return err
	}
	if err := measure("home_licenses", func() error { return click("about.view") }); err != nil {
		return err
	}
	if r.AccessibilityTree().Find(a11y.RoleButton, i18n.T("about.backToAbout")) == nil {
		return fmt.Errorf("license list did not open")
	}
	return nil
}
