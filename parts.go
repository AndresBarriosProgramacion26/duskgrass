//go:build windows

package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"field/learn"
	"field/tidy"
	"field/yes"
)

/* The parts that stand in for Windows' own programs. Each has its own file; this one connects them to Duskgrass. */

// questions holds the questions Duskgrass asks before anything that can't simply be taken back.
var questions = &yes.Desk{}

func (h *hub) startParts() {
	jobs.send = h.send
	startLater()
	stepsRecorded = func() bool { return h.keeps("history") }
	loadSteps()
	questions.Heard = heardAI
	changesAreNoted = func() bool { return h.keeps("changed") }
	go noted("changes", h.watchChanges)
	go noted("past", h.watchPast)
	go restarted("rules", "Your rules", h.watchRules)
	dictation.h = h
	go h.firstYear()
	go noted("helpers", tidyBehind)
	go h.copyFiles()
	startPieces()
	go restarted("awake", "Keeping the PC awake", holdAwake)
	go h.watchBroken()
	forgetSheet() // a copy left by a run that was cut short
	questions.Show = func(l []yes.Question) { h.send("asks", l) }
}

// partActions is what the parts add to the one list of actions.
func partActions() []action {
	return append(append(append(helperActions(), pieceActions()...), append(guestActions(), hostingActions()...)...), []action{
		{id: "change-back", private: true, level: asks, plan: changeBackPlan},
		{id: "question", do: func(*hub, string) error { ask(wmShow); return nil }}, // from the bar: Duskgrass comes forward with it
		{id: "make", words: "make a new file from the files the owner has chosen on the Files page, which is what these, them or this file mean: join into one PDF, convert to JPG, PNG, PDF, MP3, MP4, Word (docx), ODT, text, Excel, CSV, subtitles (SRT, VTT), 3D models (STL, OBJ, 3MF) and such, rotate, remove or take out pages, split, make pictures, videos or PDFs smaller (to a size in MB if one is named), resize pictures and videos, read the words in a scan, photo or screenshot, make a scan searchable, or add text to a PDF. Signing and passwords are only for the owner to ask on the Files page. It also works on the newest screenshot without a choice. Name is what the owner asked, such as turn these into one PDF, remove page 2 or read my last screenshot", private: true, do: (*hub).makeFrom},
		{id: "draw", words: "make a new picture from a description, such as a logo, an icon, a wallpaper or an illustration, with the picture model on this PC. Name is what it should show, in the owner's words", private: true, do: (*hub).drawPicture},
		getDrawing,
		getSpeech,
		{id: "download", words: "download a file from a web address. Name is the address exactly as the owner gave it, then a space and what to do with the file if the owner said so, such as to mp3 or put it in Business. It asks first", private: true, level: asks, plan: downloadPlan(true)},
		{id: "put-back", private: true, do: plain(putBack)},
		{id: "note-checked", private: true, level: asks, plan: tidyPlan(tidy.Checked)},
		{id: "note-retire", private: true, level: asks, plan: tidyPlan(tidy.Retire)},
		{id: "bin-forget", private: true, level: asks, plan: binPlan("forget")},
		{id: "bin-empty", words: "empty the recycle bin. It asks first", level: asks, plan: binPlan("empty")},
		{id: "close-program", words: "close a program that is open, name is the program", private: true, do: plain(closeProgram)},
		{id: "end-program", words: "end a program that is stuck or has no window, name is the program. It asks first", private: true, level: asks, plan: endPlan},
		{id: "finished", words: "write down something the owner says they have finished, as a flower in their year. Name is that thing in a few words", private: true, do: (*hub).finishedAction},
		{id: "not-finished", private: true, do: plain(notFinished)},
		{id: "year-forget", private: true, level: asks, plan: forgetYearPlan},
		{id: "earlier-forget", private: true, level: asks, plan: forgetPastPlan},
		{id: "show-program", private: true, do: plain(showProgram)},
		{id: "install", words: "install a new program, name is the program. It asks first", private: true, level: asks, plan: getPlan("install")},
		{id: "update", words: "update an installed program, name is the program. It asks first", private: true, level: asks, plan: getPlan("upgrade")},
		{id: "windows-update", words: "install one waiting Windows update or driver, name is its id from the Updates page. It asks first", private: true, level: asks, plan: windowsUpdatePlan},
		{id: "go-back", words: "take an update back, name is its id from the Updates page. It asks first", private: true, level: asks, plan: goBackPlan},
		{id: "versions-on", private: true, level: asks, plan: versionsPlan(true)}, // the page only, like the two below
		{id: "versions-off", private: true, level: asks, plan: versionsPlan(false)},
		{id: "file-back", private: true, level: asks, plan: fileBackPlan},
		{id: "remove", words: "remove an installed program from this PC, name is the program. It asks first", private: true, level: asks, plan: removePlan},
		{id: "program-volume", words: "how loud one program is, name is the program and a number from 0 to 100, such as Spotify 40", private: true, do: plain(setProgramVolume)},
		{id: "mic", words: "the microphone. Name is off, on, or how loud from 0 to 100", private: true, do: plain(setMic)},
		{id: "mic-use", private: true, do: plain(useMic)},
		{id: "protect", words: "turn on more of Windows' own virus and attack protection, when asked to make this PC safer. Name is empty. It asks first", private: true, level: asks, plan: protectPlan},
		{id: "protect-back", private: true, level: asks, plan: protectBackPlan}, // for the page only: it lowers protection
		{id: "net-safe", words: "make this PC safer on its network and Wi-Fi: encrypt address lookups and close old ways others nearby can trick it. Name is empty. It asks first", private: true, level: asks, plan: netPlan},
		{id: "net-safe-back", private: true, level: asks, plan: netBackPlan}, // for the page only: it lowers protection
		{id: "net-restart", words: "restart the network card, when the network or Wi-Fi is stuck. Name is empty. It asks first", private: true, level: asks, plan: restartNetPlan},
		{id: "net-forget-lookups", words: "forget looked-up addresses (flush DNS), when one site will not open. Name is empty", private: true, do: forgetLookups},
		{id: "lock", words: "lock the PC", do: plain(lockPC)},
		{id: "sleep", words: "put the PC to sleep now", do: plain(sleepPC)},
		{id: "restart", words: "restart the PC. It asks first", level: asks, plan: leavePlan("/r", "Restart the PC?", "Restart")},
		{id: "shut-down", words: "shut the PC down. It asks first", level: asks, plan: leavePlan("/s", "Shut the PC down?", "Shut down")},
		{id: "sign-out", words: "sign out of Windows. It asks first", level: asks, plan: leavePlan("/l", "Sign out?", "Sign out")},
		{id: "power", do: plain(setPower)},
		{id: "lighter-off", words: "switch off a part of Windows that Duskgrass does the work of, to free memory. Name is widgets, edge (Edge waiting in the background), index (Windows' file index) or reports (usage reports). It asks first", level: asks, plan: lighterPlan(true)},
		{id: "lighter-back", words: "bring back a part of Windows that Duskgrass switched off. Name is widgets, edge, index or reports. It asks first", level: asks, plan: lighterPlan(false)},
		{id: "picture", do: plain(setScreen)},
		{id: "awake", words: "stop the PC from going to sleep by itself. Name is on, off, a number of minutes such as 120, or until 18:00", do: plain(holdOn)},
		{id: "awake-screen", do: plain(holdScreen)}, // the page only: a lit screen is one that does not lock
		{id: "quiet", words: "quiet times, when notifications make no sound and show no banner. Name is on, off, a number of minutes such as 60, until 18:00, daily 22:00-07:00, or daily off", do: setQuiet},
		{id: "bluetooth", words: "turn Bluetooth on or off, name is on or off", do: plain(switchAir)},
		{id: "bluetooth-forget", private: true, level: asks, plan: forgetAirPlan},
		{id: "startup", private: true, do: plain(switchStart)},
		{id: "startup-off", words: "stop a program from starting with Windows, name is the program. It asks first", private: true, level: asks, plan: startPlan(false)},
		{id: "startup-on", words: "let a program start with Windows, name is the program. It asks first", private: true, level: asks, plan: startPlan(true)},
	}...)
}

// partPages tells the AI which pages the parts add, and what each is for.
const partPages = ", atlas (the map of everything: any program, service, setting or port and what depends on it), goback (what changed on this PC, who changed it and when, with a way to put it back; take back an update; bring back a file as it was before it was changed or deleted), skills (ways of working added from other AI tools), calendars (add or remove the owner's Google, Outlook or iCloud calendar), year (the owner's last year: how long each day was, and what they finished), running (what runs now, what makes the PC slow or hot, what is stuck, what starts with Windows), earlier (what slowed the PC earlier today or yesterday, and which program did it), programs (what is installed, how large it is, updates), " +
	"sound (volume, where it plays, Wi-Fi), world (news, conflicts, disasters and disease outbreaks around the world, on a map), netcheck (why the internet or Wi-Fi is slow or dropping, what is using it, which devices are on the network, whether this Wi-Fi is safe, whether another machine or printer can be reached), mixer (how loud each program is, the microphone), power (when the screen and the PC rest, the size and speed of the picture on each screen), wifi (joining a new Wi-Fi network), tune (mouse, keyboard, dark or light, window effects, Game Mode, Windows' adverts, time zone), mayuse (which programs may use the camera, the microphone and the location), bluetooth (connecting a new wireless device such as headphones, removing one), quiet (when notifications make no sound), lighter (parts of Windows that can be switched off to free memory, and brought back), space (what fills a drive: the largest folders and files), layouts (window layouts: save where the windows are and bring them back), sheet (questions about a spreadsheet, a CSV or an Excel file: totals, counts, shares), terminal (a command line on this PC or on the person's own server, typed by the person), bin (deleted files), copied (what was copied earlier, the clipboard, to paste it again), knowledge (the person's own notes and what is written in them: decisions, how things work, what waits to be tidied)"

func needsYes(id string) bool {
	return slices.ContainsFunc(actions, func(a action) bool { return a.id == id && a.level == asks })
}

// question shows what a would do. It runs once, after a yes to exactly that.
func (h *hub) question(by string, a action, name string, ai bool) error {
	q, run, err := a.plan(h, name)
	if err != nil {
		return err
	}
	q.AI = ai
	_, err = questions.Ask(q, func() error {
		err := run()
		a.logBy(by, name, err)
		if err == nil {
			ran.Yes(learn.Key{Action: a.id, Name: name}, time.Now())
		}
		return err
	})
	return err
}

func (h *hub) partRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	h.lookRoutes(mux, hidden, give)
	h.termRoutes(mux, hidden, give)
	writeRoutes(mux, hidden, give)
	h.archiveRoutes(mux, hidden)
	h.toolRoutes(mux, hidden)
	jobs.routes(mux)
	binRoutes(mux, hidden, give)
	runningRoutes(mux, hidden, give)
	protectRoutes(mux, hidden, give)
	netRoutes(mux, hidden, give)
	netcheckRoutes(mux, hidden, give)
	pastRoutes(mux, hidden, give)
	h.yearRoutes(mux, hidden, give)
	programRoutes(mux, hidden, give)
	windowsUpdateRoutes(mux, hidden, give)
	goBackRoutes(mux, hidden, give)
	h.changeRoutes(mux, hidden, give)
	h.boxRoutes(mux, hidden, give)
	h.testRoutes(mux, hidden, give)
	h.atlasRoutes(mux, hidden, give)
	h.fileHistoryRoutes(mux, hidden, give)
	iconRoutes(mux, hidden)
	mixerRoutes(mux, hidden, give)
	wifiRoutes(mux, hidden, give)
	powerRoutes(mux, give)
	lighterRoutes(mux, give)
	quietRoutes(mux, give)
	faultRoutes(mux, hidden, give)
	clearedRoutes(mux, hidden, give)
	airRoutes(mux, hidden, give)
	helperRoutes(mux, hidden, give)
	h.pieceRoutes(mux, hidden, give)
	spaceRoutes(mux, hidden, give)
	sheetRoutes(mux, hidden, give)
	mux.HandleFunc("POST /answer", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			ID  string `json:"id"`
			Yes bool   `json:"yes"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if err := questions.Answer(b.ID, b.Yes); err != nil {
			http.Error(w, err.Error(), 422)
		}
	})
}
