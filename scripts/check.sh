#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
export CGO_ENABLED=0

printf '%s\n' '==> gofmt -l .'
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	printf '%s\n' "$unformatted" >&2
	exit 1
fi

printf '%s\n' '==> go vet ./...'
go vet ./...
printf '%s\n' '==> go test ./...'
go test ./...
printf '%s\n' '==> GOOS=windows go vet ./...'
GOOS=windows go vet ./...
printf '%s\n' '==> GOOS=linux go vet ./...'
GOOS=linux go vet ./...
