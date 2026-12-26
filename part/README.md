# Parts

The one way something plugs into Duskgrass. A part says what it is, which place it fills and what it may touch. An entry
that is not there means no access. `GET /parts` lists every part with all of that, and Settings switches them.

| Kind | Where it is described | Adding or removing it |
|---|---|---|
| A model on this PC (Ollama or OpenAI-style) | one file in `data\parts\` | at once, nothing restarted |
| A program run behind Duskgrass | one file in `headless/programs/` | one file, then a build |
| A feature of Duskgrass | one Go file that calls `plugIn` (see `copies.go`) | one file, then a build |
| A skill made for other AI tools (`SKILL.md`, package `skill`) | its own folder, kept as an add-on (package `addon`) | the person adds it on the Skills page, nothing restarted |

Switching a part off counts at once: its actions and addresses refuse, and what Duskgrass started for it is stopped.

A model added by a file, `data\parts\llama.json`:

```json
{"id": "llama", "name": "llama.cpp", "about": "A model", "slot": "model", "talk": "openai",
 "address": "http://127.0.0.1:8080", "touches": {"net": ["this-pc"], "uses": ["gpu"]}}
```

Only a model on this PC can be added by a file, and a skill by the person's yes. Nothing gets run because a file says so.

`touches` holds `net` (`this-pc`, a host by name, or `internet` for any), `files` (folders by name, `:write` to change
them), `run`, `uses` (devices and parts of Windows) and `leaves` (what goes off this PC). The declarations are checked
against what each description does. Holding a running part to them is not done here yet.

A tool server made by somebody else (the Model Context Protocol) is added by typing `add tools from https://…` in the box,
and taken away by `remove tool server <name>`. Only servers reached by their address are taken: nothing of theirs runs on
this PC. Adding asks once, every use asks again, and a tool the server describes differently than before is not run.
