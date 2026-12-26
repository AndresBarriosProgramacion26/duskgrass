//go:build windows

package main

/* Every sound Duskgrass makes has something to see with it: the same words, on the bar and on the page, for a few seconds. */

// showWords shows words where the person looks; main sets it.
var showWords = func(string) {}

// chime makes one of Windows' own sounds and says what it was for.
func chime(sound uintptr, words string) {
	showWords(words)
	call(user32.NewProc("MessageBeep"), sound)
}
