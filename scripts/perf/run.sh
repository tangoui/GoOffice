#!/bin/sh
set -eu

if [ "$#" -lt 2 ] || [ "$#" -gt 3 ]; then
    printf '%s\n' 'Usage: scripts/perf/run.sh CORPUS_DIR OUTPUT_DIR [NATIVE_RUNS]' >&2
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
go test ./internal/ui/shell -run '^TestPerfBatch$' -count=1 -timeout=12m -v -args \
    -perf-corpus="$corpus" -perf-output="$output" -perf-probe
