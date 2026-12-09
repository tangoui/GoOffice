package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/uihost"
	"gooffice/internal/perfmeasure"
)

var nativeRuns = flag.Int("perf-native-runs", 0, "number of fresh GoOffice processes to launch")
var nativeOutput = flag.String("perf-native-output", "", "native benchmark artifact directory")

type nativeResult struct {
	Submitted time.Time
	Displayed time.Time
	IdleCPU   float64
	Process   perfmeasure.Process
}

const nativeMarker = "GOOFFICE_NATIVE_PERF "

func TestMain(m *testing.M) {
	if os.Getenv("GOOFFICE_STARTUP_SAMPLE") == "1" {
		runStartupSample()
		os.Exit(0)
	}
	if os.Getenv("GOOFFICE_NATIVE_PPT_PATH") != "" {
		os.Exit(runNativePPT())
	}
	if os.Getenv("GOOFFICE_NATIVE_PERF_CHILD") == "1" {
		runPerfNativeChild()
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func TestPerfNative(t *testing.T) {
	if *nativeRuns < 1 {
		t.Skip("set -perf-native-runs to launch background windows")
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
	if runtime.GOOS == "linux" {
		env = append(env, "DISPLAY="+perfDisplay(t), "GDK_BACKEND=x11", "WAYLAND_DISPLAY=")
	}
	var rows []perfmeasure.Row
	var submitted, displayed []time.Duration
	t.Cleanup(func() {
		rows = append(rows, perfmeasure.Row{Case: "home", Metric: "startup.first_submission", Time: perfmeasure.Summarize(submitted)})
		if len(displayed) > 0 {
			rows = append(rows, perfmeasure.Row{Case: "home", Metric: "startup.first_display", Time: perfmeasure.Summarize(displayed), Detail: "platform-reported timing when available"})
		}
		if err := perfmeasure.Write(out, "native", rows); err != nil {
			t.Error(err)
		}
	})
	for i := 0; i < *nativeRuns; i++ {
		func() {
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary)
			cmd.Env = append(env, "GOOFFICE_NATIVE_PERF_CHILD=1", "TANGO_LAUNCH_BACKGROUND=1",
				"GOOFFICE_DATA_DIR="+t.TempDir(), "GOOFFICE_PARITY_CAPTURE=0")
			start := time.Now()
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("native child %d: %v (%v)\n%s", i, err, ctx.Err(), output)
			}
			for _, line := range strings.Split(string(output), "\n") {
				if payload, ok := strings.CutPrefix(line, nativeMarker); ok {
					var r nativeResult
					if err := json.Unmarshal([]byte(payload), &r); err != nil {
						t.Fatal(err)
					}
					submitted = append(submitted, r.Submitted.Sub(start))
					if !r.Displayed.IsZero() {
						displayed = append(displayed, r.Displayed.Sub(start))
					}
					rows = append(rows, perfmeasure.Row{Case: fmt.Sprintf("home/run-%d", i+1), Metric: "idle", MemoryMiB: r.Process.MiB(), CPUPercent: r.IdleCPU, Detail: r.Process.MemoryMetric + ", 3 seconds after 1-second settling period"})
					return
				}
			}
			t.Fatalf("native child %d returned no measurements\n%s (executable %s)", i, output, filepath.Base(binary))
		}()
	}
}

func perfDisplay(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, "Xvfb", "-displayfd", "1", "-screen", "0", "1600x1000x24", "-nolisten", "tcp")
	ready, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
	})
	display := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(ready).ReadString('\n')
		display <- strings.TrimSpace(line)
	}()
	select {
	case number := <-display:
		if number != "" {
			return ":" + number
		}
	case <-time.After(5 * time.Second):
	}
	t.Fatal("Xvfb did not report a display")
	return ""
}

func runPerfNativeChild() {
	if runtime.GOOS == "windows" {
		startupSurfaceKind = tango.KindPanel
	}
	startupFirstPresent = func(p uihost.FirstPresent) {
		go func() {
			result := nativeResult{Submitted: p.ReturnedAt}
			if p.DisplayedAt != nil {
				select {
				case result.Displayed = <-p.DisplayedAt:
				case <-time.After(time.Second):
				}
			}
			time.Sleep(time.Second)
			begin := time.Now()
			a, err := perfmeasure.ReadProcess()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			time.Sleep(3 * time.Second)
			b, err := perfmeasure.ReadProcess()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			result.Process = b
			result.IdleCPU = 100 * float64(b.CPU-a.CPU) / float64(time.Since(begin))
			data, err := json.Marshal(result)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println(nativeMarker + string(data))
			os.Exit(0)
		}()
	}
	main()
}
