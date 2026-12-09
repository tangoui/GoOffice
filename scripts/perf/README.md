# GoOffice performance baseline

Run the same suite on both revisions with the same corpus and display setup.

```sh
sh scripts/perf/run.sh /path/to/corpus /path/to/results 7
```

The optional final argument launches that many fresh background GoOffice processes and records the home window's first presentation submission, idle CPU and process memory. The macOS path uses the desktop session and records display feedback when Metal provides it. Windows uses a non-activating panel. Linux requires Xvfb and runs in a private X11 display. Set the argument to zero or omit it for an offscreen-only run.

The offscreen suite uses the normal shell and a 1400 × 900 Tango driver at 1× with a fixed light theme. It picks the lower median and largest file by byte size and filename for each of the four format subdirectories. The report records SHA-256, seven opens per case, 100 wheel frames, Ctrl+wheel zoom, tab and ribbon switching, and typing in the three editors. PPT wheel events target the thumbnails. The separate PDF zoom probe waits for an exact-resolution bitmap. Times end at CPU rendering or native presentation submission, as specified by each metric. Allocation counts include processing by background Go workers. Document memory uses a fresh shell in the same benchmark process.

The test writes JSON in nanoseconds and a Markdown summary in milliseconds. Extra flags can be passed directly to `go test` using `-args`. Where `XTEST_ARTIFACT_DIR` is set, reports use that directory by default.

Generate deterministic document content for the stress run with `go run ./cmd/perffixtures OUTPUT_DIR`. Pass the resulting directory to `TestPerfBatch` using `-perf-stress=OUTPUT_DIR`. Use `-perf-format=pdf` for an isolated PDF run. With `-perf-probe`, PDF timings include engine initialization, decode, render queue, rasterization, bitmap copy and UI posting. A fresh `xtest` state uses an isolated user cache, so the first PDF can take the interpreter path.

For Windows and WSL, stage the selected corpus fixture pair for each format in an untracked directory that `xtest` can snapshot. Keep the corpus out of version control.

```sh
XTEST_HOST=192.168.3.209 xtest --all -- ./internal/ui/shell \
    -run '^TestPerfBatch$' -count=1 -timeout=12m -v -args \
    -perf-corpus=testdata/xtest-perf-corpus -perf-probe
XTEST_HOST=192.168.3.209 xtest --gui -- . \
    -run '^TestPerfNative$' -count=1 -timeout=5m -v -args -perf-native-runs=7
XTEST_HOST=192.168.3.209 xtest --linux -- . \
    -run '^TestPerfNative$' -count=1 -timeout=5m -v -args -perf-native-runs=7
```

## Paired DOCX regression checks

From separate source directories, build a test executable for each revision
with the same Go toolchain and target settings. Use
`CGO_ENABLED=0 go test -c -o PATH ./internal/ui/shell`. Run the executables on
the target OS with the same generated DOCX fixture and arguments.

```sh
PATH_TO_TEST -test.run '^TestPerfBatch$' -test.count=1 -perf-format=docx \
    -perf-stress=FIXTURE_DIR -perf-opens=5 -perf-frames=100 \
    -perf-output=UNIQUE_ROUND_OUTPUT
```

After building both executables, run at least five sequential A/B pairs on
each platform. Use a new process and result directory per run. Record the
fixture hash, per-run P50 and P95, each revision's median across runs, and the
median of the per-pair differences. Keep compiler and profiler workloads off
the target during measurement. Collect wall-clock phase probes in a separate
run because their overhead is part of the timed frame.
