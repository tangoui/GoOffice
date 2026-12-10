package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"onepage-office/internal/perfmeasure"
)

var releaseFixtures = flag.String("perf-release-fixtures", "", "directory containing simple.pdf and models/eng.traineddata")
var releaseTCPDisplay = flag.Int("perf-release-tcp-display", 0, "private authenticated Xvfb display number for WSL")

func TestPerfReleasePair(t *testing.T) {
	if *releaseFixtures == "" || *suiteBaseline == "" || *suiteCandidate == "" {
		t.Skip("requires release probe baseline, candidate and fixtures")
	}
	if *suitePairs < 5 {
		t.Fatal("at least five A/B pairs are required")
	}
	out := *nativeOutput
	if out == "" {
		out = os.Getenv("XTEST_ARTIFACT_DIR")
	}
	if out == "" {
		t.Fatal("set -perf-native-output or XTEST_ARTIFACT_DIR")
	}
	fixtures, err := filepath.Abs(*releaseFixtures)
	if err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "ONEPAGE_RELEASE_FIXTURES="+fixtures)
	if runtime.GOOS == "linux" {
		env = append(env, "GDK_BACKEND=x11", "WAYLAND_DISPLAY=", "TANGO_RENDERER=cpu")
		if *releaseTCPDisplay == 0 {
			env = append(env, "DISPLAY="+perfDisplay(t))
		} else {
			env = append(env, perfReleaseTCPDisplay(t, *releaseTCPDisplay)...)
		}
	}
	var rows []perfmeasure.Row
	t.Cleanup(func() {
		if err := perfmeasure.Write(out, "release-pair", rows); err != nil {
			t.Error(err)
		}
	})
	outputs := make(map[string]string)
	for round := range *suitePairs {
		arms := []struct{ label, binary string }{{"A", *suiteBaseline}, {"B", *suiteCandidate}}
		if round%2 == 1 {
			arms[0], arms[1] = arms[1], arms[0]
		}
		for _, arm := range arms {
			binary := filepath.Join(t.TempDir(), filepath.Base(arm.binary))
			copyReleaseProbe(t, arm.binary, binary)
			cacheDir := t.TempDir()
			armEnv := append(env, "LocalAppData="+cacheDir, "XDG_CACHE_HOME="+cacheDir)
			for _, scenario := range []struct{ name, feature string }{
				{"copy", ""}, {"repeat", ""}, {"pdf-first", "pdf"}, {"pdf-repeat", "pdf"}, {"font", "font"}, {"ocr", "ocr"},
			} {
				path := arm.binary
				if scenario.feature == "" {
					path = binary
				}
				result, start := measureNativeLaunch(t, path, "", append(armEnv, "ONEPAGE_RELEASE_FEATURE="+scenario.feature))
				caseName := fmt.Sprintf("%s/%d/%s", arm.label, round+1, scenario.name)
				timing := func(label string, d time.Duration) {
					rows = append(rows, perfmeasure.Row{Case: caseName, Metric: label,
						Time: perfmeasure.Summarize([]time.Duration{d}), Detail: result.Renderer})
				}
				if scenario.feature == "" {
					timing("process_to_entry", result.Entry.Sub(start))
					timing("process_to_first_present", result.Presented.Sub(start))
				} else {
					want, exists := outputs[scenario.feature]
					if exists && result.Renderer != want {
						t.Errorf("%s output %q differs from %q", caseName, result.Renderer, want)
					}
					outputs[scenario.feature] = result.Renderer
				}
				for phase, elapsed := range result.Phases {
					timing(phase, elapsed)
				}
				rows = append(rows,
					perfmeasure.Row{Case: caseName, Metric: "heap", MemoryMiB: float64(result.HeapBytes) / (1 << 20)},
					perfmeasure.Row{Case: caseName, Metric: "resident", MemoryMiB: result.Process.MiB(), Detail: result.Process.MemoryMetric})
				t.Logf("%s %s", caseName, result.Renderer)
			}
		}
	}
}

func perfReleaseTCPDisplay(t *testing.T, number int) []string {
	t.Helper()
	display := fmt.Sprintf("127.0.0.1:%d", number)
	auth := filepath.Join(t.TempDir(), "Xauthority")
	var cookie [16]byte
	rand.Read(cookie[:])
	// Feed the cookie on stdin so it is absent from the process arguments.
	xauth := exec.CommandContext(t.Context(), "xauth", "-q", "-f", auth)
	xauth.Stdin = strings.NewReader(fmt.Sprintf("add %s MIT-MAGIC-COOKIE-1 %x\n", display, cookie))
	if output, err := xauth.CombinedOutput(); err != nil {
		t.Fatalf("configure private X11 authentication: %v: %s", err, output)
	}
	ctx, cancel := context.WithCancel(t.Context())
	server := exec.CommandContext(ctx, "Xvfb", fmt.Sprintf(":%d", number),
		"-displayfd", "1", "-screen", "0", "1600x1000x24",
		"-nolisten", "unix", "-nolisten", "local", "-listen", "tcp", "-auth", auth)
	server.Stderr = os.Stderr
	ready, err := server.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err := server.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = server.Wait()
	})
	result := make(chan error, 1)
	go func() {
		_, err := bufio.NewReader(ready).ReadString('\n')
		result <- err
	}()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("private Xvfb: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("private Xvfb did not start")
	}
	return []string{"DISPLAY=" + display, "XAUTHORITY=" + auth}
}

func copyReleaseProbe(t *testing.T, source, destination string) {
	t.Helper()
	src, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		t.Fatalf("copy release probe: copy %v, close %v", copyErr, closeErr)
	}
}
