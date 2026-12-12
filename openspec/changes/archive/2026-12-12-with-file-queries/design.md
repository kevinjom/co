# Design

## Context

See proposal.md — Why. Today `startupPrompt` in `cmd/co/root.go` returns one string. `runStartupPrompt` calls `session.Turn` before `repl`. On a TUI that turn is finished before `tui.Run`, and the TUI paints the stored messages. The steering queue is `steerQueue` on a tab. Lines typed while a turn is busy are enqueued there. `drainQueue` runs from `finishTurn` on success, error, and interrupt, and `Dequeue` returns the oldest line. That line is one turn. Esc recalls the newest line. Ctrl+C while busy and the box is empty clears the queue and cancels the turn. `startCLI` stdin is not a terminal, and a startup prompt on non-terminal stdin fails before any turn.

## Goals / Non-Goals

**Goals:**

- Split `--with-file` on a separator line and keep a one-query file on the current path.
- For two or more queries, enqueue every later query and show them above the box. `Dequeue` returns the oldest line as its own turn. A typed line is enqueued behind whatever is already waiting.
- Give the line reader one turn per query.

**Non-Goals:**

- Injecting a later query into the first turn's tool loop.
- Opening the TUI before a single-query startup turn.
- Treating `---` inside a fenced block differently from any other line.

## Decisions

### 1. Split in `cmd/co` before either UI

A function next to `startupPrompt` splits the file text. A separator is a line whose `TrimSpace` result is `---`. Each block is trimmed, and an empty block is dropped. `startupPrompt` keeps reading the file and rejecting a missing path, an empty path, and a body that yields no query. `--with` still returns one string and is not split. The mutual exclusion and the non-terminal stdin check stay where they are, before any turn.

Alternative considered: split inside the TUI. Rejected — the line reader needs the same queries, and the empty-file error has to happen before the UI.

### 2. One query keeps `runStartupPrompt`

When the split yields one query, `start` calls `runStartupPrompt` and then `repl`, as today. `tui.Run` is unchanged on that path. The turn still finishes before the TUI, and the TUI still shows stored messages.

Alternative considered: always open the TUI and start the query there. Rejected — a one-query file would start showing a live turn instead of a finished one.

### 3. Two or more queries on a TUI start inside `tui.Run`

`repl` passes the queries to `tui.Run` only when both streams are terminals and there are two or more. `Run`'s only caller is `repl`. The model stores the queries. `Init`, when a session is ready and the mode is chat, starts a turn for the first query and enqueues every later query, so they are all shown above the box. `steerQueue.Dequeue` returns the oldest line. `drainQueue` sends that line and leaves the rest. A line typed during a turn is enqueued the same way, so it is not sent with the line ahead of it. `start` does not call `runStartupPrompt` on this path, and it still refuses when the session is nil, with the existing model-required error, before `Run`.

`startTurn` does not parse slash commands, so a query is a user message. Esc recalls the newest queued line. Ctrl+C clears the queue, so the rest of the file is not sent.

Alternative considered: show only the next file query. Rejected — lines typed during a turn are all shown, and the file queries should be shown the same way. Sending them all in one turn is the separate mistake: the model would answer the rest of the file together.

Alternative considered: run the first query with `runStartupPrompt`, then seed the queue when the TUI opens. Rejected — the first turn would already be over, so the later queries would not be waiting during it.

### 4. Line reader uses one `Turn` per query

When stdin is a terminal, stdout is not, and there are two or more queries, `start` sends each query with `runStartupPrompt` before `lineRepl`. Each call is one `session.Turn`. The observer matches the line reader's: answer text on stdout, reasoning and tool lines on stderr. The queries are not passed through `runLineCommand`. A failed turn stops the rest. `lineRepl` then waits, as it does after a single startup turn.

`startCLI` cannot reach this path, because its stdin is not a terminal and the existing check fails first. The sequence is covered by a direct test of `runStartupQueries` against an httptest chat server.

### 5. Flag text and docs

The `--with-file` help text names the separator. `--with` stays "start with one user message". `site/src/content/docs/setup/settings.md` gains rows for both flags. `site/src/content/docs/use/sessions.md` says how a multi-query file starts. `docs/iterations/` is left as the record of an older commit.

## Risks / Trade-offs

- [A query that contains a line of `---`] → That line splits the file. The docs say so. Fenced blocks are not special.
- [Several queued lines share one turn] → Rejected. The model answers them as one batch. Each line is its own turn.
- [The first turn fails and the later queries still send] → Accepted. `finishTurn` already drains on error. Ctrl+C clears the queue first, so those queries are not sent.
- [The user recalls and edits a preloaded query] → The edited line is what gets sent. Same as a line they typed.
- [A multi-query file on a TUI shows a live first turn, while a one-query file finishes before the TUI] → Accepted. The queue only exists once the TUI is up, and the one-query path stays as it is.
- [Non-terminal stdin cannot script a multi-query file] → Unchanged. Startup prompts already require a terminal stdin.

## Migration Plan

None. A file with no separator line behaves as it does today. Rollback is reverting the change.
