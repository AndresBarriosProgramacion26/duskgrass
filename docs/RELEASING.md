# How a release is made

## Numbers and channels
- Versions are `v0.MINOR.PATCH`. Every release gets a new number. While it is a beta, the release is marked as a pre-release on GitHub; the number carries no word such as `-beta`.
- There is one channel. Duskgrass says when a newer release is out and installs nothing by itself.

## Steps
1. Run the gate on the commit to be released: `sh release/gate.sh <commit> <empty folder> <version> <owner/name> <private words>`. It makes the public copy, searches it for private words, runs the tests, checks the libraries for known holes, and builds twice to see that the same source gives the same file.
2. Run the Windows tests on a test machine: clean install, update from the last release, removal, and the fall-back to the last good build.
3. Go through the list below.
4. Tag the public repository. The release workflow builds the download, records its provenance and leaves a draft.
5. A person writes the notes (what changed, what is known to be broken, what was tried on a real PC) and publishes the draft.

## Holds a release back
- Installing, updating or removing fails, or removal leaves part of Windows changed.
- A broken build leaves the person without a taskbar, a desktop or a way back.
- A person's file is lost or changed without their yes.
- Something leaves the PC, is deleted, sent, bought or installed without the question that should come first.
- It gets in the way of a game or an anti-cheat.
- A known hole in a library that the program reaches.
- A licence text is missing from the release.

Anything else can ship if the notes say it where a person would notice.

## Before the first public release
- On GitHub: two-step sign-in, private vulnerability reporting on, `main` protected against direct pushes and deletion.
- Turn on Actions in the public repository and see the checks pass there once.

## A bad release
Turn it back into a draft, so that nobody new gets it, and publish a fixed one with a higher number. People who have it are told of the newer one; say in its notes what was wrong.

## Checking a download
`SHA256SUMS.txt` lists each file's SHA-256. `gh attestation verify Duskgrass-Setup.exe --repo <owner/name>` shows that GitHub built it from this repository. It is not code signed, which is why Windows warns.
