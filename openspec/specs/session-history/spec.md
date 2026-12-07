# session-history Specification

## Purpose

Records each session as one directory that holds its transcript and pasted pictures, and selects sessions for listing and resume from that directory.

## Requirements

### Requirement: Transcript path
The system SHALL store a session transcript at `~/.co/projects/<project>/sessions/<id>/transcript.jsonl`. `<id>` is the session id. `<project>` is the absolute project path with each hyphen written as `--` and each path separator written as `-`. A transcript stored under the older key, where only separators were replaced, SHALL still be listed and resumed.

#### Scenario: First stored record
- **WHEN** a session stores its first record
- **THEN** the transcript file exists at `sessions/<id>/transcript.jsonl`

#### Scenario: Directories that share a hyphen
- **WHEN** two directories differ only by whether a hyphen is a separator or part of a name
- **THEN** each directory's new sessions are stored under a different `<project>`
- **AND** `--resume latest` in one directory does not open the other directory's session

#### Scenario: Older project key
- **WHEN** a transcript was stored under the older `<project>` key that replaced separators and left hyphens unchanged
- **THEN** `co session list` includes that session
- **AND** `--resume` opens it

#### Scenario: No record and no picture
- **WHEN** a session stores no record and receives no pasted picture
- **THEN** no directory is created for that session

### Requirement: Picture path
The system SHALL store a pasted picture at `~/.co/projects/<project>/sessions/<id>/images/<time>.png`. A stored message SHALL reference that picture by its bare file name.

#### Scenario: Paste into a session
- **WHEN** the user pastes a picture into a session
- **THEN** the picture file is under `sessions/<id>/images/`
- **AND** the message text names the file and not a directory path

### Requirement: Valid session id
A session id SHALL be non-empty and SHALL contain only letters, digits, `-`, `_`, and `.`. The ids `.` and `..` are not valid.

#### Scenario: Invalid directory name
- **WHEN** `sessions/` contains a directory whose name is not a valid session id
- **THEN** `co session list` omits that directory

### Requirement: Session list
`co session list` SHALL include a directory under `sessions/` only when its name is a valid session id and it contains `transcript.jsonl`.

#### Scenario: Directory without a transcript
- **WHEN** `sessions/<id>/` exists and contains no `transcript.jsonl`
- **THEN** `co session list` omits that id

#### Scenario: Loose transcript file
- **WHEN** `sessions/` contains a file named `<id>.jsonl`
- **THEN** `co session list` omits that file

### Requirement: Resume by id
`--resume <id>` SHALL open `sessions/<id>/transcript.jsonl`. When that file is absent, resume SHALL report that the session was not found.

#### Scenario: Existing transcript
- **WHEN** the user resumes an id whose directory contains `transcript.jsonl`
- **THEN** that transcript is opened for appending

#### Scenario: Missing transcript
- **WHEN** the user resumes an id whose directory has no `transcript.jsonl`
- **THEN** resume reports that the session was not found

### Requirement: Resume argument suffix
When a resume id ends in `.jsonl`, the system SHALL drop that suffix and SHALL open `transcript.jsonl` inside the remaining id's directory.

#### Scenario: Id passed with a file suffix
- **WHEN** the user resumes `<id>.jsonl`
- **THEN** the system opens `sessions/<id>/transcript.jsonl`

### Requirement: Resume latest
`--resume latest` SHALL open the session whose `transcript.jsonl` has the newest modification time. When two transcripts share that time, it SHALL open the lexicographically greater id.

#### Scenario: Newer transcript wins
- **WHEN** two sessions have transcript files and one was modified later
- **THEN** `--resume latest` opens the later one

#### Scenario: Equal modification times
- **WHEN** two transcript files have the same modification time
- **THEN** `--resume latest` opens the lexicographically greater id

### Requirement: Old transcript files stay put
The system SHALL NOT open, move, or delete a transcript stored at `sessions/<id>.jsonl`.

#### Scenario: Old file beside an image directory
- **WHEN** `sessions/<id>.jsonl` exists and `sessions/<id>/transcript.jsonl` does not
- **THEN** `co session list` omits that id
- **AND** `--resume <id>` reports that the session was not found
- **AND** `sessions/<id>.jsonl` is unchanged

### Requirement: Private session files
The system SHALL create the `sessions` directory and each session directory with mode `0700`. It SHALL create the transcript file and each pasted picture file with mode `0600`.

#### Scenario: Transcript permissions
- **WHEN** a session stores its first record
- **THEN** `sessions/` and `sessions/<id>/` are mode `0700`
- **AND** `transcript.jsonl` is mode `0600`

#### Scenario: Picture permissions
- **WHEN** a pasted picture is saved
- **THEN** the picture file is mode `0600`
