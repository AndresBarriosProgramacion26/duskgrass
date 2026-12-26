package shop

// GameState says what Steam itself last noted about a game, from the StateFlags in its own list: nothing when it is up to date.
func GameState(flags uint64) string {
	const required, running, paused, started, downloading = 2, 256, 512, 1024, 1 << 20
	switch {
	case flags&paused != 0:
		return "An update is paused in Steam"
	case flags&(running|downloading) != 0:
		return "Steam is updating it now"
	case flags&(required|started) != 0:
		return "An update is waiting in Steam"
	}
	return ""
}
