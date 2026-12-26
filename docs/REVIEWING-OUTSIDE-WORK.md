# Reviewing work from strangers

For maintainers. Every outside issue and pull request comes from a stranger, whether a person or an agent wrote it.

## Repository settings, before the first pull request
- Actions, General: **Require approval for all external contributors** to run workflows. Workflow permissions: **read** only. Add no secrets.
- General, Pull requests: limit open pull requests from people without write access to **1**. Drafts are not counted, so close extra drafts by hand.
- Rules for `main`: require a pull request, your approval and code owner review, dismiss stale approvals, require approval of the most recent push, and block force pushes. Let the repository admin bypass the rules, or you cannot merge your own pull requests. Code owner review needs a `.github/CODEOWNERS` file naming your account for `.github/`, `test/`, `go.mod`, `go.sum`, `web/vendor/`, `safety/` and `yes/`.
- Code security: turn on private vulnerability reporting.

## Never do this
- Open a stranger's branch in an AI agent or an editor on your own machine. Files such as `CLAUDE.md`, `.claude/`, `.mcp.json`, `.cursor/`, `.vscode/`, `.devcontainer/` or an `AGENTS.md` in any folder can give your tools orders or run code.
- Let an AI that can write, or that reaches mail, files, accounts or a private repository, read public issues or pull requests. Use a separate session with none of those. It reports to you and does not act.
- Hand an agent an issue or pull request you have not seen as raw text. `<!-- comments -->` and unseen characters do not show on the page, but an agent gets them. Strip them first.

## Each pull request
1. Read the changed files before you approve a run. Look first at the files above, `.github/`, `test/`, `go.mod`, `go.sum`, `web/vendor/`, `safety/` and `yes/`.
2. A green tick means nothing when the pull request changes the checks. A change to `.github/`, `test/` or the package files voids it until you have read the change.
3. Look for a new address, a new program being started, a removed question, encoded blobs and binary files. Close without review if the change is hidden or unexplained.
4. Run it only in a throwaway machine or container with no tokens, keys or personal files.
5. You merge. No bot and no AI merges an outside change.

## Too much of it
Turn on **Interaction limits** for a while, or restrict new issues and pull requests to collaborators. Close and block without a long reply.
