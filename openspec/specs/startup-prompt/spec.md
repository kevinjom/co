# startup-prompt Specification

## Purpose

The user messages `co` sends before the prompt: one message from `--with`, and one or more queries from `--with-file`. Later queries wait on the queue, and each queued line is its own turn.

## Requirements

### Requirement: File splits on a separator line
`--with-file` SHALL split the file into queries on each line whose trimmed text is `---`. Each query SHALL be trimmed. A query that is empty after trimming SHALL be dropped. A file with no such line SHALL be one query.

#### Scenario: Two queries
- **WHEN** the file is `fix the parser` then a line `---` then `add a test`
- **THEN** the queries are `fix the parser` and `add a test`

#### Scenario: Separator line with surrounding spaces
- **WHEN** a line's trimmed text is `---`
- **THEN** that line is a separator

#### Scenario: Blank query is dropped
- **WHEN** the file has a separator, a blank line, and another separator between two queries
- **THEN** the blank query is dropped and the two queries remain

#### Scenario: No separator
- **WHEN** the file is `fix the parser` with no separator line
- **THEN** the file is one query, `fix the parser`

#### Scenario: Dashes inside a line
- **WHEN** a query line contains `---` with other text on that line
- **THEN** that line stays inside the query

#### Scenario: Longer dash line
- **WHEN** a line's trimmed text is `----`
- **THEN** that line is not a separator and stays inside the query

### Requirement: One startup message
One `--with-file` query SHALL be sent as one user message before the prompt. `--with` SHALL send its string as one user message and SHALL NOT split on `---`.

#### Scenario: Single-query file
- **WHEN** `--with-file` has one query and a model is selected
- **THEN** that query is one user message sent before the prompt

#### Scenario: Flag text containing the separator
- **WHEN** the user passes `--with` with a string that contains a line `---`
- **THEN** the whole string is one user message

### Requirement: Startup prompt refusals
Both flags together SHALL fail with `--with and --with-file cannot be used together`. An empty `--with` string, an empty `--with-file` path, a missing file, and a file with no query after the split SHALL fail without sending a message. When stdin is not a terminal, a startup prompt SHALL fail with `startup prompt cannot be combined with piped stdin` and SHALL send nothing.

#### Scenario: Both flags
- **WHEN** `--with` and `--with-file` are both set
- **THEN** startup fails with `--with and --with-file cannot be used together` and no message is sent

#### Scenario: Blank file
- **WHEN** `--with-file` points at a file whose split leaves no query
- **THEN** startup fails with `--with-file requires a non-empty prompt` and no message is sent

#### Scenario: Missing file
- **WHEN** `--with-file` points at a path that cannot be read
- **THEN** startup fails with `reading --with-file:` and no message is sent

#### Scenario: Piped stdin
- **WHEN** stdin is not a terminal and `--with-file` has one or more queries
- **THEN** startup fails with `startup prompt cannot be combined with piped stdin` and no message is sent

### Requirement: Queries are user messages
Each query SHALL be sent as typed. A query SHALL NOT be executed as a slash command.

#### Scenario: Query that looks like a command
- **WHEN** a query is `/stats`
- **THEN** `/stats` is sent to the model as a user message and the stats command does not run

### Requirement: TUI shows every later query
When stdin and stdout are both terminals and the file yields two or more queries, the TUI SHALL open with the first query running as a turn. Every later query SHALL sit on that session's queue, oldest first, and SHALL be shown above the box. Each of those queries SHALL start as its own later turn.

#### Scenario: Three queries on a terminal
- **WHEN** the file yields `fix the parser`, `add a test`, and `run the tests`, and both stdin and stdout are terminals
- **THEN** the running turn's user message is `fix the parser`, and the queue shows `add a test` then `run the tests`

### Requirement: Each later query is its own turn
When a turn ends, the oldest queued line SHALL start as its own turn, and that turn SHALL contain no other new user message. A line the user sends during a turn SHALL be queued behind the lines already waiting. Two queued lines SHALL NOT be sent in the same turn.

#### Scenario: Second query starts alone
- **WHEN** the first turn ends and the queue holds `add a test` then `run the tests`
- **THEN** the next turn's new user message is `add a test`, and the queue still shows `run the tests`

#### Scenario: Line typed during the first turn
- **WHEN** the user sends `also this` while the first turn is running and the queue holds `add a test` then `run the tests`, and that turn ends
- **THEN** the next turn's only new user message is `add a test`, `also this` is not part of that turn, and the queue shows `run the tests` then `also this`

#### Scenario: Two lines typed during a turn
- **WHEN** the user sends `are you sure` and then `print yes` while a turn is running, and that turn ends
- **THEN** the next turn's only new user message is `are you sure`, and `print yes` stays on the queue

### Requirement: Queue recall and clear
With the box empty, Esc SHALL move the newest queued line into the box. Ctrl+C, while the turn is busy and the box is empty, SHALL clear the queue, drop the file queries still waiting, and stop the turn. A query cleared this way SHALL NOT be sent.

#### Scenario: Recall the newest query
- **WHEN** the queue holds `add a test` then `run the tests` and the box is empty
- **THEN** Esc puts `run the tests` in the box and leaves `add a test` queued

#### Scenario: Clear during the first turn
- **WHEN** the user presses Ctrl+C while the first turn is busy, the box is empty, and later queries are waiting
- **THEN** the queue is cleared, the turn stops, and those queries are not sent

### Requirement: A failed first turn still drains
When the first turn ends in an error or an interrupt, and the queue was not cleared, the next queued file query SHALL still be sent as its own turn.

#### Scenario: First turn fails
- **WHEN** the first turn ends with an error and `add a test` is still queued
- **THEN** `add a test` is sent as its own follow-up turn

### Requirement: Line reader runs each query
When stdin is a terminal, stdout is not, and the file yields two or more queries, each query SHALL be its own turn, in order. The line reader SHALL then wait for the next line.

#### Scenario: Three queries with stdout redirected
- **WHEN** stdin is a terminal, stdout is not, and the file yields `fix the parser`, `add a test`, and `/stats`
- **THEN** each query runs as its own turn, in that order, and the line reader waits

### Requirement: Model and resume
Startup queries SHALL NOT run unless a model is selected. The error SHALL be `model is required: set --model as provider/model-id, or set model in ~/.co/config.yaml`. With `--resume`, the queries SHALL run on the resumed session.

#### Scenario: No model
- **WHEN** stdin is a terminal, `--with-file` is set, and no model is selected
- **THEN** startup fails with `model is required: set --model as provider/model-id, or set model in ~/.co/config.yaml` and no query is sent

#### Scenario: Resume
- **WHEN** `--resume` names a session and `--with-file` yields queries
- **THEN** those queries run on that session
