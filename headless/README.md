# Programs that run behind Duskgrass

Each file in `programs/` describes one program: how to find it, how to speak to it, what it can do and how the answer
looks. Buttons, the box and any AI that plugs in all get their actions from these files. They are built into Duskgrass and
never read from the disk, because a description says what gets run.

| field | |
|---|---|
| `id`, `name`, `title`, `about` | `name` is the program's; `title` heads its pages when that reads better |
| `talk` | `command` (run it, read its JSON), `web` (its own interface on 127.0.0.1), `pipe` (JSON over a named pipe), `none` (only started) |
| `places`, `exe`, `url` | where it is; `url` must be on 127.0.0.1 |
| `start` | how the keeper runs it: `args` (`{pipe}`), `ready`, `idleMinutes`, `busy`, `keep`, `entry`, `drive` |
| `abilities` | each with `id`, `says` (when to choose it), `level`, `label`, `steps` and `show` |

- `level` is `reads` (shows only; an AI gets the lines after the owner has seen them), `runs` (at once) or `asks` (a fixed
  question first, every time). Anything that sends, buys, deletes, installs or changes security must be `asks`.
- An argument fits a whole pattern, or picks files by their words inside one named folder. It is one argument, never a
  command line.
- `show` turns an answer into a card: `{a.path}`, `{size|bytes}`, `{on|true=On;false=Off}`; `rows` may end in `.*`.
- `starts` lets an ability start the program; without it, "not running" is the answer.

Starting and stopping is behind the `Keeper` interface; `Own` in `keeper.go` is the one in use. It stops only what it
started, and on Windows ends the program's children with it. However many ask at the same moment, a program starts once.

`entry` names a shortcut in the Startup folder. It is opened also when its start with Windows is switched off, so the
program can wait until it is needed. `drive` is the label of the drive that shows it is there. What a shortcut starts is
never stopped from here, so it needs `keep`.

## Adding a program
Add the file, then `go test ./headless`, which reads every description and refuses one that could do more than it says.
Check the program's terms first: none that forbid automating it, and nothing that drives a game.

## Checks
`go test ./headless` drives the real mpv where it is installed. `GOOS=windows go test -c ./headless` builds the pipe and
job checks for Windows; set `MPV` to run the real player there too.
