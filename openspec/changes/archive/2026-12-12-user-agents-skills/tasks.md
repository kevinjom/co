# Tasks

## 1. Shared skill root

- [x] 1.1 In `internal/skill/skill.go`, scan `<home>/.agents/skills` with `project` false before `<home>/.co/skills`, then scan `<cwd>/.agents/skills` with `project` true so a later scan still replaces the same name. Update the package and `Load` comments. In `internal/skill/skill_test.go`, cover a name in all three roots (working directory wins and keeps `.agents/skills/<name>`), a name only in `~/.co/skills` and `~/.agents/skills` (`~/.co/skills` wins and `Dir` is empty), a name only in `~/.agents/skills` (`Dir` is empty), a missing `~/.agents/skills` with the other roots empty (catalog empty), and a reserved name under `~/.agents/skills` (skipped). Verify with `go test ./internal/skill/`.
- [x] 1.2 In `site/src/content/docs/use/sessions.md`, name all three roots and the winning order: working directory, then `~/.co/skills`, then `~/.agents/skills`. Verify the skill paragraph states that order.

## 2. Integration check

- [x] 2.1 Run `make test` and `make lint`. Both must pass.

## Workflow follow-up

- Sync the `skills` delta into `openspec/specs/skills/spec.md`.
- Archive the change after that sync.
