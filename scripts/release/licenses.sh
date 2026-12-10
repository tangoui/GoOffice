#!/bin/sh
set -eu

cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
out=internal/core/appinfo/third-party-licenses.csv

# The embed directive needs a file even when generating the first report.
[ -f "$out" ] || touch "$out"
if [ -z "${GO_LICENSES_BIN:-}" ]; then
	GOBIN="$work" go install github.com/google/go-licenses/v2@v2.0.1
	GO_LICENSES_BIN="$work/go-licenses"
fi

for platform in darwin windows linux; do
	for arch in arm64 amd64; do
		GOOS="$platform" GOARCH="$arch" CGO_ENABLED=0 "$GO_LICENSES_BIN" report --ignore onepage-office . >> "$work/licenses.csv"
	done
done
LC_ALL=C sort -u "$work/licenses.csv" > "$out"
