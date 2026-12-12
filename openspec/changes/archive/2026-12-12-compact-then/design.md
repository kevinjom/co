# Design

## Context

See proposal.md — Why. Current state: `/compact` parses with no argument allowed (`internal/command/parse.go`), and both surfaces (REPL in `cmd/co/repl.go`, TUI in `internal/tui/model.go`) call `agent.Session.Compact(ctx)` and print the summary. The summary call in `internal/agent/compact.go` already sends no tool definitions (`ChatStream(ctx, model, request, nil, ...)`); this design keeps that and makes the guarantee explicit. The summary request is built from `wireLocked`, so a later compaction summarizes the latest summary and the turns after it; this design keeps that too. The TUI already has a normal turn path (`startTurn`, queue draining) and the line reader has one (`session.Turn` in `lineRepl`).

## Goals / Non-Goals

**Goals:**
- One command, `/compact-then <prompt>`, that summarizes for the prompt and immediately continues with it.
- The summary scoped to the prompt via a fenced, randomly tokened `<prompt>` block.
- Structural guarantees preserved and covered by tests: no tools on the summary wire; failure or cancellation leaves the session unchanged and does not send the prompt.

**Non-Goals:**
- Keeping context for prompts unrelated to the current line of work. Those belong in a new session.
- Rebuilding a summary from turns before the latest summary.
- Automatic or context-pressure-triggered compaction.
- Changing what a summary is stored as (still one `summary`-role message; earlier turns stay in the session).
- Migrations or backward compatibility for `/compact` — the project is unstable and the rename is intentional.

## Decisions

### 1. `Session.Compact` builds the scoped instruction; surfaces send the prompt
`Compact(ctx, prompt string)` appends the instruction (fixed text + fenced prompt) to the summary request. Storage, refusal conditions, and the no-tools call are unchanged. `Compact` does not send the prompt as a turn: each surface does that with its existing turn path after `Compact` returns successfully.
Alternative considered: surfaces build the instruction text and pass it to `Compact`. Rejected — the instruction and its fencing are agent concerns, and two copies would drift.
Alternative considered: `Compact` also runs the turn. Rejected — the TUI and line reader run turns differently (event pipe and queue vs. synchronous stdout), and the session would need both observers.

### 2. The prompt travels in the parsed command, not through the composer
`parse.go` replaces `cmdCompact` with `cmdCompactThen = "/compact-then"`; `KindCompact` carries `Arg` = the prompt (trimmed). Empty arg is a usage error at parse time, so surfaces never see an empty prompt.
The prompt is sent as a user message as-is and is not parsed again. `/compact-then /stats` sends the text `/stats` to the model; it does not run `/stats`. A skill name in the prompt behaves as in any typed message.
The picker (`internal/tui/picker.go`) already passes `KindCompact` through to `submit`; it needs no change unless the kind is renamed.

### 3. TUI: the prompt waits in the steering queue
The prompt is treated like a line typed during a turn. `startCompact(item, prompt)` marks the tab busy, appends the prompt to `item.queue`, and passes the prompt to `Compact`. While compacting, the prompt shows above the box with any lines typed after it; Esc recalls the newest line and Ctrl+C drops the queue and stops, as in any busy turn.
`finishCompact`:
- Success: render the summary block, then `drainQueue` as today. The prompt was queued first, so it is the first user message after the summary, followed by lines typed during compaction, in one turn.
- Canceled or deadline exceeded: render `interrupted` and drain as today. Ctrl+C already emptied the queue, so the prompt is not sent.
- Other error: render the error, remove the prompt from the queue if it is still there, and put `/compact-then <prompt>` in the box so Enter retries. Leave a draft in the box untouched; in that case the command is not restored. Drain the remaining lines as today.
The prompt is identified by its position: it is `queue[0]` when it has not been recalled, because nothing can be queued ahead of it. The tab records that it queued a compact prompt so a recalled-and-edited line is not mistaken for it.
Alternative considered: carry the prompt on `compactDoneMsg` and keep it out of the queue. Rejected — it hides the pending prompt from the user, and the success path would rebuild the ordering `drainQueue` already gives.
Alternative considered: a single combined agent call that summarizes and answers. Rejected — the summary must be stored before the turn starts (so the turn's wire is system + summary + prompt), and a combined call would store the summary request in the session.

### 4. Line reader sends the prompt through `session.Turn`
`runLineCommand` calls `session.Compact(ctx, prompt)` and prints the summary to stderr as today. On success the prompt runs through the same `session.Turn` path and output handling `lineRepl` uses for a typed line (extract that block into a helper used by both). It does not go back through `runLineCommand`. On failure the error is printed and the prompt is not sent; on cancellation the reader exits as today.

### 5. Fence token: random, call-scoped, on both tags
`crypto/rand`, lowercase hex, 8 chars, generated per `Compact` call. Both tags carry it:

```
<prompt id="a3f9c1d0">
...
</prompt id="a3f9c1d0">
```

A prompt containing `</prompt>` or `<prompt id="...">` does not end the block, because the closing tag needs the call's token. The token is not stored anywhere and carries no meaning.
Alternative considered: fixed delimiter lines (markdown style). Rejected — a prompt containing the closer would break the boundary. Alternative considered: escaping the prompt. Rejected — the random closer is enough, and the model sees the prompt exactly as typed.

### 6. Instruction text
The instruction scopes the summary to the prompt:

```
Summarize the conversation so far for the user's next message,
shown below. Later work continues from this summary and the
messages after it, without the earlier messages.

<prompt id="<token>">
<prompt text>
</prompt id="<token>">

The text between the prompt tags is the message the user will send
right after this summary. Keep what it needs, exactly: the user's
goal, decisions, files changed, facts from tool results, and the
recent working state it builds on. Leave out what it does not need.

Do not answer or perform the prompt. Summarize only.
Write plain prose. Do not call tools.
```

### 7. Reserved name
`internal/skill/skill.go`: `"compact"` leaves the reserved map, `"compact-then"` enters. A skill named `compact` becomes loadable; a skill named `compact-then` is skipped like other reserved names.

## Risks / Trade-offs

- [A later prompt unrelated to the compacted one finds its context missing] → Accepted. `/compact-then` assumes the next prompt builds on the latest context. Unrelated work belongs in a new session: `/new` in the TUI, restarting `co` in the line reader. The earlier turns stay in the transcript.
- [Repeated compaction loses facts an earlier summary dropped] → Accepted for the same reason; each summary follows the current line of work.
- [Model echoes or acts on the prompt during summarization] → No tools are sent, the response is stored only as summary text, and the instruction ends with "Do not answer or perform the prompt. Summarize only." Worst case is noisy summary text, visible to the user before the turn.
- [Prompt contains tag-like text] → The closing tag carries the random token. A chance collision is negligible.
- [BREAKING rename breaks user muscle memory] → Intentional per proposal; `/compact` reports an unknown command, and the docs name `/compact-then`.
- [User types while the TUI compacts] → The tab is busy, so typed lines queue behind the prompt as in any working turn. On success they follow the prompt in one turn; on failure they drain as today and the prompt returns to the box.
- [User recalls and edits the prompt while compacting] → The summary was written for the original text; the edited line is sent as an ordinary message. Accepted.

## Migration Plan

None. The project is pre-stability; `/compact` is removed outright. Rollback is reverting the change.

## Open Questions

- Exact usage-string wording for the TUI vs REPL error blocks (minor; follow existing `usage:` conventions).
