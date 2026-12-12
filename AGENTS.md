# co

Terminal coding agent. Go module; entrypoint `cmd/co`.

Read the skill file and follow it.

## Skills

- **Complex tasks.** Read `.agents/skills/grilling/SKILL.md` and run it before acting. A task is complex when it adds a feature, changes behavior or on-disk layout, breaks compatibility, or has more than one reasonable design. Grill, then wait. A direct question, a bug with a known cause, or an explicit "start building" / "fix these" skips the grill.
- **Go changes.** Read `.agents/skills/golang-code-style/SKILL.md` before editing `*.go`. Command, flag, or TUI work also follows `.agents/skills/golang-cli/SKILL.md`.
- **Tests.** Read `.agents/skills/golang-testing/SKILL.md` when adding or changing tests.

## How to work

- Answer the question first. "Is it better?" and "what's the verdict" need a conclusion and the evidence.
- A behavior change counts as better only after you run it. Say whether that run was the installed `co` or this tree (`go run ./cmd/co`).
- Scratch comparisons stay outside this repo and get deleted when done.
- Fix the bug you reproduced. Leave speculative refactors alone.
- Spec'd product changes go through OpenSpec: explore, then propose, and stop. Apply only when asked.
- When user-facing behavior, commands, flags, tools, or configuration change, update the docs in `site/`.
- `docs/iterations/` records behavior at one commit. For current behavior, read the code and `site/`.
- Before you finish a code change, run `make test` and `make lint`. Both must pass.
