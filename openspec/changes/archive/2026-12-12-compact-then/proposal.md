# Proposal

## Why

`/compact` summarizes the conversation and then waits: the user must type their next prompt as a separate message. The summary is written before the next question is known, so it is generic compression: it must guess what every later turn needs, and it will reliably throw away something the next question needed. Query-aware compression is easier: if you know the next question, you know what to keep.

Compaction should happen only when the user says what to do next, and the summary should be written for that next step.

This assumes the next prompt builds on the latest context. `/compact-then` is for continuing the current line of work. Work that needs context from far back, or that is unrelated to the current thread, belongs in a new session.

## What Changes

- **BREAKING**: Rename `/compact` to `/compact-then`. `/compact` no longer exists.
- `/compact-then` requires a prompt argument. Without one it reports usage and does nothing. `/compact-then <prompt>` summarizes the conversation and then sends `<prompt>` as the next user turn.
- The summary is written for the prompt: the summary call is told which message the user will send next, fenced between `<prompt id="<token>">` and `</prompt id="<token>">` with a random token, and asked to keep exactly what that message needs and leave out what it does not.
- The summary is scoped to the prompt, not to every possible later turn. Earlier work the prompt does not need may be dropped.
- Compacting again summarizes the latest summary and the turns after it, as today. Each summary follows the current line of work.
- Guarantee, stated explicitly: the summary call carries no tool definitions, so the model cannot act during summarization. The instruction also forbids answering or performing the prompt.
- The reserved skill name `compact` is released and `compact-then` is reserved instead.
- User docs describe `/compact-then` instead of `/compact`.

## Capabilities

### New Capabilities
- `compaction`: Summarizing a session between turns: what the summary call sends, how the next prompt scopes it, what the summary must keep, and that the summary call cannot run tools or perform the prompt.

### Modified Capabilities
<!-- None. `session-history` covers transcript storage, listing, and resume; compaction behavior is not specified there and is not changed by this proposal. -->

## Impact

- `internal/command/parse.go`: rename the command, require the argument, carry the prompt in the parsed result.
- `internal/command/parse_test.go`: updated usage and parsing tests.
- `cmd/co/repl.go`: compact, then send the prompt as a turn.
- `internal/tui/model.go`, `internal/tui/picker.go`: the compact flow chains into a normal turn instead of only printing the summary.
- `internal/tui/compact_test.go`: updated flow tests.
- `internal/agent/compact.go`, `internal/agent/compact_test.go`: summary instruction built from the prompt with the fenced `<prompt>` block; random fence token generation.
- `internal/skill/skill.go`, `internal/skill/skill_test.go`: reserved name `compact` becomes `compact-then`.
- `site/src/content/docs/use/sessions.md`: command table, compaction paragraph, `/stats` paragraph, and slash-command list.
