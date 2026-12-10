#!/bin/sh
set -eu

appdir=${1:?expected AppDir}
install -m 755 "$ONEPAGE_MEDIA_STAGE/ffmpeg" "$ONEPAGE_MEDIA_STAGE/"*.so.* "$appdir/usr/bin/"
mkdir -p "$appdir/usr/share/doc/onepage-office/media"
install -m 644 "$ONEPAGE_MEDIA_STAGE/licenses/"*.txt "$appdir/usr/share/doc/onepage-office/media/"
exec "$ONEPAGE_APPIMAGE_TOOL" "$@"
