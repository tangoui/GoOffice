#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
release="$PWD/scripts/release"
tan=${TAN_BIN:-tan}
platform=${1:?usage: package.sh darwin|windows|linux [output directory] [amd64|arm64]}
out=${2:-build/release}
archs=(amd64 arm64)
if [[ -n ${3:-} ]]; then archs=("$3"); fi
mkdir -p "$out"
out=$(cd "$out" && pwd)
media_root=${GOOFFICE_MEDIA_ROOT:-"$PWD/build/media-runtime"}
stage=$(mktemp -d "$out/.media-package.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT

stage_mac_media() {
	local bundle=$1 media=$2
	local contents="$bundle/Contents"
	local frameworks="$contents/Frameworks"
	local helpers="$contents/Helpers"
	local notices="$contents/Resources/licenses"
	mkdir -p "$frameworks" "$helpers" "$notices"
	install -m 755 "$media/"*.dylib "$frameworks/"
	install -m 755 "$media/ffmpeg" "$helpers/ffmpeg"
	install -m 644 "$media/licenses/"*.txt "$notices/"
	# Relocate every non-system dependency in both the library chain and the CLI.
	local file dependency name relative first_dependency
	for file in "$frameworks/"*.dylib "$helpers/ffmpeg"; do
		relative=@loader_path
		first_dependency=3
		if [[ "$file" == "$helpers/ffmpeg" ]]; then
			relative=@loader_path/../Frameworks
			first_dependency=2
		fi
		while IFS= read -r dependency; do
			case "$dependency" in /usr/lib/*|/System/Library/*) continue ;; esac
			name=${dependency##*/}
			if [[ ! -f "$frameworks/$name" ]]; then
				printf 'Unbundled macOS dependency %s in %s\n' "$dependency" "$file" >&2
				return 1
			fi
			install_name_tool -change "$dependency" "$relative/$name" "$file"
		done < <(otool -L "$file" | sed -n "${first_dependency},\$s/^[[:space:]]*\(.*\) (compatibility version.*/\1/p")
		if [[ "$file" == *.dylib ]]; then
			install_name_tool -id "@rpath/${file##*/}" "$file"
		fi
	done
	plutil -insert NSMicrophoneUsageDescription -string '允许应用使用麦克风录制演示文稿旁白。' "$contents/Info.plist"
}

package_darwin() {
	local arch=$1 media=$2
	"$tan" build -platform "darwin/$arch" -o "$out"
	set -- "$out/darwin-$arch/"*.app
	[[ "$#" == 1 && -d "$1" ]]
	local bundle=$1
	stage_mac_media "$bundle" "$media"
	local identity=${TANGO_SIGN_IDENTITY:--}
	local sign_flags=(--force --sign "$identity")
	if [[ "$identity" != - ]]; then
		: "${TANGO_NOTARY_PROFILE:?set a notarytool keychain profile for the signing identity}"
		sign_flags+=(--options runtime --timestamp)
	else
		sign_flags+=(--timestamp=none)
	fi
	local lib
	for lib in "$bundle/Contents/Frameworks/"*.dylib; do codesign "${sign_flags[@]}" "$lib"; done
	codesign "${sign_flags[@]}" --entitlements "$release/media-microphone.plist" "$bundle/Contents/Helpers/ffmpeg"
	codesign "${sign_flags[@]}" --entitlements "$release/media-microphone.plist" "$bundle"
	codesign --verify --deep --strict "$bundle"
	if [[ "$identity" != - ]]; then
		ditto -c -k --keepParent "$bundle" "$stage/$arch-notary.zip"
		xcrun notarytool submit "$stage/$arch-notary.zip" --keychain-profile "$TANGO_NOTARY_PROFILE" --wait
		xcrun stapler staple "$bundle"
	fi
	mkdir "$stage/$arch"
	ditto "$bundle" "$stage/$arch/$(basename "$bundle")"
	ln -s /Applications "$stage/$arch/Applications"
	local plist="$bundle/Contents/Info.plist" name exe version image
	name=$(plutil -extract CFBundleName raw "$plist")
	exe=$(plutil -extract CFBundleExecutable raw "$plist")
	version=$(plutil -extract CFBundleShortVersionString raw "$plist")
	image="$out/$exe-$version-darwin-$arch.dmg"
	hdiutil create -ov -fs HFS+ -format UDZO -volname "$name" -srcfolder "$stage/$arch" "$image"
	if [[ "$identity" != - ]]; then
		"$tan" sign -notarize -profile "$TANGO_NOTARY_PROFILE" "$image"
	fi
}

package_windows() {
	local arch=$1 media=$2
	# The compiler includes exact uninstall paths for this runtime's DLLs.
	local nsis_stage="$stage/windows-$arch"
	mkdir "$nsis_stage"
	cp -R "$media/." "$nsis_stage/"
	local file
	# $INSTDIR is expanded by NSIS at install time.
	# shellcheck disable=SC2016
	{
		for file in "$nsis_stage/ffmpeg.exe" "$nsis_stage/"*.dll; do
			printf '  Delete "$INSTDIR\\%s"\n' "${file##*/}"
		done
		for file in "$nsis_stage/licenses/"*.txt; do
			printf '  Delete "$INSTDIR\\licenses\\%s"\n' "${file##*/}"
		done
		printf '  RMDir "$INSTDIR\\licenses"\n'
	} > "$nsis_stage/uninstall.nsh"
	GOOFFICE_MEDIA_STAGE="$nsis_stage" "$tan" package -platform "windows/$arch" -o "$out"
	if [[ ${GOOFFICE_PACKAGE_MSIX:-0} == 1 ]]; then
		"$release/msix.sh" "$arch" "$out" "$media"
	fi
}

package_linux() {
	local arch=$1 media=$2
	local tool
	tool=$(command -v appimagetool)
	mkdir -p "$stage/bin"
	if [[ ! -e "$stage/bin/appimagetool" ]]; then
		ln -s "$release/media-appimage.sh" "$stage/bin/appimagetool"
	fi
	PATH="$stage/bin:$PATH" GOOFFICE_APPIMAGE_TOOL="$tool" GOOFFICE_MEDIA_STAGE="$media" \
		"$tan" package -platform "linux/$arch" -format deb,appimage -o "$out"
	set -- "$out/"*-linux-"$arch".deb
	[[ "$#" == 1 && -f "$1" ]]
	local deb=$1 root="$stage/deb-$arch"
	dpkg-deb -R "$deb" "$root"
	set -- "$root/usr/bin/"*
	[[ "$#" == 1 && -f "$1" ]]
	local exe=${1##*/}
	local private="$root/usr/lib/$exe" notices="$root/usr/share/doc/$exe/media"
	mkdir -p "$private" "$notices"
	mv "$1" "$private/$exe"
	ln -s "../lib/$exe/$exe" "$1"
	install -m 755 "$media/ffmpeg" "$media/"*.so.* "$private/"
	install -m 644 "$media/licenses/"*.txt "$notices/"
	python3 - "$root/DEBIAN/control" <<'PY'
from pathlib import Path
import sys
p = Path(sys.argv[1])
fields = p.read_text().splitlines()
for index, field in enumerate(fields):
    if field.startswith("Depends:"):
        fields[index] += ", libpulse0"
        break
else:
    fields.append("Depends: libpulse0")
p.write_text("\n".join(fields) + "\n")
PY
	dpkg-deb --root-owner-group -b "$root" "$stage/$(basename "$deb")"
	mv "$stage/$(basename "$deb")" "$deb"
}

for arch in "${archs[@]}"; do
	case "$arch" in amd64|arm64) ;; *) printf 'Unsupported architecture: %s\n' "$arch" >&2; exit 2 ;; esac
	case "$platform" in darwin|windows|linux) ;; *) printf 'Unsupported platform: %s\n' "$platform" >&2; exit 2 ;; esac
	media="$media_root/$platform-$arch"
	if [[ ! -d "$media" ]]; then
		"$release/media-runtime.sh" build "$media_root" "$platform/$arch"
	fi
	# macOS 自带 bash 3.2 遇到 set -u 错误时 EXIT trap 会把退出码变成 0，这里兜底。
	if [[ ! -d "$media" ]]; then
		printf 'Media runtime build did not produce %s\n' "$media" >&2
		exit 1
	fi
	"package_$platform" "$arch" "$(cd "$media" && pwd)"
done
