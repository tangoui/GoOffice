package shell

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"

	"onepage-office/internal/core/pdf/cacheworker"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/perfmeasure"
)

var pdfRelaunch = flag.Bool("perf-pdf-relaunch", false, "measure cold and warm PDF launches in separate processes")

func TestPerfPDFRelaunch(t *testing.T) {
	if !*pdfRelaunch {
		t.Skip("set -perf-pdf-relaunch")
	}
	if *perfStress == "" {
		t.Fatal("set -perf-stress")
	}
	output := *perfOutput
	if output == "" {
		output = os.Getenv("XTEST_ARTIFACT_DIR")
	}
	if output == "" {
		t.Fatal("set -perf-output or XTEST_ARTIFACT_DIR")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"in_process", "isolated"} {
		cacheDir := t.TempDir()
		for _, phase := range []string{"cold", "warm"} {
			runDir := filepath.Join(output, mode+"-"+phase)
			cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestPerfPDFRelaunchChild$", "-test.v",
				"-perf-stress="+*perfStress, "-perf-output="+runDir)
			cmd.Env = append(os.Environ(), "ONEPAGE_PERF_PDF_CACHE_DIR="+cacheDir, "ONEPAGE_PERF_PDF_WARM_MODE="+mode)
			data, err := cmd.CombinedOutput()
			t.Logf("%s %s\n%s", mode, phase, data)
			if err != nil {
				t.Fatalf("%s %s: %v", mode, phase, err)
			}
		}
	}
}

func TestPerfPDFRelaunchChild(t *testing.T) {
	cacheDir := os.Getenv("ONEPAGE_PERF_PDF_CACHE_DIR")
	if cacheDir == "" {
		t.Skip("PDF relaunch child")
	}
	pdfCompilationCache = sync.OnceValues(func() (wazero.CompilationCache, string) {
		cache, err := wazero.NewCompilationCacheWithDir(cacheDir)
		if err != nil {
			return nil, ""
		}
		return cache, cacheDir
	})
	mode := os.Getenv("ONEPAGE_PERF_PDF_WARM_MODE")
	isWarm := pdfCacheWarm(cacheDir)
	done := make(chan struct{})
	var warmed perfmeasure.Process
	var compile time.Duration
	var workerErr error
	if !isWarm {
		perfPDFWorker = func(dir string) error {
			defer close(done)
			start := time.Now()
			if mode == "in_process" {
				workerErr = engine.WarmCompilationCache(dir)
			} else {
				workerErr = forkPerfPDFWorker(t.Context(), dir)
			}
			compile = time.Since(start)
			warmed, _ = perfmeasure.ReadProcess()
			return workerErr
		}
	} else {
		close(done)
	}
	*perfFormat, *perfOpens, *perfFrames, *perfProbe = "pdf", 1, 12, true
	TestPerfBatch(t)
	select {
	case <-done:
	case <-time.After(45 * time.Second):
		t.Fatal("PDF compilation cache was not warmed")
	}
	if workerErr != nil {
		t.Fatal(workerErr)
	}
	if !pdfCacheWarm(cacheDir) {
		t.Fatal("PDF compilation cache is empty")
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	p, err := perfmeasure.ReadProcess()
	if err != nil {
		t.Fatal(err)
	}
	rows := []perfmeasure.Row{
		{Case: mode, Metric: "end.process", MemoryMiB: p.MiB(), Detail: p.MemoryMetric},
		{Case: mode, Metric: "end.go_heap_live", MemoryMiB: float64(stats.HeapAlloc) / (1 << 20)},
		{Case: mode, Metric: "end.go_heap_mapped", MemoryMiB: float64(stats.HeapSys-stats.HeapReleased) / (1 << 20)},
	}
	if !isWarm {
		rows = append(rows, perfmeasure.Row{Case: mode, Metric: "cache.compile", Time: perfmeasure.Summarize([]time.Duration{compile}), MemoryMiB: warmed.MiB(), Detail: "app process resident memory just after warmup"})
	}
	if err := perfmeasure.Write(*perfOutput, "pdf-relaunch", rows); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("PDFium used a warm cache at launch: %v\n", isWarm)
}

func TestPerfPDFCacheWorker(t *testing.T) {
	dir := os.Getenv("ONEPAGE_PERF_PDF_WORKER_DIR")
	if dir == "" {
		t.Skip("PDF cache worker")
	}
	if err := cacheworker.Run(dir); err != nil {
		t.Fatal(err)
	}
}

// The normal executable binds its real cache subprocess. The relaunch
// harness binds an equivalent worker entry point in the shell test binary.
var perfPDFWorker func(string) error

func runPerfPDFWorker(ctx context.Context, dir string) error {
	if perfPDFWorker != nil {
		return perfPDFWorker(dir)
	}
	return forkPerfPDFWorker(ctx, dir)
}

func forkPerfPDFWorker(ctx context.Context, dir string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestPerfPDFCacheWorker$")
	cmd.Env = append(os.Environ(), "ONEPAGE_PERF_PDF_WORKER_DIR="+dir)
	return cmd.Run()
}
