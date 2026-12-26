#!/bin/sh
# Makes a folder that runs the simulated days on a Windows machine without internet, Go or Node: sh test/days-pack.sh <new folder>
# Copy it into a test machine and run days.cmd there, signed in. It is for a machine to throw away, never the person's own PC.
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
# Amazon's MASSIVE set of real requests, CC BY 4.0: fetched, checked, never committed
curl -fsS https://amazon-massive-nlu-dataset.s3.amazonaws.com/amazon-massive-dataset-1.1.tar.gz -o "$get/massive.tar.gz"
echo "4cba5faa11c71437928e17cb1b9b3d8b8e727e7ea363a3a9a8045e19c0491577  $get/massive.tar.gz" | sha256sum -c - >/dev/null
tar -xzf "$get/massive.tar.gz" -C "$get" 1.1/data/en-US.jsonl; cp "$get/1.1/data/en-US.jsonl" "$out/en-US.jsonl"
mkdir -p "$out/test" "$out/me" "$out/results"; cp test/days.js "$out/test/"; cp -r me/sample "$out/me/"
git rev-parse HEAD > "$out/version.txt"
printf '@echo off\r\ncd /d "%%~dp0"\r\nset MASSIVE=en-US.jsonl\r\nset OUT=results\r\nnode.exe test\\days.js Duskgrass-try.exe --test-machine --stand=stand.exe > days.log 2>&1\r\ntype days.log\r\n' > "$out/days.cmd"
echo "$out is ready: $(du -sh "$out" | cut -f1)"
