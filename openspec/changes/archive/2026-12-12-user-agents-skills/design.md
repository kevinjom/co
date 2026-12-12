# Design

## Context

`skill.Load(cwd, home)` scans `<home>/.co/skills` and then `<cwd>/.agents/skills`. `add` replaces a name already in the catalog, so the later scan wins. `parseSkill` sets `Dir` to `.agents/skills/<name>` only when the scan is marked as the project root. An empty `Dir` makes `skillBlock` print `Skill <name> is active.` and omit a path. File tools stay inside the working directory. See proposal.md for why the third root is being added.

## Goals / Non-Goals

**Goals:**

- Read `<home>/.agents/skills` with the same one-level `SKILL.md` scan as the other roots.
- Make the working directory win, then `~/.co/skills`, then `~/.agents/skills`.
- Leave `Dir` empty for both home roots.

**Non-Goals:**

- Other agent directories, such as `~/.cursor/skills`.
- Nested skill directories, watching for skills added while `co` is running, or running scripts from a skill.
- Letting file tools read outside the working directory so a home skill can open `references/` or `scripts/`.
- Rewriting the historical iteration notes under `docs/iterations/`.

## Decisions

### Scan the shared root first

`Load` scans `<home>/.agents/skills` with `project` false, then `<home>/.co/skills` with `project` false, then `<cwd>/.agents/skills` with `project` true. Later scans replace the same name, which is the winning order in the specs.

Alternative: store a rank on each skill and pick the winner after all three scans. That adds a field `add` does not need. The scan order already expresses precedence.

### Both home roots leave `Dir` empty

The existing `project bool` stays the only switch that sets `Dir`. Both home scans pass false, so a skill from `~/.co/skills` and a skill from `~/.agents/skills` look the same to the prompt and to the transcript: no directory.

Alternative: record an absolute home path in `Dir` and teach the prompt to print it. File tools would still reject that path. The prompt would point at files the file tools cannot open. `bash` can read the rest of the disk, and a skill body can still tell the model to use it. The prompt itself does not add the path.

### User docs name the three roots

`site/src/content/docs/use/sessions.md` is the page that lists the roots today. It should name all three and the winning order. The iteration notes stay as a record of the behavior at those commits.

## Risks / Trade-offs

- [A skill only in `~/.agents/skills` says "read `references/FOO.md`"] → The body is inlined, and the prompt does not name a path. File tools cannot open that file. Same limit `~/.co/skills` already has.
- [An older copy in `~/.co/skills` hides a newer shared skill of the same name] → That is the chosen order. The user docs state it.
- [Every shared skill's name and description joins the system prompt] → Same listing the other roots already use. The body is still loaded only for a turn that names the skill.

## Migration Plan

No config flag and no file move. A missing `~/.agents/skills` is an empty root. Rollback is removing that scan.

## Open Questions

None.
