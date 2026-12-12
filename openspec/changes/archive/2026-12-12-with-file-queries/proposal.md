# Proposal

## Why

`--with-file` sends the whole file as one user message, so a multi-step task arrives before the first step has run. A file of queries separated by `---` should start the first query and hold the rest until that turn ends, the same way a line typed during a turn waits on the steering queue.

## What Changes

- `--with-file` splits the file into queries on a line whose trimmed text is `---`. Each query is trimmed. A blank query is dropped. A file with no such line stays one query.
- One query keeps today's startup turn: it runs before the TUI opens, and the TUI shows the stored messages. `--with` stays one message and does not split. The two flags still cannot be combined. An empty file, a missing file, and piped stdin fail as they do today.
- Two or more queries, when stdin and stdout are both terminals: the TUI opens with the first query running and every later query on that session's steering queue, shown above the box in order. When the turn ends, the first queued query runs as its own turn and the others stay on the queue. Two file queries are not sent in one turn.
- A line the user sends during a turn is queued behind the lines already waiting. Each queued line is its own turn. Esc recalls the newest queued line. Ctrl+C while the turn is busy clears the queue, drops the lines still waiting, and stops the turn.
- The next queued query still runs when the turn errors or is interrupted, unless Ctrl+C already cleared the queue.
- Two or more queries, when stdin is a terminal and stdout is not: each query is its own turn, in order. The line reader then waits. Stdin that is not a terminal still fails before any query is sent.
- A selected model is still required before any of these turns. `--resume` runs them on the resumed session.
- User docs list `--with` and `--with-file`, including the separator.

## Capabilities

### New Capabilities

- `startup-prompt`: The user messages `co` sends before the prompt: one message from `--with`, and one or more queries from `--with-file`. Later queries wait on the queue, and each queued line is its own turn.

### Modified Capabilities

<!-- None. `session-history`, `compaction`, and `skills` do not specify the startup prompt. -->

## Impact

- `cmd/co/root.go`: split the file, keep the single-query path, and hand two or more queries to the TUI or the line reader.
- `cmd/co/repl.go`: when stdout is not a terminal, each query is its own turn before the line reader waits.
- `internal/tui/model.go`: enqueue every query after the first. `Dequeue` returns the oldest line as its own turn. A line typed during a turn is enqueued the same way.
- `cmd/co/cli_test.go`, `internal/tui` tests: separator cases, queue seeding, and the follow-up.
- `site/src/content/docs/setup/settings.md`: flag rows for `--with` and `--with-file`.
- `site/src/content/docs/use/sessions.md`: how a multi-query file starts.
