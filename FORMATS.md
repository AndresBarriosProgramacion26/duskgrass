# What Duskgrass opens and converts

"Open" means shown on the Files page without another program. Conversions always make a new file; the original stays.
"Built in" needs nothing installed. FFmpeg (LGPL/GPL), LibreOffice (MPL 2.0) and Tesseract (Apache 2.0) are used only
if they are on the PC, run without a window and only while they work. You are asked before any of them is installed.

## Documents and e-books

| Files | Open | Convert to | What is lost |
|---|---|---|---|
| PDF | yes, built in | Word, ODT, text (LibreOffice); join, split, turn, lock, sign, shrink (built in) | Out to Word the layout is rebuilt by guesswork and often shifts. Text in a PDF can't be edited in place |
| DOCX | words only | PDF, ODT, text (LibreOffice) | Fonts the PC lacks are replaced |
| DOC, RTF, ODT, TXT | RTF, ODT, TXT: words | PDF, Word, ODT, text (LibreOffice) | As above; plain text loses all layout |
| XLSX, ODS, CSV | first sheet | Excel, ODS, CSV, PDF (LibreOffice) | CSV keeps one sheet and no formulas or styling |
| XLS | no | Excel, ODS, CSV, PDF (LibreOffice) | As above |
| PPTX, ODP | words, slide by slide | PDF (LibreOffice) | Animations and video |
| EPUB | words | not yet | Pictures and layout aren't shown. A book locked to its shop can't be opened |
| EML (saved mail) | headers, words, names of attachments | not yet | Attachments aren't opened from there |

## Pictures and design

| Files | Open | Convert to | What is lost |
|---|---|---|---|
| JPG, PNG, GIF, BMP, WEBP, AVIF, SVG | yes | JPG, PNG, PDF; WEBP and GIF with FFmpeg (AVIF and SVG: open only) | JPG has no see-through and loses a little each time |
| TIFF, HEIC (iPhone) | yes, built in | JPG, PNG, PDF | Camera notes such as place are left behind. 10-bit HEIC becomes 8-bit |
| Camera raw: DNG, CR2, CR3, NEF, ARW, ORF, RW2, RAF, PEF, SRW | the camera's own JPEG inside | JPG, PNG, PDF | Much: it is the camera's finished picture, not a development of the raw data, and sometimes smaller than the sensor |
| PSD, PSB | the flattened picture | JPG, PNG, PDF | All layers. A file saved without the flattened picture shows blank |
| Sketch, Figma (.fig), Krita, OpenRaster, XD | the preview saved inside | JPG, PNG | It is only a preview, often small |
| Illustrator (.ai) | yes, when saved PDF-compatible | no | |

## Sound, video, subtitles

| Files | Open | Convert to | What is lost |
|---|---|---|---|
| MP3, M4A, AAC, WAV, FLAC, OGG, Opus | plays | MP3, WAV, FLAC, M4A (FFmpeg) | MP3 and M4A lose quality; going back to WAV does not restore it |
| AIFF, AMR, WV, APE, AC3, MKA, CAF, WMA | no | the same four (FFmpeg) | |
| MP4, M4V, MOV, WEBM, MKV | plays, if Windows has the codec | MP4, WEBM, GIF, MP3 (FFmpeg) | To MP4 usually only rewraps, losing nothing. GIF loses colours, smoothness and sound |
| AVI, WMV, FLV, 3GP, TS, MTS, M2TS, MPG, OGV, VOB | no | MP4, MP3 and so on (FFmpeg) | Re-coding loses a little |
| SRT, VTT | as text | each other, built in | VTT styling is kept as written, which SRT players may show as text |

## Archives

| Files | Open and extract | Make |
|---|---|---|
| ZIP, 7z, RAR, TAR (.gz .bz2 .xz .zst), CBZ, CBR, JAR, APK | yes, built in | ZIP |

## 3D

| Files | Open | Convert to | What is lost |
|---|---|---|---|
| STL, OBJ, 3MF | a still picture, built in | STL, OBJ, 3MF, PNG | Colours, materials, textures and printer settings; only the shape is kept |

## Not supported

DWG and DXF (no dependable permissively licensed reader), STEP and IGES (needs OpenCASCADE, very large), FBX, GLB and
Blender files, MOBI and Kindle books (Calibre would do it: GPL 3 and a large install), Outlook .msg and .pst, making
RAR or 7z, making HEIC.

## Files from strangers

- Readers built into Duskgrass only take words or one picture. Nothing in a file is run, and nothing it links to is fetched.
- Each has limits on size, picture dimensions, triangle count and unpacked XML, and a damaged file ends in a message.
- FFmpeg may read local files only. LibreOffice runs with a throwaway profile with macros off and untrusted links blocked.
- A file made from a downloaded one is marked as downloaded too, so Windows still warns about it.
- Not done yet: the outside engines are not sandboxed. A flaw in FFmpeg or LibreOffice would run with your rights, so
  keep them updated.

## Size and licences

The formats added here are built in and add 0.44 MB to the program (36.58 to 37.02 MB). New libraries: gen2brain/h265
(MIT, HEIC) and oov/psd (MIT). HEVC, which HEIC uses, is covered by patents; that needs a look before a public release.
