#!/usr/bin/env bash
# Build a Windows MSIX layout and pack it when the Windows SDK is available.
set -euo pipefail

cd "$(dirname "$0")/../.."
arch=${1:?usage: msix.sh amd64|arm64 output-directory media-directory}
out=${2:?output directory is required}
media=${3:?Windows media directory is required}
tan=${TAN_BIN:-tan}
case "$arch" in
	amd64|arm64) ;;
	*) printf 'Unsupported Windows architecture: %s\n' "$arch" >&2; exit 2 ;;
esac
media=$(cd "$media" && pwd)
mkdir -p "$out"
out=$(cd "$out" && pwd)
stage=$(mktemp -d "$out/.msix-$arch.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT

# Build with the project's regular resources and file associations.
# The final package is signed after the application media is staged.
env -u TANGO_WINDOWS_CERT -u TANGO_WINDOWS_CERT_PASSWORD "$tan" package -platform "windows/$arch" -format msix -o "$stage"
set -- "$stage/"*-msix
[[ "$#" == 1 && -d "$1" ]]
layout=$1
install -m 755 "$media/ffmpeg.exe" "$media/"*.dll "$layout/"
mkdir -p "$layout/licenses"
install -m 644 "$media/licenses/"*.txt "$layout/licenses/"
if [[ -n ${GOOFFICE_MSIX_PUBLISHER:-} ]]; then
	python3 - "$layout/AppxManifest.xml" "$GOOFFICE_MSIX_PUBLISHER" <<'PY'
from pathlib import Path
from xml.sax.saxutils import escape
import re
import sys

p = Path(sys.argv[1])
text, count = re.subn(r'(<Identity\b[^>]*\bPublisher=")[^"]*(")',
                      lambda m: m[1] + escape(sys.argv[2], {'"': '&quot;'}) + m[2],
                      p.read_text(encoding="utf-8"), count=1)
if count != 1:
    raise SystemExit("The package manifest has no publisher identity")
p.write_text(text, encoding="utf-8")
PY
fi
name=${layout##*/}
if command -v makeappx >/dev/null; then
	pack="$stage/${name%-msix}.msix"
	if [[ -n ${MSYSTEM:-} ]]; then
		MSYS2_ARG_CONV_EXCL='*' makeappx pack /d "$(cygpath -w "$layout")" /p "$(cygpath -w "$pack")" /o
	else
		makeappx pack /d "$layout" /p "$pack" /o
	fi
	if [[ -n ${TANGO_WINDOWS_CERT:-} ]]; then
		"$tan" sign "$pack"
	fi
	mv "$pack" "$out/"
	printf '%s\n' "$out/${pack##*/}"
else
	# On a cross-build host retain the layout for Windows SDK packaging.
	# Refuse to merge with an older layout that could contain stale files.
	if [[ -e "$out/$name" ]]; then
		printf 'Choose an output directory without an existing %s\n' "$name" >&2
		exit 1
	fi
	mv "$layout" "$out/$name"
	printf '%s\n' "$out/$name"
fi
