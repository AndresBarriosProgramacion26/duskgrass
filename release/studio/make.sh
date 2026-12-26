#!/bin/sh
# Makes "Lost: one evening", wide and vertical, with a clip and covers. sh release/studio/make.sh <work folder>
# Needs ffmpeg, Python with numpy and Pillow, and Node with Playwright. Allow half an hour without a graphics card.
set -e
mkdir -p "$1"; work=$(cd "$1" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
cd "$here/../.."
python3 -I "$here/capture.py" "$work" flower type list
python3 -I "$here/story/prep.py" "$work"
for shape in tall wide; do
  node "$here/story/film.js" "$work" "$shape"
  python3 -I "$here/sound.py" "$work/$shape.wav" "$work/story-$shape.json"
  ffmpeg -v error -y -framerate 30 -i "$work/story-$shape/%04d.jpg" -i "$work/$shape.wav" -c:v libx264 -preset medium -crf 22 \
    -pix_fmt yuv420p -af loudnorm=I=-14:TP=-1.5:LRA=11 -ar 48000 -c:a aac -b:a 192k -shortest -movflags +faststart "$work/duskgrass-$shape.mp4"
  ffmpeg -v error -y -ss 3 -to 9.5 -i "$work/duskgrass-$shape.mp4" -c:v libx264 -crf 22 -c:a aac "$work/clip-cross-it-off-$shape.mp4"
  ffmpeg -v error -y -ss 2 -i "$work/duskgrass-$shape.mp4" -frames:v 1 -q:v 2 "$work/cover-$shape.jpg"
done
echo "Now watch both films from start to end."
