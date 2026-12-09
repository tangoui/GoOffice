#!/bin/sh
set -eu

cd "$(dirname "$0")/../.."
tan=${TAN_BIN:-tan}
platform=${1:?usage: package.sh darwin|windows|linux [output directory]}
out=${2:-build/release}
mkdir -p "$out"
out=$(cd "$out" && pwd)

case "$platform" in
darwin)
	if [ -z "${TANGO_SIGN_IDENTITY:-}" ]; then
		"$tan" package -platform darwin/arm64,darwin/amd64 -o "$out"
	else
		: "${TANGO_NOTARY_PROFILE:?set a notarytool keychain profile for the signing identity}"
		"$tan" build -platform darwin/arm64,darwin/amd64 -o "$out"
		stage=$(mktemp -d "$out/.dmg.XXXXXXXX")
		trap 'rm -rf "$stage"' EXIT
		for arch in arm64 amd64; do
			set -- "$out/darwin-$arch/"*.app
			[ "$#" -eq 1 ] && [ -d "$1" ]
			bundle=$1
			"$tan" sign -notarize -profile "$TANGO_NOTARY_PROFILE" "$bundle"
			mkdir "$stage/$arch"
			ditto "$bundle" "$stage/$arch/$(basename "$bundle")"
			ln -s /Applications "$stage/$arch/Applications"
			plist="$bundle/Contents/Info.plist"
			name=$(plutil -extract CFBundleName raw "$plist")
			exe=$(plutil -extract CFBundleExecutable raw "$plist")
			version=$(plutil -extract CFBundleShortVersionString raw "$plist")
			image="$out/$exe-$version-darwin-$arch.dmg"
			hdiutil create -ov -fs HFS+ -format UDZO -volname "$name" -srcfolder "$stage/$arch" "$image"
			"$tan" sign -notarize -profile "$TANGO_NOTARY_PROFILE" "$image"
		done
	fi
	;;
windows)
	# Tango uses TANGO_WINDOWS_CERT and TANGO_WINDOWS_CERT_PASSWORD to sign
	# both the installed executable and its NSIS installer during packaging.
	"$tan" package -platform windows/amd64,windows/arm64 -o "$out"
	;;
linux)
	command -v appimagetool >/dev/null || { printf '%s\n' 'appimagetool is required to produce both Linux AppImages' >&2; exit 1; }
	"$tan" package -platform linux/amd64,linux/arm64 -format deb,appimage -o "$out"
	;;
*)
	printf 'Unsupported release platform: %s\n' "$platform" >&2
	exit 2
	;;
esac
