#!/bin/sh
set -eu
root=$(cd "$(dirname "$0")/../.." && pwd)
export TANGO_LAUNCH_BACKGROUND=1 CGO_ENABLED=0
exec python3 "$root/scripts/shots/capture.py" app "$@"
