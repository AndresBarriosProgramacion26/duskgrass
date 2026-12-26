package chain

import "testing"

func TestGateAsksWhenTheWordsDoNot(t *testing.T) {
	step := func(a, n string) []Step { return []Step{{Action: a, Name: n}} }
	for _, c := range []struct {
		said string
		s    []Step
		want Verdict
	}{
		// what the first trace found running at once
		{"next", step("mode", "Work"), Ask},
		{"stop start the juice", step("mode", "Work"), Ask},
		{"please change the light colors to red", step("mode", "Gaming"), Ask},
		{"i occasionally pay attention", step("remind", "i occasionally pay attention"), Ask},
		{"remove the alarm for tomorrow", step("remind", "remove the alarm for tomorrow"), Ask},
		{"can you lower the lights", step("screen", "dimmer"), Ask},
		{"play a game with me", step("game", "Counter-Strike 2"), Ask},
		{"the song in background is cool", step("app", "Spotify"), Ask},
		{"add podcast favorites to playlist and start", step("volume", "50"), Ask},
		// ordinary requests
		{"open spotify", step("app", "Spotify"), Go},
		{"spotify please", step("app", "Spotify"), Go},
		{"play some music", step("app", "Spotify"), Go},
		{"start counter strike", step("game", "Counter-Strike 2"), Go},
		{"gaming mode", step("mode", "Gaming"), Go},
		{"switch to work", step("mode", "Work"), Go},
		{"louder", step("volume", "50"), Go},
		{"set the volume to 30", step("volume", "30"), Go},
		{"turn it down", step("volume", "30"), Go},
		{"mute", step("mute", ""), Go},
		{"make the screen brighter", step("screen", "brighter"), Go},
		{"dimmer", step("screen", "dimmer"), Go},
		{"turn off bluetooth", step("bluetooth", "off"), Go},
		{"keep the pc awake for an hour", step("awake", "60"), Go},
		{"do not disturb for 30 minutes", step("quiet", "30"), Go},
		{"remind me to call mum at 6", step("remind", "remind me to call mum at 6"), Go},
		{"close blender", step("close-program", "Blender"), Go},
		{"lock the pc", step("lock", ""), Go},
		{"what is waiting for me", step("page", "waiting"), Go},
	} {
		if got := Gate(c.said, c.s)[0]; got != c.want {
			t.Errorf("%q %v: %d, not %d", c.said, c.s[0], got, c.want)
		}
	}
	if Gate("a little more", step("volume", "60"), Step{Action: "volume", Name: "50"})[0] != Go {
		t.Error("going on from the step before was asked about")
	}
	if Gate("a little more", step("mode", "Work"), Step{Action: "volume", Name: "50"})[0] != Ask {
		t.Error("going on changed to something else")
	}
}

func TestGateOnWordsNearAChange(t *testing.T) {
	for said, s := range map[string]Step{
		"get rid of audacity":      {Action: "app", Name: "Audacity"},
		"what's on my calendar":    {Action: "remind", Name: "what's on my calendar"},
		"show me photos of work":   {Action: "mode", Name: "Work"},
		"turn on the music":        {Action: "volume", Name: "50"},
		"search for cats":          {Action: "session", Name: "cats"},
		"don't open spotify":       {Action: "app", Name: "Spotify"},
		"i like the sound of that": {Action: "volume", Name: "60"},
		"what a beautiful screen":  {Action: "screen", Name: "brighter"},
	} {
		if Gate(said, []Step{s})[0] != Ask {
			t.Error("ran unasked:", said, s)
		}
	}
}

func TestAStepWithNoRuleIsAsked(t *testing.T) {
	if Gate("do the new thing", []Step{{Action: "something-new"}})[0] != Ask {
		t.Error("it ran on a guess")
	}
}

func TestMusicAndWindows(t *testing.T) {
	for said, s := range map[string]Step{
		"play some music": {Action: "music-play", Name: "everything"}, "pause": {Action: "music-pause"},
		"skip this song": {Action: "music-next"}, "next track": {Action: "music-next"}, "stop the music": {Action: "music-stop"},
		"previous song": {Action: "music-previous"}, "put my windows back the way work has them": {Action: "layout", Name: "work"},
		"remember these windows as study": {Action: "layout-keep", Name: "study"}, "free the model from memory": {Action: "ollama-free", Name: "qwen"},
		"connect the server drive": {Action: "vps-connect"}, "open maps on my phone": {Action: "phone", Name: "maps"},
	} {
		if Gate(said, []Step{s})[0] != Go {
			t.Error("asked about", said)
		}
	}
	for said, a := range map[string]string{"next": "music-next", "stop start the juice": "music-stop", "the song in background is cool": "music-play", "i like these windows": "layout"} {
		if Gate(said, []Step{{Action: a, Name: "everything"}})[0] != Ask {
			t.Error("ran unasked", a, "for", said)
		}
	}
}

func TestAnAnswerIsNeverAskedAbout(t *testing.T) {
	for _, a := range []string{"answer", "none", "page", "show", "skill"} {
		if Gate("what is 18% of 2450", []Step{{Action: a}})[0] != Go {
			t.Error("asked before", a)
		}
	}
}

func TestPlayAndDiaryWords(t *testing.T) {
	music, note := Step{Action: "app", Name: "Spotify"}, Step{Action: "remind"}
	for said, s := range map[string]Step{"play the beatles": music, "hey olly play poker face": music, "let's play hits on the radio": music,
		"set me a meeting on friday at ten": note, "start next podcast": music, "i want to hear some chopin": music, "someone play the radio": music, "radio on": music, "replay my last podcast": music, "i would like to listen to jazz": music,
		"alert me the day before the exam": note, "set sam's birthday for the third of june": note, "add lunch meetings every day this week": note, "please skip to the next podcast episode": music, "show me podcasts": music,
		"schedule a meeting with accounting on friday at two": note, "i need you to get me up at six": note, "the ninth of may is polling day please set it": note} {
		if Gate(said, []Step{s})[0] != Go {
			t.Error("asked about", said)
		}
	}
	for said, s := range map[string]Step{"play a game with me": music, "play that video": music, "do not play anything": music, "set it": note, "cancel the meeting on friday": note, "i like this podcast": music, "i want to hear about the election": music, "i wish you could hear this": music, "is the radio still broken": music, "how many meetings did i have": note, "what is on my schedule": note} {
		if Gate(said, []Step{s})[0] != Ask {
			t.Error("ran unasked", said)
		}
	}
}

// The kinds of words that ran a change nobody asked for: a room that is not the screen, "open up" read as louder,
// and "make" of something that is no file.
func TestWordsThatOnlySoundLikeAChange(t *testing.T) {
	for said, s := range map[string]Step{
		"can you brighten up the bedroom": {Action: "screen", Name: "brighter"}, "more brightness in the kitchen please": {Action: "screen", Name: "brighter"},
		"open up some songs": {Action: "volume", Name: "40"}, "set up the music for dinner": {Action: "volume", Name: "40"},
		"make a list of party songs": {Action: "make", Name: "list"}, "create a shopping plan": {Action: "make", Name: "plan"},
	} {
		if Gate(said, []Step{s})[0] != Ask {
			t.Error("ran unasked", s.Action, "for", said)
		}
	}
	for said, s := range map[string]Step{
		"turn the screen brightness up in this room": {Action: "screen", Name: "brighter"}, "turn up the music": {Action: "volume", Name: "60"},
		"make these smaller": {Action: "make"}, "convert the video to mp3": {Action: "make"}, "join them into one pdf": {Action: "make"},
	} {
		if Gate(said, []Step{s})[0] != Go {
			t.Error("asked about", said)
		}
	}
}

func TestCancellingAddsNothingAndAColourIsNoPicture(t *testing.T) {
	for said, s := range map[string]Step{
		"disable the alarm for three": {Action: "remind"}, "dismiss my reminder for noon": {Action: "remind"},
		"make the bedroom green": {Action: "draw", Name: "green bedroom"}, "make it warmer in here": {Action: "draw", Name: "warm"},
	} {
		if Gate(said, []Step{s})[0] != Ask {
			t.Error("ran unasked", s.Action, "for", said)
		}
	}
	for _, said := range []string{"draw a cat", "make me a logo for the shop", "create a wallpaper of hills"} {
		if Gate(said, []Step{{Action: "draw"}})[0] != Go {
			t.Error("asked about", said)
		}
	}
}
