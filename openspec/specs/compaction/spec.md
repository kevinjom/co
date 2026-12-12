# compaction Specification

## Purpose

Summarizing a session between turns: what the summary call is sent, how the next prompt scopes it, what the summary must keep, and the guarantees that the summary call neither runs tools nor performs the prompt.

## Requirements

### Requirement: Compact-then command form
`/compact-then <prompt>` SHALL be the only compaction command. `/compact` SHALL NOT be recognized. Invoked without a prompt, `/compact-then` SHALL report its usage and SHALL leave the session unchanged.

#### Scenario: Command with prompt
- **WHEN** the user runs `/compact-then fix the failing tests`
- **THEN** the system summarizes the session and continues with the prompt (see "Summary then next turn")

#### Scenario: Command without prompt
- **WHEN** the user runs `/compact-then` with no prompt
- **THEN** the system reports `usage: /compact-then <prompt>` and the session is unchanged

#### Scenario: Old command name
- **WHEN** the user runs `/compact`
- **THEN** the system reports that it does not recognize the command

### Requirement: Summary then next turn
`/compact-then <prompt>` SHALL store the summary first, then SHALL send `<prompt>` as the next user message in a normal turn. The prompt SHALL be sent as typed and SHALL NOT be run as a command. Later requests SHALL send the system prompt, the summary, and messages stored after it.

#### Scenario: Summary precedes the prompt
- **WHEN** `/compact-then fix the failing tests` completes summarization
- **THEN** the prompt is the first user message after the summary, and the model answers it as a normal turn

#### Scenario: Prompt runs as a full turn
- **WHEN** the model works on the prompt after compaction
- **THEN** the turn has tools available and behaves like any other turn

#### Scenario: Prompt that looks like a command
- **WHEN** the user runs `/compact-then /stats`
- **THEN** `/stats` is sent to the model as the user message, and the stats command does not run

#### Scenario: Prompt waits in the queue
- **WHEN** the TUI is compacting for `/compact-then fix the failing tests`
- **THEN** `fix the failing tests` is shown in the session's queue, like a line typed during a turn

#### Scenario: Lines typed during compaction
- **WHEN** the user sends another line while the TUI is compacting, and summarization succeeds
- **THEN** the prompt is sent first, followed by that line, in one turn

### Requirement: Prompt scopes the summary
The summary request SHALL carry an instruction that embeds the prompt between a `<prompt id="<token>">` line and a `</prompt id="<token>">` line, where `<token>` is a random fencing token generated for that call. The instruction SHALL tell the model that the fenced text is the user's next message, SHALL ask it to keep exactly what that message needs, including the recent working state it builds on, and SHALL allow it to leave out what that message does not need.

#### Scenario: Fenced prompt in the summary request
- **WHEN** the summary call is built for `/compact-then fix the failing tests`
- **THEN** the instruction contains `<prompt id="<token>">`, then `fix the failing tests`, then `</prompt id="<token>">` with the same token

#### Scenario: Token is random per call
- **WHEN** two compact-then calls are made
- **THEN** each call's fencing token differs from the other's

#### Scenario: Prompt containing a closing tag
- **WHEN** the prompt contains the line `</prompt>`
- **THEN** the whole prompt, including that line, is inside the fenced block, and the block ends only at `</prompt id="<token>">`

#### Scenario: Unneeded earlier work may be dropped
- **WHEN** the summary call is built
- **THEN** the instruction allows leaving out what the prompt does not need, and does not require keeping earlier work unrelated to the prompt

### Requirement: Later compaction builds on the latest summary
A summary request SHALL send the system prompt, the latest summary, and the messages stored after it, followed by the instruction. Turns before the latest summary SHALL NOT be sent.

#### Scenario: Compacting twice
- **WHEN** the user runs `/compact-then` in a session that already has a summary
- **THEN** the summary request contains the latest summary and the messages after it, and none of the turns before that summary

### Requirement: Summary call carries no tools
The summary request SHALL be sent with no tool definitions. The response to the summary request SHALL NOT be stored as a session turn; only the summary text is stored. The original turns SHALL remain in the session.

#### Scenario: Model cannot act during summarization
- **WHEN** the summary call is sent
- **THEN** no tool definitions are included, so the model cannot call a tool

#### Scenario: Summary request stays out of the session
- **WHEN** the summary call finishes
- **THEN** the stored session contains the summary message and the pre-existing turns, and no copy of the instruction or the fenced prompt

### Requirement: Refusals leave the session unchanged
Compaction SHALL be refused when there is no selected model, when a turn is running on the session, when no turn since the latest summary is stored, or when an assistant tool call has no tool result yet. A refused, failed, or canceled compaction SHALL leave the session unchanged and SHALL NOT send the prompt as a turn.

#### Scenario: Turn in progress
- **WHEN** the user runs `/compact-then fix the failing tests` while a turn is running
- **THEN** the system reports that it must wait for the turn to finish and the session is unchanged

#### Scenario: Open tool exchange
- **WHEN** the user runs `/compact-then fix the failing tests` while an assistant tool call has no tool result
- **THEN** the system reports that it must wait for the turn to finish and the session is unchanged

#### Scenario: Failure does not send the prompt
- **WHEN** the summary request fails
- **THEN** the prompt is not sent and the session is unchanged

#### Scenario: Failure returns the command to the box
- **WHEN** the summary request fails in the TUI and the box is empty
- **THEN** the prompt is removed from the queue, the box contains `/compact-then <prompt>`, and other queued lines are sent as a follow-up turn

#### Scenario: Cancellation does not send the prompt
- **WHEN** the user cancels during summarization
- **THEN** the prompt is not sent and the session is unchanged
