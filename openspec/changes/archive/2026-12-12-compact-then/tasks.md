# Tasks

## 1. Command parsing

- [x] 1.1 In `internal/command/parse.go`, replace `/compact` with `/compact-then`, carry the prompt in `Arg`, and return `usage: /compact-then <prompt>` for an empty arg. Update the `Parse` doc comment and `internal/command/parse_test.go` for the new name, the required argument, `/compact` no longer recognized, and the completion lists (`go test ./internal/command/`).

## 2. Agent: scoped summary call

- [x] 2.1 Change `Session.Compact` in `internal/agent/compact.go` to take the prompt; build the instruction per design decision 6, with an 8-char lowercase hex token from `crypto/rand` per call on both the opening and closing tags. Keep no tool definitions on the wire, the `wireLocked` input, and the existing storage and refusal behavior. Update `internal/agent/compact_test.go`: the instruction contains the fenced prompt with matching tokens, tokens differ between calls, a prompt containing `</prompt>` stays inside the block, the stored session has no copy of the instruction, and refusal cases are unchanged. Replace `TestCompactInstructionNamesWhatToKeep` phrases to match the new text (no "Keep what is still unfinished.") (`go test ./internal/agent/`).

## 3. Reserved skill name

- [x] 3.1 In `internal/skill/skill.go`, replace `compact` with `compact-then` in the reserved map. Add a test in `internal/skill/skill_test.go` that a skill named `compact-then` is skipped and one named `compact` loads (`go test ./internal/skill/`).

## 4. Line reader

- [x] 4.1 In `cmd/co/repl.go`, extract the `session.Turn` call and its output handling from `lineRepl` into a helper. In `runLineCommand`, pass `parsed.Arg` to `Compact`, print the summary as today, then run the prompt through that helper without parsing it again. On failure print the error and do not send the prompt; on cancellation exit as today. Verify by running the line reader: `/compact-then` shows usage, `/compact` is unknown, and a successful compact-then answers the prompt as a turn.

## 5. TUI

- [x] 5.1 In `internal/tui/model.go`, pass the prompt from the parsed command to `startCompact`, which appends it to `item.queue`, records on the tab that a compact prompt is queued, and passes it to `Compact`. In `finishCompact`, on success render the summary block and drain the queue as today; on cancel render `interrupted` and drain as today; on other errors render the error, remove the prompt if it is still `queue[0]`, put `/compact-then <prompt>` in the box when the box is empty, then drain the rest. Clear the tab's record on every outcome. Update `internal/tui/picker.go` only if the kind is renamed. Update `internal/tui/compact_test.go`: the prompt shows in the queue while compacting, success starts a turn whose first user line is the prompt, a line queued during compaction follows it, cancellation does not send it, failure puts the command back in the box and sends other queued lines, and busy and no-model refusals are unchanged (`go test ./internal/tui/`).

## 6. Docs

- [x] 6.1 In `site/src/content/docs/use/sessions.md`, replace `/compact` with `/compact-then <prompt>` in the command table, the compaction paragraph, the `/stats` paragraph, and the slash-command list. State that the summary is written for the prompt, that the prompt runs as the next turn, and that unrelated work belongs in a new session.

## 7. Integration check

- [x] 7.1 Run `make test` (or `go test ./...`) and `go vet ./...`; exercise `/compact-then fix the failing tests` end to end in the TUI and confirm the summary block appears, the prompt runs as a turn with tools, and `/compact` is unknown.

## Workflow follow-up

- Archive the change with `openspec-archive-change` once implemented and verified.
