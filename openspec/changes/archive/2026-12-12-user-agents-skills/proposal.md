# Proposal

## Why

Skills shared with other agents live in `~/.agents/skills`. `co` never reads that directory, so those skills are invisible unless they are copied into `~/.co/skills` or into the repo. The repo and `co`'s own user skills should still be able to override a shared name.

## What Changes

- At startup, also read `<home>/.agents/skills/<name>/SKILL.md`.
- When the same name exists in more than one root, keep the first hit in this order: `<working directory>/.agents/skills`, then `~/.co/skills`, then `~/.agents/skills`.
- A skill from either home root still has no directory on the record. The prompt says the skill is active and does not point at a path outside the working directory. A project skill still says its files are in `.agents/skills/<name>/`.
- User docs list the third root and this order.

## Capabilities

### New Capabilities

- `skills`: Where agent skills are read, which root wins when names collide, and what the prompt is told about a skill's files.

### Modified Capabilities

<!-- None. `compaction` and `session-history` do not specify skill roots. -->

## Impact

- `internal/skill/skill.go`, `internal/skill/skill_test.go`: scan `~/.agents/skills` after the other two roots would have replaced it, so project then `~/.co/skills` still win.
- `site/src/content/docs/use/sessions.md`: the skill paragraph names all three roots and the winning order.
