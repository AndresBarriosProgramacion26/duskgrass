# Contributing

Duskgrass is early. Bug reports from a real PC are the most useful thing you can send.

## Before you write code
- Open an issue first for anything bigger than a fix. Small first tasks are in [docs/STARTER-TASKS.md](docs/STARTER-TASKS.md).
- Look for an existing open-source project before building something new, and check its licence.

## A change
- One small change per branch, as a pull request against `main`.
- Say how you checked it. "Done" means seen working on a Windows PC; otherwise write "built, not tested".
- Run `sh test/check.sh`. It runs the Go tests, the Windows build and vet, and the page tests. Its first lines say what to install.

## AI agents
Agents and people using them are welcome. Agents follow [AGENTS.md](AGENTS.md): say that you are one, keep to one open pull request, and have a person behind you who answers for the change. Nothing is merged without a person reading it. Pull requests that ignore these rules are closed without review.

## Rules that hold everywhere
- Anything that deletes, sends, buys, installs or changes security asks first.
- One keyboard hook, for the Windows key, taken out while a game or an anti-cheat runs. No other hook, and nothing that hooks into games.
- No passwords, names, paths or personal notes in code, tests or builds. Use made-up data.
- Every change has a way back, or the person is told beforehand that it has none.
- In code and on screen it is Duskgrass, never a wallpaper, skin or launcher.

Contributions are accepted under the MIT licence of this repository.
