#!/bin/sh
# Makes a folder that walks the five workflows on a Windows machine without internet, Go or Node: sh test/five-pack.sh <new folder>
# Copy it into a test machine and run five.cmd there, signed in. It is for a machine to throw away, never the person's own PC.
set -eu
out=$(mkdir -p "$1" && cd "$1" && pwd); cd "$(dirname "$0")/.."
[ -z "$(ls -A "$out")" ] || { echo "$out is not empty"; exit 1; }
node=v22.12.0; zip=node-$node-win-x64.zip; get=$(mktemp -d); trap 'rm -rf "$get"' EXIT
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags '-H windowsgui' -o "$out/Duskgrass-try.exe" .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags '-H windowsgui' -o "$out/stand.exe" ./test/stand
curl -fsS "https://nodejs.org/dist/$node/$zip" -o "$get/$zip"
curl -fsS "https://nodejs.org/dist/$node/SHASUMS256.txt" | grep " $zip\$" | (cd "$get" && sha256sum -c - >/dev/null)
unzip -qj "$get/$zip" "*/node.exe" -d "$out"
npm install --silent --no-save --no-package-lock --prefix "$out" playwright-core@1.56.1
mkdir -p "$out/test" "$out/me" "$out/pictures"; cp test/five.js "$out/test/"; cp -r me/sample "$out/me/"
git rev-parse HEAD > "$out/version.txt"
printf '@echo off\r\ncd /d "%%~dp0"\r\nnode.exe test\\five.js Duskgrass-try.exe pictures --test-machine --stand=stand.exe > five.log 2>&1\r\ntype five.log\r\n' > "$out/five.cmd"
echo "$out is ready: $(du -sh "$out" | cut -f1)"
