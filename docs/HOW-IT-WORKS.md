# Duskgrass

Duskgrass is an AI-first OS for one PC: the day, the areas of life, the games, the machine and the modes in one place, on top of Windows' core and drivers. `Duskgrass.exe` opens it in a full-screen window; `Duskgrass.exe --wallpaper` (the switch keeps its old name) puts it under every window; `Duskgrass.exe --quit` closes either.

- With Start on the Windows key turned on, the Windows key and Win + X open Duskgrass's Start and machine menu (`winkey.go`). This takes a keyboard hook, which looks only at the Windows key, and X while it is held, and keeps nothing. While a game or an anti-cheat runs the hook is removed altogether, and Windows has its keys as before.
- This PC has Window layouts (`layouts.go`). Win + Shift + C copies the colour under the pointer (`colour.go`). One chosen file on Files can be sent to the phone by a code on the screen, after a yes, for 10 minutes and on this network only (`phone.go`, `beam\`, QR codes by rsc.io/qr, BSD). Up to 500 MB the file crosses the network locked and the phone opens it (`beam\page`, TweetNaCl.js, public domain).
- Win + Ctrl + T holds the front window above the others, or lets it go (`keys.go`). Screen and power has Stay awake, and the PC does not sleep by itself while a job runs (`awake.go`). This PC has What fills the disk (`space.go`). On Files, several chosen items can be renamed at once, and a rename, move or delete that fails names the program holding the file (`rename\`, `holder\`). Delete asks first, in one line, and Undo brings the files back.
- Settings has A lighter PC: parts of Windows whose job Duskgrass does, each with the memory it holds, a switch and a way back (`lighter.go`, package `lighter`). It uses only Windows' own switches, asks first, and writes down how things were in `data\lighter.json`. The switches are for the whole PC, so Duskgrass starts itself once more with an administrator's rights; that one can change nothing that is not on the list. Windows' core, drivers, security and updates are not on it, and a test keeps it so. `remove-everything.ps1` brings every part back first.
- Settings has Everyday settings and Camera and mic: the pages of Windows' own Settings that are used most, for mouse, keyboard, dark or light, window effects, adverts, Game Mode, the time zone, and which programs may use the camera, the microphone and the location (`tune.go`, package `tune`). They change only what belongs to the signed-in person. How each setting was is kept in `data\tune.json`, and Changes to this PC puts it back. Removing Duskgrass leaves them as you set them.
- Win + Alt + A copies a part of the screen and keeps it in Pictures, Screenshots; Win + Alt + X copies the words in it, read by the reader that comes with Windows (`grab.go`, package `grab`). Everyday settings can give it Print Screen, in place of the Snipping Tool. Nothing leaves the PC, and it does nothing while a game has the screen. A key that Windows or another program already holds cannot be taken: the program says so beside it and under Keys for each app.
- This PC has Go back (`web\goback.js`): updates that can be taken back, and earlier versions of the files in Documents and on the Desktop (`versions\`, `filehistory.go`). Versions are off until turned on there. Then each save leaves a packed copy in `data\versions`, at most 2 GB, never dropping a file's newest; files over 100 MB or only in a cloud drive are not kept. Work that was never saved can't be brought back.
- `Duskgrass.exe` serves the page to this PC only, reads what it shows, and opens what is chosen. It has a fixed list of things it can open (`act.go`).
- `data\day.json`, or a newer `My Drive\Duskgrass\day-<date>.json` from the morning brief, is the day: what needs attention, events and dates. `data\settings.json` keeps "Hide details". `data\webview` is the web view's own folder.
- The settings page can make it start with Windows (one value, `Duskgrass`, in the user's Run key). Apart from the parts of A lighter PC that you switch off and what you choose under Everyday settings and Camera and mic, it writes nothing else outside this folder. `remove-everything.ps1` lists how to take out Duskgrass and every part it runs; `-Go` does it. The brief's day files in `My Drive\Duskgrass` are not Duskgrass's own and stay.

- Finding files (`names`, `within`): every word as typed comes first. When that does not fill the list, names are also found written together or apart, one for many, by another word or short form (`cv`, `bill`), without accents, by the kind of file, by the month however the date is written or by a folder they are in, with words such as "the" passed over; only when nothing is found, with a mistyped letter or two. `go test -v -run Score ./names` scores it on made-up files (NDCG@10 and MRR@10, as Manticore's benchmark does).
- Your notes (`knowledge.go`, `web\knowledge.js`) finds, reads, asks and adds from the copy of the knowledge base on this PC; the AI on this PC answers. Marking a page as checked or retiring it happens on the server, after a yes (package `tidy`), and only when `data\me\server.json` has `"notes"`, the knowledge base's git folder below the home folder there. `"fixed"` in `areas.json` names folders whose pages are never changed. For the PC map, `GET /kb/map` (package `me`, `graph.go`) gives topics, notes and the links between them without their text, reading only files that changed; `?rev=` answers 204 when nothing did. A map opens a note with `go('area', 'knowledge', 'folder/name')`.
- It learns how it is used (`learn`, `learning.go`): what is likely to be opened next, offered when the empty box is pressed (guessed by one very small neural network, `learn/rank.go`, built from that list each time it is asked), and fixed functions: words, or several steps, the AI read the same way twice, and patterns such as “fire up …” it read the same way for three different names. Each asks once, and only a yes lets it run with no AI; one that fails goes back to the AI. All of it is counted on the PC, is listed with a way to remove each thing, and one switch in Settings turns it off. `snag: …` in the box puts a snag on the same list as the requests that did not work.
- An answer can be drawn as a small panel (`panel.go`, `web\blocks.js`). The AI only names blocks from the package `blocks` and fills in their words: no code or markup, button labels and this PC's readings are Duskgrass's own, and nothing in a panel made from file, note or web text can act. To try a model on it: `BLOCKS_MODEL=qwen3.5:9b go test ./blocks -run RealModel -v -timeout 2h`; `-run RealWants` scores whether it is asked to draw at the right times.

- Report a problem (`report`, `report.go`, `web/report.js`): a problem or an idea, made on this PC and shown whole, which leaves only when the person copies it. It holds their words (with links, addresses, paths, keys, long numbers and their own and the PC's names taken out), the build and Windows, and, if they choose, recent faults by their place in the code and the hardware by model. On the PC map a hill can be pressed to say where it went wrong; only the kind of part goes in. How Duskgrass is doing shows the same record: faults, slow moments, what gets used. A weekly usage summary of those counts is opt-in and off; it exists only in a build given `-ldflags "-X field/report.To=https://…"`, and none is yet. The receiver for it is `receiver/` (a Cloudflare Worker, checked by `sh receiver/test.sh`), not set up anywhere yet. A build given `-X field/report.Issues=https://github.com/<owner>/<name>/issues/new` also offers Copy and open GitHub.
- What isn't working (`notworking.go`, package `faults`, shown on "Waiting on you" by `web\rest.js`, with notifications and the morning brief): protection that is off, no internet, Google Drive or the AI on this PC gone quiet, notifications Windows refuses, a stuck program, full memory or a full disk. Each says what still works and since when, and can be set aside with Later (protection can't). The bar shows a count only when there is something. It looks twice a minute, not while a game is up, and keeps `data\faults.json`.
- Phases (`pcphase.go`, package `phase`): a game or full screen, a call (the microphone in use for half a minute) or a focus time. Meanwhile the bar does not count notifications, offers and finished jobs make no sound, and installs wait (with Now anyway). In a call or focus time Windows' banners are quieted too, unless its protection has something to say. What came is counted when it ends. Pictures and installs also wait while the AI on this PC has a job. No other program is touched. The switch is on Quiet times.
- **Alt + `** opens the wheel at the pointer: the keys of the program in front, the five workflows, what is copied, saved jobs, tools, what to open, the window and the modes (`wheel/`, `wheelpart.go`). Hold Alt, point and let go, or tap and then click or press 1 to 8. Press it while dragging files and the wheel takes the drop: convert, move (with Undo), send, give to Claude, zip (`wheeldrop.go`; `DUSKGRASS_DRAG=1` runs the real drag test, which moves the mouse). No hook; while a game or an anti-cheat runs there is no wheel and the key is handed back. If PowerToys Window Hopper is switched on it holds the same key, and the wheel says it has none.
- `pcmap\` is the PC map. `web\sky.js` works out the evening light and the moon; Settings has one switch, Small surprises (`plain`), that turns off everything that is only there to please. `devices.go` talks to `..\devices\devices.exe`, `options.go` is the settings page. The window uses go-webview2 (MIT).

- The world (`world\`, `worldpart.go`, `web\world.js`; on the first screen, in Start and from the PC map) is one map of news, official alerts and outbreaks, drawn as the PC map is. Every line says its source and time, and whether it is official, a news report or unconfirmed. It reads USGS, GDACS, NASA EONET, WHO, UN News, Global Voices, BBC, Al Jazeera and GDELT, and feeds you add by their https address, only while its page asks and never during a game. Each can be switched off. The sites see this PC's address, as when you visit them; nothing else of yours goes. Feed words are shown as plain text, no AI is given them, and no feed can reach this PC or the home network. BBC's and Al Jazeera's terms are for personal use and need a look before a public release. Coastlines are Natural Earth (public domain) as packed by world-atlas (ISC).
- `vitals\` keeps Duskgrass's own timings and errors by day in `data\health.json`, for 14 days: names from the code and counts, never a title, path, word or message. `web\health.js` reports where a page stalled or failed. Settings has a switch and a Clear.
- `year\` keeps one line for each day of the last year in `data\year.json`: the time somebody was at the PC and the names of what was finished. Nothing of what was open or typed. `myyear.go` feeds it and `web\year.js` draws it. The first time, the days before are filled in from Windows' System log, which says when the PC was on. Settings has a switch, and the page empties it.
- `browse\` is the browser and how an AI reads and acts on a web page; `tools.go` says what must be asked first. It speaks the DevTools protocol, so it is not tied to Windows. Typing `browser` in the box, or `Duskgrass.exe --browse`, opens it: tabs, a start page over the grass, address and search, favourites, history and downloads (`browse\browser.go`, `browse\ui.html`), with the pages placed by `browsescreen.go`. Its profile is `data\browser`. Its tabs are its title bar, Duskgrass’s own searches and links open in it (a switch in its menu), and the box finds its tabs, favourites and history (`browse\places.go`). Ads and trackers are blocked from a list inside Duskgrass (`browse\block.go`), passwords are saved only when you say yes to the page view, and the menu can put Duskgrass on Windows’ list of browsers (`defaultbrowser.go`). An AI that plugged in can read, open, press and type (`browse\agent.go`, `browsertools.go`), and is asked about. `--browse-try` also notes in `data\browse-try.txt` whether pages could be read.
- For the keyboard and a screen reader: the machine menu holds what is on the bar (the bar never takes the keyboard), the box says which result Enter would take, a page says its name as it opens, a running screen reader stops the return to the first view after two minutes, and Windows' contrast themes draw what is chosen with lines. `AXE=1 node test/parts.js <folder>` has axe-core look over the pages (`npm i axe-core` first).

- Seeing and hearing (Settings, and the machine menu): text in lists, questions, Start and the bar follows Windows' text size; Ctrl + Shift + U reads the selection, the chosen row or the page aloud with a voice on this PC only; Windows' Live captions, Magnifier and accessibility settings open from there (`access.go`, `web\access.js`); every sound Duskgrass makes is also written on the bar and the page (`chime.go`); what needs you has a mark as well as a colour. The first screen does not grow with the text size.

- What any desktop does: Copy and Move in Files also put the files on Windows' clipboard, and Ctrl+V brings in what another program copied; a file can be dragged out into another program (`dragout.go`, copies and links only); a USB drive or card is taken out from the side of Files (`eject.go`); a program can be kept on the bar from its right-click menu there or in Start; and the bar says when the camera, the microphone or the location is in use and when there is no internet (`signs.go`, `inuse\`, from Windows' own privacy record).
- For the keyboard and a screen reader: the machine menu holds what is on the bar (the bar never takes the keyboard), the box says which result Enter would take, a page says its name as it opens, a running screen reader stops the return to the first view after two minutes, and Windows' contrast themes draw what is chosen with lines. `AXE=1 node test/parts.js <folder>` has axe-core look over the pages (`npm i axe-core` first).

## What it couldn't do

A request in the box that nothing here can do, or that did not work, is kept for 30 days in `data\me\couldnt.json`, at
most 200 of them. Settings shows the list and clears it. It stays on this PC and no AI is given it.

## Offers of help

When a program stops answering for two minutes, memory stays nearly full for ten, or a disk has under 5% free, a line appears under what waits, and opens the page to act on it. It never acts by itself, asks no AI and sends nothing. A hung program or a full disk also makes one sound, at most three a day, and none in games, quiet times or with details hidden. Settings has a switch. `copilot\\` holds the rules.

## Which AI does what

Type `use claude`, `use local`, `use auto` or `ai` in the box. The switch counts at once for the box and for bigger jobs;
nothing restarts, and what was said goes on with it. A job that is going keeps the AI it has until it ends or is stopped.
Notes and file names only ever go to an AI on this PC.

`data\me\ai.json` says which AIs there are and which does what when nothing is switched. "local" (Ollama) and "claude"
(Claude Code) are there without it. Whatever looks after budgets can write it; it is read each time.

```json
{"providers": [{"name": "lmstudio", "kind": "openai", "address": "http://127.0.0.1:1234", "model": "the model's name"},
               {"name": "claude", "kind": "claude-code", "model": "sonnet", "minutes": 20}],
 "roles": {"box": "local", "jobs": "claude"}}
```

The kinds are `ollama`, `openai` (any program on this PC that speaks as OpenAI does, which has to run its model itself)
and `claude-code`. Only addresses of this PC are used for the first two, and Ollama's cloud models are refused. Before the
box sends anything to a cloud, it asks, once each time Duskgrass starts.

`ai.json` can also hold limits. A plan's limit is a percent of the plan's own windows, as Claude Code reports them after
each use; a paid provider's is dollars in a calendar month, and `total` covers all paid ones. At 80% (`warn_at_percent`)
a line appears in what waits. At the limit nothing new starts there, what is running finishes, and you are asked what to
do instead. A plan whose use is not known carries on; a paid one is asked about each time. Only use from Duskgrass counts.

```json
{"budgets": {"timezone": "Europe/London", "total": {"unit": "usd", "limit": 0},
  "providers": {"claude": {"unit": "plan_percent", "limit": 100}, "local": {"unit": "none"}}, "warn_at_percent": 80}}
```

## The cheapest thing that can do it
A request typed to the AI goes, in order, to what was learned from it before, then to a fixed rule (package `router`),
such as "open Notepad" or "volume 40", and only then to the AI chosen for the box. The first two use no AI. A rule only
opens, switches and sets sound and screen, only what the request itself names, and only when nothing else is in the
request. Settings shows what each AI used this week, as counts only.

## Jobs for the AI on this PC

A job for Claude starts with how Claude read it and what done looks like, and nothing is searched, written or changed until you say yes or correct it. Its result is marked "for you to check". `test/asks/requests.jsonl` holds 20 vague and 10 clear made-up requests to measure the reading with.

"ask local AI to …" gives a bigger job to the model on this PC through [OpenCode](https://opencode.ai) (MIT), where that is installed. Like a job for Claude it reads and writes in the job's folder only, runs no program and has no web; its files and words stay on this PC. The model has to hold about 16,000 tokens, which in Ollama is a setting (`OLLAMA_CONTEXT_LENGTH`). `handoff\\local.go` holds the limits.
- While it runs, `winddown.go` starts the modes' evening wind-down and morning restore (`..\modes\ModeExtras.exe`), which keeps the notice and all the rules. The modes' two scheduled tasks stay as the way in for when it is closed; `ModeExtras.exe` lets only one of them ask.

- `pcmap\` is the PC map. `web\sky.js` works out the evening light and the moon; Settings has one switch, Small surprises (`plain`), that turns off everything that is only there to please. `devices.go` talks to `..\devices\devices.exe`, `options.go` is the settings page. The window uses go-webview2 (MIT).

## Backup
Settings > Backup saves what Duskgrass remembers as one file locked with your passphrase (`carry\`, [age](https://github.com/FiloSottile/age), BSD-3-Clause), and brings it back on this PC or another. A restore is checked whole, asked about, put in at the next start, and can be taken back. What is in a copy and what is left out, with why, is the table at the top of `carry\carry.go`; a test fails when the program names a new data file that is not in it. Saved browser passwords are not in a copy: Windows ties them to one account. `node test/backupreal.js` proves it with the built program.

## Moving in, moving out and undo
Settings > Move in or out brings browser bookmarks into the favourites after a yes (`moving\`: Chrome, Edge, Brave, Vivaldi, Opera, web shortcuts, or any exported bookmarks file) and exports everything Duskgrass remembers as an ordinary, unlocked zip. Settings > Changes to this PC (`putback.go`) reads what is different in Windows now and puts each thing back; it also says what has no way back. `node test/movingreal.js` checks it with the built program.

## Services of your own

The Server page adds six on your own server (the one in `data\me\server.json`): Files (FileBrowser Quantum, Apache-2.0),
Sync (Syncthing, MPL-2.0), Notes (Memos, MIT), Media (Jellyfin, GPL-2.0), Photos (PhotoPrism, AGPL-3.0, whose maker
sells extra features) and Office (LibreOffice, MPL-2.0, shown in a window here), each as a container under Docker or Podman there. Syncing can also run on this PC, as Syncthing's
own program with no container and no WSL. The box understands "add notes to my server". Every change asks first.

- Nothing is reachable from the internet. A service answers on the server's own loopback address, and this PC reaches it
  through an ssh tunnel, so a phone can't reach it yet. Each has a network of its own, so other containers there can't
  reach it. The one thing that can be opened is syncing with other devices (port 22000), after a question that says so.
- Everything a service has is in `~/duskgrass-services/<name>` on the server. Remove keeps it. Deleting it is a second,
  separate step.
- Back up, Go back (which first keeps what is there now) and Update (which backs up first, and puts the old one back if
  the new one does not start). Backups use restic (BSD-2), so only what changed takes new space. The service stops while
  one is made. A backup is refused when it would leave the server with less than a gigabyte free.
- "Back up every night" adds one line to your account's crontab on the server, so it runs with this PC off. It keeps one
  for each of the last 7 days and 4 weeks, never takes away ones made by hand, and checks the store each time. A night
  that fails, or two days with none, shows in what waits. Removing Duskgrass from the PC leaves the server as it is,
  nightly line included.
- The yes for nightly backups is also the yes for copies on this PC: what is new is fetched into Documents, in
  Duskgrass server backups, when both are on, and checked against the store's own SHA-256 names. It never goes over a
  connection Windows counts, as a phone's hotspot, unless you picked it for large things or press "Copy all backups here
  now". The line says how old the copy is, and more than three days shows in what waits.
- If the server is lost, "Put this PC's copy back" sends it to a new one; add the service again and choose Go back.
- The key that opens the store is kept beside it, on the server and in the PC's copy, so whoever can read either can
  read the backups.
- Syncing on this PC is backed up once a day when that is turned on, keeping the newest seven.
- Docker older than 28.0 let machines on the same network segment reach loopback ports; keep the server's Docker newer.

Photos: PhotoPrism or Immich (AGPL-3.0, four containers). With the same 200 made-up pictures and recognition on,
Immich used 2.6 GB of memory (3.1 GB at its highest; its makers ask for 6 GB) and PhotoPrism 0.2 GB (0.5 GB). Immich has
its own free phone app that uploads by itself and every feature is free; PhotoPrism leaves phone upload to other apps and
sells some account features. PhotoPrism keeps pictures as plain folders under their own names; Immich names them by an id
unless its storage template is turned on. PhotoPrism is the one here because it is far lighter and, with no phone access
yet, Immich's app could not be used. Immich is the better choice once there is, on a server with the memory to spare.

Tests: `go test ./hosting`; with real containers on a throwaway machine,
`DUSKGRASS_REAL_HOSTING=files,sync,notes,media,photos go test ./hosting -run 'Real$' -v`; with the real timer,
`DUSKGRASS_REAL_CRON=1 go test ./hosting -run RealCron -v`;
losing the server, `DUSKGRASS_REAL_OFFSITE=notes go test ./hosting -run RealOffsite -v`; with Syncthing itself,
`DUSKGRASS_SYNCTHING=<program> go test ./hosting -run RealLocal`; the page, `node test/services.js <folder>`.

## Plugging an AI in

Any AI agent that speaks the Model Context Protocol can use Duskgrass's actions. Add it to the agent as a program to start, for example `claude mcp add duskgrass -- <full path>\Duskgrass.exe --mcp="Claude Code"`; other agents take the same command and argument in their own settings.

- The first time an AI does anything, Duskgrass asks the owner to let it in. The yes lasts one hour, and then it asks again.
- Settings > AI access shows who is let in, with a Stop that ends what it is doing and keeps it out until Duskgrass is started again.
- An AI has one question open at a time, a no is not asked again for ten minutes, three noes in a row put it out for ten, and the same change more than five times in a minute (or any sixty calls) is refused. An answer that followed a yes says the yes was for that one time.
- The AI behind the box is checked too: every step of its plan is looked at before the first one runs, a web address in it must be one the person said, and an answer of another shape runs nothing (`chain\plan.go`). A job goes to a model on this PC only if it can use tools, and one that writes a step out instead of taking it is not marked done.
- What AIs did (who, which tool, how it went; never what was asked or found) and how jobs ended is kept in `data\ai.log` (`audit\`). Each line carries a mark made from the one before, so an edit, a removed line or a cut end shows on that page. A program running as the same person that knows the format could redo the marks.
- It gets the actions the box offers (`act.go`, `parts.go`), the names of modes, games and programs, and how busy the PC is. What waits for the owner and file names go only after the owner has seen those lines and said yes, each time. Notes never go.
- Whatever removes, installs or restarts asks each time, as do web searches, the microphone, Bluetooth, sleep and closing a program.
- Nothing runs while a game has the screen or details are hidden.
- `plug\` holds these rules; `plugs.go` connects them to the actions. The running program writes its address and a key to `data\plug.json`.

`Duskgrass.exe --install` puts it in your own programs (no administrator), with a Start menu entry and a line in Installed apps. Running a newer download with the same switch updates it. Remove it from Installed apps, or with `--uninstall`.

“Call that job work time” keeps what was just done under that name, and saying the name does the same steps again with no AI (`learn\job.go`). Steps that ask first ask on every run.

**Send this to…** (`share.go`, `nearby\`) gives chosen files or a copied text to a phone, another PC, a printer or another program, and takes files from phones and PCs. Phones and PCs need the free app LocalSend; Duskgrass speaks its protocol, encrypted only, and listens only while a search or a ten-minute receive is running, never on a network Windows calls public.

Build: `go build -trimpath -ldflags "-H windowsgui" -o Duskgrass.exe .` with GOOS=windows.
- One way for every flow (`web\did.js`): whatever makes or changes something ends as one line at the bottom right, with what can follow (Show, Make…, Extract, Put in…) and Undo. Ctrl+Z, `undo` in the box and that button take back the last thing on any page: files, a text that was saved, files put away, a thing marked Done or Later. Each file step has a number (`keepStep` in `undo.go`), so a later one is never taken back in its place. New work that takes a while returns an `outcome` (`jobs.go`) and gets all of this. In a question "Leave it" is the no; "Cancel" leaves what was begun, "Choose none" a choice, "Stop" ends work. Esc goes back one step at a time. Files and the Recycle Bin share Delete and Ctrl+A; Files also has F2, Ctrl+C, X and V.
- `download <address> and then to mp3`, or `and put it in Business`, does both after one yes (`after\`, `planAfter` in `tools.go`). "It" in the box is what is chosen, or else what was made or downloaded in the last ten minutes. "Put in…" offers the places of `places.json`.
- New files from chosen ones (`tools.go`, `convert\`): one PDF, other kinds, PDF pages, always as new files with Undo. Pictures and PDFs are done inside the program (pdfcpu, Apache 2.0), including resizing and shrinking pictures; sound and video need FFmpeg (LGPL or GPL), documents need LibreOffice (MPL 2.0), and reading the words in scans and screenshots needs Tesseract (Apache 2.0, English as it is installed) on the PC. iPhone HEIC photos are read inside the program (gen2brain/h265, MIT), PDFs are locked and unlocked with a password, and signed with a picture of your signature kept in `data\`; only you can ask for those two, never an AI, run without a window and only while they work. What opens and converts, and where quality is lost, is in [FORMATS.md](FORMATS.md). Downloads and updates that are large, or started during a game, wait in `queue\`. Downloads by address are `fetch\`: asked first, carried on after a stop, kept as `.crdownload` until finished.

- `icons\` gives each program a mark on the bar, in search and on the Programs page: its logo from [Simple Icons](https://simpleicons.org) (CC0; the logos stay their owners' trademarks) when the name is exact, else its own icon in one ink. It is made when asked and kept in memory only. No AI. `icons\make.py` renews the table.
- A terminal page (`term.go`, `web\term.js`) runs a shell on this PC, or on your own server, in Windows' pseudo console and draws it with xterm.js (MIT, `web\vendor`). Only the keyboard reaches it: it is not one of the actions an AI gets, and hidden details close its view.
- "Open files here" in Settings lists Duskgrass under Windows' Open with (`openwith.go`). Which program opens a kind by default stays your choice.

Test the page: `node test/shots.js <folder for pictures>` (needs Playwright and Chrome).
Test the look: `node test/polish.js <folder for pictures>`.
Test the five everyday workflows in the real program, on Linux: `node test/five.js` (needs Go, Wine, Xvfb and Playwright; everything around it is made up).
Test the program: `test.ps1`.

The game pictures (web/cs2.jpg, poe.jpg, poe2.jpg, siege.jpg) are not ours and are not in the repository; the games page works without them.

## Dictation

Press Ctrl+Alt+D in any program, talk, and press it again; or hold it while you talk. Esc drops it. The words are typed where the cursor is, with punctuation, without "um", and "new line", "new paragraph" and "scratch that" are obeyed. Names it gets wrong go in `data\dictate-words.txt`, a line each: `Duskgrass`, or `dusk grass = Duskgrass`.

The speech is turned into text on the PC by NVIDIA's Parakeet TDT 0.6B v3 (CC BY 4.0) through sherpa-onnx, in a helper with no window and no port; the sound is kept in memory only. Duskgrass asks before it downloads the model (0.7 GB). It takes about 1.5 GB of memory while in use and gives it back after three minutes. English and 24 other European languages, not Hindi or Urdu. It does not listen while a game or an anti-cheat runs, never types into a password field or a window you have left, and uses no keyboard hook.

The engine needs a C compiler, so it is built first: `sh hear/build.sh`, then build Duskgrass as usual and the engine is inside it (about 10 MB more). Duskgrass puts it in `data\hear` when dictation is first used.

## Studying

Ask an AI that has plugged in to teach, quiz or drill you on a topic. It asks one question at a time, shows a worked example
first on what is new to you, and gives the answer after three misses or on "just tell me". Duskgrass keeps the levels and
works out when to ask again (FSRS, go-fsrs, MIT), so another AI can carry on. Level 4 needs right answers on two different
days. The method follows Jane Street's socratic-tutor (MIT). The progress is in `data\\me\\study.json`; an AI reads or adds to a
topic only after your yes, and Settings switches it off or clears it. `study\\` holds the rules.

With the AI on this PC there is nothing to plug in: type `quiz me on ...` in the box, with your own material after a colon
if you have it. Duskgrass runs that lesson itself, because a small model does not keep to a method: the model writes each
question and a second asking has to reach the same answer; Duskgrass keeps that answer back until the third miss or "tell
me", and notes every reply. A question and its key can still both be wrong. "stop" or Esc ends it.

## Pictures

`draw\` makes a picture from words on this PC (FLUX.2 klein 4B, Apache 2.0, through stable-diffusion.cpp, MIT). The first ask offers a 5.2 GB download; after a yes it goes into `data\models\picture`, checked against fixed checksums. Pictures land in Pictures, Duskgrass, and Undo on the Files page takes one back. One process per picture, and none beside a game.
- `askdata\` answers questions about one CSV or Excel file (the "Ask a spreadsheet" page: drop a file on it, or "Ask about it" on the Files page). It needs DuckDB (MIT, `winget install DuckDB.cli`), which the page offers after a yes. The model on this PC writes one query; it runs with DuckDB's safe mode on and the database read-only. Its tests that need DuckDB run when `duckdb` is on the PATH or `DUCKDB` names it; `go run ./test/sheetcheck Duskgrass.exe` checks the built program on Windows (`-ask` also asks the AI).
- `agenda\` reads the person's Google, Outlook or iCloud calendar from the address each publishes it at, and never writes to one (the "Your calendars" page, `calendars.go`). Only titles and times are kept. The address is sealed to the person on this PC, no AI can add or read one, and an outside AI gets what is on a calendar only after a yes, with the rest of what waits. Repeat rules are compared with a second implementation by `python3 test/agenda.py`; `node test/calendars.js` runs the whole thing in the real program on made-up calendars.
- Time left is worked out by `eta` from how long the same kind of work took on this PC and how fast it goes now, never by an AI. The last 20 times of each kind are in `data\health.json`, under Settings' "Timings and errors".
