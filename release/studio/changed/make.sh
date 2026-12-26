#!/bin/sh
# Makes the 60 second "what changed" clip, wide and vertical. sh release/studio/changed/make.sh <work folder>
# Needs ffmpeg, Python with numpy, and Node with Playwright.
set -e
mkdir -p "$1"; work=$(cd "$1" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
cd "$here/../../.."
export NODE_PATH="${NODE_PATH:-$(npm root -g)}"
python3 -I "$here/capture.py" "$work"
python3 -I "$here/capture.py" "$work/tall" tall
for shape in wide tall; do
  node "$here/clip.js" "$work" "$shape"
  python3 -I "$here/../sound.py" "$work/$shape.wav" "$work/clip-$shape.json"
  ffmpeg -v error -y -framerate 30 -i "$work/clip-$shape/%04d.jpg" -i "$work/$shape.wav" -c:v libx264 -preset medium -crf 22 \
    -pix_fmt yuv420p -af loudnorm=I=-14:TP=-1.5:LRA=11 -ar 48000 -c:a aac -b:a 192k -shortest -movflags +faststart "$work/what-changed-$shape.mp4"
done
echo "Now watch both from start to end."
