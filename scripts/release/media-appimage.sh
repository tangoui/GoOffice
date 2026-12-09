#!/bin/sh
set -eu

appdir=${1:?expected AppDir}
install -m 755 "$GOOFFICE_MEDIA_STAGE/ffmpeg" "$GOOFFICE_MEDIA_STAGE/"*.so.* "$appdir/usr/bin/"
mkdir -p "$appdir/usr/share/doc/gooffice/media"
install -m 644 "$GOOFFICE_MEDIA_STAGE/licenses/"*.txt "$appdir/usr/share/doc/gooffice/media/"
exec "$GOOFFICE_APPIMAGE_TOOL" "$@"
