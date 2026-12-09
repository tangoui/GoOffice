#!/bin/sh
set -eu

fixture_flag=-perf-corpus
test_pattern='^TestPerfBatch$'
relaunch=false
if [ "${1:-}" = --stress ]; then
    shift
    fixture_flag=-perf-stress
    test_pattern='^TestPerf(Batch|PDFRelaunch)$'
    relaunch=true
fi
if [ "$#" -lt 2 ] || [ "$#" -gt 3 ]; then
    printf '%s\n' 'Usage: scripts/perf/run.sh [--stress] FIXTURE_DIR OUTPUT_DIR [NATIVE_RUNS]' >&2
    exit 2
fi
corpus=$(cd "$1" && pwd -P)
mkdir -p "$2"
output=$(cd "$2" && pwd -P)
native_runs=${3:-0}
cd "$(dirname "$0")/../.."
export CGO_ENABLED=0

if [ "$native_runs" != 0 ]; then
    go test . -run '^TestPerfNative$' -count=1 -timeout=12m -v -args \
        -perf-native-runs="$native_runs" -perf-native-output="$output"
fi
go test ./internal/ui/shell -run "$test_pattern" -count=1 -timeout=12m -v -args \
    "$fixture_flag=$corpus" -perf-output="$output" -perf-probe \
    -perf-opens="${GOOFFICE_PERF_OPENS:-7}" -perf-pdf-relaunch="$relaunch"
