#!/bin/sh
# Builds the speech engine for dictation into hearkit/files, where the next `go build` of Duskgrass picks it up.
# Needs Go, curl and a mingw-w64 compiler (on Debian or Ubuntu: gcc-mingw-w64-x86-64).
#   sh hear/build.sh
#
# The DLLs are sherpa-onnx's own release built WITHOUT text to speech. The one in the Go module has text to speech in it,
# and with that eSpeak NG, which is GPL-3.0: it must not be shipped in Duskgrass.
set -eu
cd "$(dirname "$0")"
out=$(cd ../hearkit/files && pwd)
cache=${HEAR_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/duskgrass-hear}
mkdir -p "$cache"
# get <file> <sha256> <address>: downloads it once, and refuses anything but the file that was looked at
get() {
	[ -f "$cache/$1" ] || { curl -fsSL --retry 3 -o "$cache/$1.part" "$3" && mv "$cache/$1.part" "$cache/$1"; }
	echo "$2  $cache/$1" | sha256sum -c --quiet - || { rm -f "$cache/$1"; echo "$1 is not the file this was written for"; exit 1; }
}
name=sherpa-onnx-v1.13.4-win-x64-shared-MT-Release-no-tts-lib
get $name.tar.bz2 9fd2bdb7fca85120e1e2099acb775c0079bdc1cd4c8d3de9a9eaee86394eb83e \
	https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.4/$name.tar.bz2
ort=https://raw.githubusercontent.com/microsoft/onnxruntime/v1.27.0
get onnxruntime-LICENSE 2f07c72751aed99790b8a4869cf2311df85a860b22ded05fa22803587a48922c $ort/LICENSE
get onnxruntime-ThirdPartyNotices 0e07b95f3a8d6230037707c5c4a2b554d12c4cb67369669ac255635528ffcee2 $ort/ThirdPartyNotices.txt

work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
tar -xjf "$cache/$name.tar.bz2" -C "$work"
lib=$work/$name/lib
# no time stamp in the program, so that the same source gives the same Duskgrass.exe
CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc CGO_LDFLAGS="-L$lib" GOOS=windows GOARCH=amd64 \
	go build -trimpath -buildvcs=false -ldflags "-H windowsgui -buildid= -extldflags=-Wl,--no-insert-timestamp" -o "$work/Duskgrass-hear.exe" .
module=$(GOOS=windows GOARCH=amd64 go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-windows)
{ cat NOTICE
  printf '\n\n== Apache License 2.0 ==\n\n'; cat "$module/LICENSE"
  printf '\n\n== ONNX Runtime ==\n\n'; cat "$cache/onnxruntime-LICENSE" "$cache/onnxruntime-ThirdPartyNotices"
} > "$work/LICENSES.txt"
rm -f "$out"/*.gz
for f in "$work/Duskgrass-hear.exe" "$lib/onnxruntime.dll" "$lib/sherpa-onnx-c-api.dll" "$work/LICENSES.txt"; do
	gzip -9 -n -c "$f" > "$out/$(basename "$f").gz"
done
du -ch "$out"/*.gz | tail -1
