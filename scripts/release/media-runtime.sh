#!/usr/bin/env bash
set -euo pipefail

release=$(cd "$(dirname "$0")" && pwd)
action=${1:?usage: media-runtime.sh fetch|source|build directory [os/arch]}
mkdir -p "${2:?output directory}"
output=$(cd "$2" && pwd)

checksum() {
	shasum -a 256 "$1" | cut -d ' ' -f 1
}

fetch_sources() {
	local digest archive url temporary
	while read -r digest archive url; do
		if [[ ! -f "$output/$archive" ]]; then
			temporary=$(mktemp "$output/.${archive}.XXXXXXXX")
			if ! curl --proto '=https' --tlsv1.2 -fsSL --retry 2 "$url" -o "$temporary" ||
				[[ $(checksum "$temporary") != "$digest" ]]; then
				unlink "$temporary"
				printf 'Download or SHA-256 verification failed for %s\n' "$archive" >&2
				return 1
			fi
			mv "$temporary" "$output/$archive"
		fi
		if [[ $(checksum "$output/$archive") != "$digest" ]]; then
			printf 'SHA-256 mismatch for %s\n' "$output/$archive" >&2
			return 1
		fi
	done < "$release/media-sources.tsv"
}

case "$action" in
fetch) fetch_sources; exit ;;
source)
	fetch_sources
	archives=()
	while read -r _ archive _; do archives+=("$archive"); done < "$release/media-sources.tsv"
	tar -czf "$output/onepage-office-media-source.tar.gz" \
		-C "$output" "${archives[@]}" -C "$release" media-sources.tsv media-runtime.sh media-notices.txt
	exit
	;;
build) ;;
*) printf 'Unknown media runtime action: %s\n' "$action" >&2; exit 2 ;;
esac

target=${3:?expected OS/architecture}
platform=${target%/*}
architecture=${target#*/}
case "$architecture" in
amd64) cpu=x86_64 ;;
arm64) cpu=aarch64 ;;
*) printf 'Unsupported media architecture: %s\n' "$architecture" >&2; exit 2 ;;
esac

# One prefix per target keeps pkg-config from mixing host and target libraries.
runtime="$output/$platform-$architecture"
if [[ -d "$runtime" ]]; then
	printf 'Runtime already exists at %s. Use a fresh build directory.\n' "$runtime" >&2
	exit 1
fi
sources="$output/sources"
"$release/media-runtime.sh" fetch "$sources"
work=$(mktemp -d "$output/.media-$platform-$architecture.XXXXXXXX")
cleanup() {
	local status=$?
	if [[ "$status" != 0 && -f "$work/src/ffmpeg-6.1.7/ffbuild/config.log" ]]; then
		cp "$work/src/ffmpeg-6.1.7/ffbuild/config.log" "$output/$platform-$architecture-ffmpeg-config.log"
	fi
	rm -rf "$work"
}
trap cleanup EXIT
prefix="$work/prefix"
mkdir "$work/src" "$work/runtime"
while read -r _ archive _; do
	tar -xf "$sources/$archive" -C "$work/src"
done < "$release/media-sources.tsv"

export PKG_CONFIG_PATH=
export PKG_CONFIG_LIBDIR="$prefix/lib/pkgconfig"
jobs=${ONEPAGE_MEDIA_JOBS:-4}
meson_host=()
ffmpeg_host=()
mpv_options=(-Dplain-gl=enabled)
freetype_options=()
case "$platform" in
darwin)
	mac_arch=$cpu
	[[ "$architecture" != arm64 ]] || mac_arch=arm64
	cc=/usr/bin/clang
	cxx=/usr/bin/clang++
	export MACOSX_DEPLOYMENT_TARGET=11.0
	ffmpeg_host+=(--target-os=darwin "--arch=$cpu" "--cc=$cc" "--cxx=$cxx" --enable-cross-compile
		"--extra-cflags=-arch $mac_arch -Wno-error=incompatible-function-pointer-types"
		"--extra-ldflags=-arch $mac_arch -Wl,-headerpad_max_install_names" --install-name-dir=@rpath
		--enable-avfoundation --enable-pthreads --enable-indev=avfoundation)
	mpv_options+=(-Dcoreaudio=enabled)
	system=darwin
	;;
windows)
	triple="$cpu-w64-mingw32"
	cc="$triple-clang"
	cxx="$triple-clang++"
	command -v "$cc" >/dev/null
	ffmpeg_host+=(--target-os=mingw32 "--arch=$cpu" "--cross-prefix=$triple-" "--cc=$cc" "--cxx=$cxx"
		--enable-cross-compile --disable-pthreads --enable-w32threads --enable-indev=dshow)
	freetype_options+=(-Dzlib=internal)
	# The embedded player falls back to libmpv's software renderer with this build.
	mpv_options+=(-Dwasapi=enabled -Dd3d11=disabled -Dgl-win32=enabled -Dgl-dxinterop=enabled -Dwin32-internal-pthreads=enabled)
	system=windows
	;;
linux)
	[[ $(uname -s) == Linux && $(uname -m) == "$cpu" ]] || {
		printf 'Build %s on a native Linux %s runner.\n' "$target" "$cpu" >&2
		exit 1
	}
	PKG_CONFIG_LIBDIR="$prefix/lib/pkgconfig:$(pkg-config --variable=pc_path pkg-config)"
	ffmpeg_host+=(--enable-libpulse --enable-pthreads --enable-indev=pulse)
	mpv_options+=(-Dpulse=enabled)
	;;
*) printf 'Unsupported media target: %s\n' "$target" >&2; exit 2 ;;
esac

if [[ "$platform" != linux ]]; then
	{
		printf "[binaries]\nc = '%s'\ncpp = '%s'\npkg-config = 'pkg-config'\n" "$cc" "$cxx"
		if [[ "$platform" == windows ]]; then
			printf "ar = '%s-ar'\nstrip = '%s-strip'\nwindres = '%s-windres'\n" "$triple" "$triple" "$triple"
		fi
		printf "\n[host_machine]\nsystem = '%s'\ncpu_family = '%s'\ncpu = '%s'\nendian = 'little'\n" "$system" "$cpu" "$cpu"
		if [[ "$platform" == darwin ]]; then
			printf "\n[built-in options]\nc_args = ['-arch', '%s']\ncpp_args = ['-arch', '%s']\nc_link_args = ['-arch', '%s', '-Wl,-headerpad_max_install_names']\ncpp_link_args = ['-arch', '%s', '-Wl,-headerpad_max_install_names']\n" \
				"$mac_arch" "$mac_arch" "$mac_arch" "$mac_arch"
		fi
	} > "$work/target.ini"
	meson_host=(--cross-file "$work/target.ini")
fi

build_meson() {
	local source=$1
	shift
	meson setup "$work/$source-build" "$work/src/$source" --prefix "$prefix" --libdir lib \
		--buildtype release --wrap-mode nodownload --auto-features disabled ${meson_host[@]+"${meson_host[@]}"} "$@"
	meson compile -C "$work/$source-build" -j "$jobs"
	meson install -C "$work/$source-build" --no-rebuild
}

(
	cd "$work/src/ffmpeg-6.1.7"
	./configure --prefix="$prefix" --disable-gpl --disable-nonfree --disable-version3 --disable-autodetect \
		--disable-static --enable-shared --disable-doc --disable-debug --disable-ffplay --disable-ffprobe \
		--disable-network --disable-everything --enable-ffmpeg \
		--enable-protocol=file,pipe \
		--enable-demuxer=aac,aiff,asf,avi,concat,flac,matroska,mov,mp3,mpegps,mpegts,ogg,rawvideo,wav \
		--enable-muxer=mp4,null,wav \
		--enable-decoder=aac,ac3,alac,av1,flac,h264,hevc,mp2,mp3,mpeg1video,mpeg2video,mpeg4,opus,pcm_f32le,pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,rawvideo,vorbis,vp8,vp9,wmav1,wmav2,wmv1,wmv2,wmv3,wrapped_avframe \
		--enable-encoder=aac,mpeg4,pcm_s16le,wrapped_avframe \
		--enable-parser=aac,ac3,av1,flac,h264,hevc,mpeg4video,mpegaudio,opus,vorbis,vp8,vp9 \
		--enable-filter=amix,anull,anullsrc,apad,aresample,aformat,color,format,null,overlay,scale,setsar,setpts,sine,trim,atrim,volumedetect \
		--enable-indev=lavfi "${ffmpeg_host[@]}"
	for symbol in CONFIG_GPL CONFIG_NONFREE CONFIG_VERSION3; do
		grep -qx "#define $symbol 0" config.h
	done
	for symbol in AAC_ENCODER MPEG4_ENCODER PCM_S16LE_ENCODER; do
		grep -qx "#define CONFIG_$symbol 1" config_components.h
	done
	case "$platform" in darwin) input=AVFOUNDATION ;; windows) input=DSHOW ;; linux) input=PULSE ;; esac
	grep -qx "#define CONFIG_${input}_INDEV 1" config_components.h
	make -j "$jobs"
	make install
)

build_meson freetype-VER-2-14-3 -Ddefault_library=static -Dtests=disabled ${freetype_options[@]+"${freetype_options[@]}"}
build_meson harfbuzz-10.4.0 -Ddefault_library=static -Dfreetype=enabled -Dtests=disabled -Dutilities=disabled
build_meson fribidi-1.0.16 -Ddefault_library=shared -Ddocs=false -Dbin=false -Dtests=false
build_meson libass-0.17.4 -Ddefault_library=static -Drequire-system-font-provider=false

if [[ "$platform" == darwin ]]; then
	# mpv 0.36 builds the CoreAudio string helpers only with its standalone
	# Cocoa UI. Include that C source for the embedded CoreAudio output too.
	python3 - "$work/src/mpv-0.36.0/meson.build" <<'PYMPV'
from pathlib import Path
import sys
path = Path(sys.argv[1])
text = path.read_text()
anchor = "if features['coreaudio']\n    dependencies += coreaudio\n"
addition = "    if not features['cocoa']\n        sources += files('osdep/apple_utils.c')\n    endif\n"
if text.count(anchor) != 1:
    raise SystemExit("mpv CoreAudio build definition changed")
path.write_text(text.replace(anchor, anchor + addition))
PYMPV
fi
if [[ "$platform" == windows ]]; then
	# Current MinGW ksmedia.h uses these wave tags before mmreg.h defines them.
	python3 - "$work/src/mpv-0.36.0/audio/out/ao_wasapi_utils.c" <<'PYWASAPI'
from pathlib import Path
import sys

path = Path(sys.argv[1])
source = path.read_text()
header = "#include <ksmedia.h>\n"
if source.count(header) != 1:
    raise SystemExit("mpv WASAPI headers changed")
tags = """#ifndef WAVE_FORMAT_DOLBY_AC3_SPDIF
#define WAVE_FORMAT_DOLBY_AC3_SPDIF 0x0092
#endif
#ifndef WAVE_FORMAT_DTS
#define WAVE_FORMAT_DTS 0x0008
#endif
"""
path.write_text(source.replace(header, tags + header))
PYWASAPI
	# MinGW's ARM64 MemoryBarrier is a function-like macro with the same
	# name as the OpenGL function pointer. Parentheses prevent expansion.
	python3 - "$work/src/mpv-0.36.0/video/out/opengl/ra_gl.c" <<'PYGL'
from pathlib import Path
import sys

path = Path(sys.argv[1])
source = path.read_text()
if source.count("gl->MemoryBarrier(") != 2:
    raise SystemExit("mpv OpenGL barrier calls changed")
path.write_text(source.replace("gl->MemoryBarrier(", "(gl->MemoryBarrier)("))
PYGL
fi
build_meson mpv-0.36.0 -Dgpl=false -Dlibmpv=true -Dcplayer=false -Dlua=disabled -Dgl=enabled \
	-Dbuild-date=false "${mpv_options[@]}"
grep -Eq '^[[:space:]]*#define HAVE_GPL 0$' "$work/mpv-0.36.0-build/config.h"

bin="$work/runtime"
case "$platform" in
darwin)
	install -m 755 "$prefix/bin/ffmpeg" "$bin/ffmpeg"
	for lib in "$prefix/lib/"*.dylib; do
		[[ ! -L "$lib" ]] || continue
		id=$(otool -D "$lib" | sed -n '2p')
		name=${id##*/}
		install -m 755 "$lib" "$bin/$name"
	done
	test -f "$bin/libmpv.2.dylib"
	if nm -um "$bin/libmpv.2.dylib" | grep 'dynamically looked up'; then
		printf '%s\n' 'libmpv has unresolved Mach-O symbols' >&2
		exit 1
	fi
	;;
windows)
	install -m 755 "$prefix/bin/ffmpeg.exe" "$bin/ffmpeg.exe"
	for lib in "$prefix/bin/"*.dll; do install -m 755 "$lib" "$bin/$(basename "$lib")"; done
	test -f "$bin/libmpv-2.dll"
	;;
linux)
	install -m 755 "$prefix/bin/ffmpeg" "$bin/ffmpeg"
	for lib in "$prefix/lib/"*.so.*; do
		if [[ $(basename "$lib") =~ \.so\.[0-9]+$ ]]; then
			install -m 755 "$lib" "$bin/$(basename "$lib")"
		fi
	done
	test -f "$bin/libmpv.so.2"
	for elf in "$bin/ffmpeg" "$bin/"*.so.*; do
		patchelf --set-rpath "\$ORIGIN" "$elf"
	done
	;;
esac

mkdir "$bin/licenses"
license="$bin/licenses"
install -m 644 "$release/media-notices.txt" "$license/OnePage Office-media.txt"
install -m 644 "$work/src/ffmpeg-6.1.7/COPYING.LGPLv2.1" "$license/FFmpeg-LGPL-2.1.txt"
install -m 644 "$work/src/mpv-0.36.0/Copyright" "$license/mpv-Copyright.txt"
install -m 644 "$work/src/mpv-0.36.0/LICENSE.LGPL" "$license/mpv-LGPL.txt"
install -m 644 "$work/src/libass-0.17.4/COPYING" "$license/libass.txt"
install -m 644 "$work/src/freetype-VER-2-14-3/docs/FTL.TXT" "$license/FreeType.txt"
install -m 644 "$work/src/harfbuzz-10.4.0/COPYING" "$license/HarfBuzz.txt"
install -m 644 "$work/src/fribidi-1.0.16/COPYING" "$license/FriBidi.txt"
mv "$bin" "$runtime"
