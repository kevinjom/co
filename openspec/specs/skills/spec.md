# skills Specification

## Purpose

Where agent skills are read, which root wins when the same name appears more than once, and what the prompt is told about a skill's files.

## Requirements

### Requirement: Three skill roots
At startup the system SHALL read skills from `<working directory>/.agents/skills/<name>/SKILL.md`, `<home>/.co/skills/<name>/SKILL.md`, and `<home>/.agents/skills/<name>/SKILL.md`. `<home>` is the user's home directory. A missing root SHALL add no skills. Each root SHALL be one directory deep: a child directory that contains `SKILL.md`.

#### Scenario: Shared skill loads
- **WHEN** `openspec` is a valid skill only under `~/.agents/skills`
- **THEN** the catalog includes `openspec`

#### Scenario: Missing shared root
- **WHEN** `~/.agents/skills` does not exist and the other roots are empty
- **THEN** the catalog is empty

### Requirement: Name precedence
When the same skill name is valid in more than one root, the system SHALL keep the earliest root in this order: the working directory, then `~/.co/skills`, then `~/.agents/skills`.

#### Scenario: Project wins over both home roots
- **WHEN** `grilling` is valid in the working directory, in `~/.co/skills`, and in `~/.agents/skills`
- **THEN** the catalog's `grilling` is the working-directory copy

#### Scenario: Co home wins over the shared root
- **WHEN** `notes` is valid in `~/.co/skills` and in `~/.agents/skills`, and the working directory has no `notes`
- **THEN** the catalog's `notes` is the `~/.co/skills` copy

#### Scenario: Shared name kept when the others lack it
- **WHEN** `openspec` is valid only under `~/.agents/skills`
- **THEN** the catalog's `openspec` is that copy

### Requirement: Home skills name no directory
A skill taken from `~/.co/skills` or from `~/.agents/skills` SHALL record no directory. A skill taken from the working directory SHALL record `.agents/skills/<name>`. An active home skill's prompt SHALL say the skill is active and SHALL NOT name a filesystem path for its files. An active project skill's prompt SHALL say its files are in `.agents/skills/<name>/`.

#### Scenario: Shared skill prompt has no path
- **WHEN** the user sends a turn that names `/openspec` and that skill was loaded from `~/.agents/skills`
- **THEN** the prompt for that turn includes the skill file and does not name a directory for it

#### Scenario: Co home skill prompt has no path
- **WHEN** the user sends a turn that names `/notes` and that skill was loaded from `~/.co/skills`
- **THEN** the prompt for that turn includes the skill file and does not name a directory for it

#### Scenario: Project skill prompt names its directory
- **WHEN** the user sends a turn that names `/grilling` and that skill was loaded from the working directory
- **THEN** the prompt for that turn says its files are in `.agents/skills/grilling/`

### Requirement: Shared skills use the same acceptance rules
A directory under `~/.agents/skills` SHALL be accepted or skipped by the same rules as a directory under the other roots, including reserved command names.

#### Scenario: Reserved name in the shared root
- **WHEN** `~/.agents/skills/skill` is otherwise a valid skill
- **THEN** it is skipped and the catalog does not include `skill`
