# 06 — MCP, update, and compact

Baseline commit: `bc99c2f63ba495b0c24615e660ba63395d92e421` (`bc99c2f`)

| | |
| --- | --- |
| Subject | Merge pull request #17 from kevinjom/feat/compact |
| Author | Kevin Fan |
| Date | 2026-11-27 12:48:29 +0800 |
| Branch | `main` |

This file describes what changed after [05](05-bash-and-handbook.md). The next iteration starts here:

```
git log --oneline bc99c2f63ba495b0c24615e660ba63395d92e421..HEAD
git diff bc99c2f63ba495b0c24615e660ba63395d92e421..HEAD
```

## What co is now

This range adds remote tooling (MCP), first-party update flow, clarification pauses, AGENTS guidance loading, per-session model switching behavior, session stats, and in-session compaction.

The notable feature commits in this range are:

- `e421582` `feat: session stats`
- `e81f6d9` `feat: support mcp servers`
- `acff9f5` `feat: sign in to MCP servers with OAuth`
- `27fdc1d` `feat: support update command to update co itself`
- `eca928a` `feat: pause and ask user a clarifying question`
- `71fcfda` `feat: support AGENTS.md`
- `5b1ef89` `fix: model should be set per session`
- `871c38a` `feat: /compact commmand to trigger conversation summary`

## Session stats

`co` now records and reports per-session usage counters. The stats path is surfaced in command and UI flows so users can inspect how many requests and tool loops each session consumed.

## MCP servers and OAuth

`co` can connect to MCP servers and expose their tools in chat turns. OAuth sign-in is supported for MCP servers that require authentication, so protected integrations can be used without leaving the workflow.

## Updating co

A new update command can download and replace the installed binary so users can move to the latest stable release from within `co`.

## Clarification pause

The agent loop can explicitly pause and ask a clarifying question when a turn is ambiguous. This makes unclear requests visible to the user instead of guessing and proceeding with low confidence.

## AGENTS.md

`co` now reads and applies project guidance from `AGENTS.md`, allowing repository-specific behavior and conventions to influence model instructions.

## Per-session model fix

Model selection is now scoped to each session. Changing the model in one session no longer leaks into other active sessions.

## /compact

`/compact` triggers a conversation summary for the current session so long chats can be compressed while preserving useful context.
