---
title: Sessions and commands
description: How to start co, the slash commands, and where transcripts are stored.
---

```sh
co
co --model ollama/qwen3:8b
co --resume latest
co --resume 20261102T120000Z-ab12 --no-history
co session list
```

With no model selected, a terminal opens the model picker. `/` lists commands there, so `/connect` can save a key before a model is chosen. Esc from that picker quits. Anything else exits and asks for `--model` or `model` in `~/.co/config.yaml`.

`--with text` sends that text as one user message before the prompt. `--with-file path` reads the file. A line whose text is `---` separates queries, and a blank query is dropped. One query is sent before the TUI opens, and the TUI shows the stored messages. Two or more open the TUI with the first query running and the rest on the queue above the box, in order. When a turn ends, the oldest queued line runs as its own turn and the rest stay on the queue. A line typed during a turn is queued the same way. Esc recalls the newest queued line. Ctrl+C while a turn is busy clears the queue and the queries still waiting. When stdin is a terminal and stdout is not, each query runs as its own turn, and the line reader waits after the last one. Stdin that is not a terminal is refused. `--with` and `--with-file` cannot be combined. A query is sent as typed, so `/stats` in the file is a message to the model.

Flags, environment variables, and `config.yaml` are on [Settings](../../setup/settings/).

## In the session

| Line | |
| --- | --- |
| `/models` | List configured models. In the TUI this opens a picker. |
| `/models provider/model-id` | Switch the model for the session on screen. The choice is saved to `~/.co/config.yaml`, unless `--config` was set. |
| `/connect` | List providers that accept an API key. |
| `/connect provider` | Save an API key for that provider. |
| `/new` | Start another session in the TUI, on the model of the session on screen, and show it. Other sessions keep running. |
| `/sessions` | Switch the session on screen. In the TUI this opens a picker. |
| `/theme` | List palettes. In the TUI this opens a picker. |
| `/theme name` | Switch the palette. The choice is saved to `~/.co/config.yaml`, unless `--config` was set. |
| `/skill` | List skills. In the TUI this opens a picker. Choosing one inserts `/name` and leaves the cursor after it. |
| `/name` | Use that skill for this turn. Type the rest of the message, then send. |
| `/stats` | Show counts for this session: user turns, assistant answers, tool calls, and provider-reported tokens. |
| `/reasoning-effort` | List reasoning efforts. In the TUI this opens a picker. The level in use is shown beside the model name. |
| `/reasoning-effort level` | Use that level for later requests in this session. The next launch starts at `high` again. |
| `/compact-then prompt` | Summarize the conversation for that prompt, then send the prompt as the next turn. The summary keeps what the prompt needs from the latest context. Work unrelated to the current thread belongs in a new session. The earlier turns stay on screen and in the transcript. Later requests send the summary instead of those turns. |
| `exit`, `quit` | Leave. When a transcript was written, `co` prints the id to resume. |

A skill is a directory with a `SKILL.md` file, as in the [Agent Skills specification](https://agentskills.io/specification). `co` reads `<working directory>/.agents/skills/<name>/SKILL.md`, `~/.co/skills/<name>/SKILL.md`, and `~/.agents/skills/<name>/SKILL.md` at startup. The same name in an earlier root wins: the working directory, then `~/.co/skills`, then `~/.agents/skills`. The system prompt lists each skill's name and description. A message that names `/name` follows that skill for that turn only. `co` does not run scripts from a skill.

`co` also reads the closest [`AGENTS.md`](https://agents.md/) from the working directory up through the git root, and adds that file to the system prompt. The git root is the nearest directory that contains a `.git` entry, and that directory is included. Outside a git repository, only `<working directory>/AGENTS.md` is read. A closer empty, non-text, or unreadable file leaves the prompt unchanged and hides any parent file. There is no `~/.co/AGENTS.md`. Tool rules still apply, and the user's message wins when it conflicts with the file. `co` does not run commands from the file on its own.

`/new` and `/sessions` are TUI commands. The line reader keeps a single session.

`/stats` counts that session, including messages loaded with `--resume`. A user message is a user turn. An assistant message that has text is an assistant answer. A tool result is a tool call. Input and output tokens are the sums the provider reported for each model request. Context is the input size of the latest of those requests. The request that names the session is not included. A `/compact-then` summary counts in the token lines and as context when it is the latest request. It is not a user turn or an assistant answer. When no request reported usage, the token lines say `unknown`. When some did and some did not, the total is marked `incomplete`. Switching models keeps one set of totals. The TUI writes the block into the transcript. The line reader prints it on stderr.

`/compact-then prompt` runs between turns. The current model writes the summary for that prompt, and that request is not stored as a turn. The prompt is then sent as the next turn. The summary keeps what the prompt needs from the latest context, and later requests send the summary instead of the earlier turns. Compacting again summarizes the summary and the turns since the last one. The earlier turns remain in the transcript, on screen, and after `--resume`. The line reader prints the summary on stderr. A prompt about something other than the current thread belongs in a new session.

In the TUI, Tab completes slash commands. Typing `/` lists them in two groups, `commands` and `skills`. The command group is `/models`, `/connect`, `/new`, `/sessions`, `/stats`, `/compact-then`, `/reasoning-effort`, `/theme`, and `/skill`. The skills group is one `/name` for each skill. Up and down move through the names, and the headings stay put. Enter runs a command. Tab or Enter on a skill inserts `/name` and leaves the cursor after it, the same way `@` inserts a file, so the rest of the turn can be typed before it is sent. Ctrl+J inserts a newline, and Ctrl+C quits. Typing `@` opens a fuzzy file list for this directory. The text after `@` is the query. Up and down move, Tab or Enter inserts `@path`, and Esc closes the list. The list skips `.git` and paths excluded by `.gitignore`. The transcript fills the terminal, with a session list on the right when the terminal is at least 60 columns wide. Each row is a status icon and the session title. The icon animates while that session is working. The list is only the sessions opened in this TUI. The mouse wheel, trackpad, PgUp, and PgDn scroll the transcript, and it stays pinned to the bottom until you scroll up. Ctrl+C during a turn stops that turn. Other sessions keep going. Ctrl+C while the session on screen is idle quits.

When stdin or stdout is not a terminal, the prompt is `> ` on stderr. The answer is written to stdout. Reasoning and tool lines go to stderr.

## Sessions

Each directory gets its own session transcripts:

```
~/.co/projects/<project>/sessions/<id>/transcript.jsonl
```

`<project>` is the absolute path with each hyphen written as `--` and each separator written as `-`, so two directories cannot share a folder. A transcript stored with the older key, where only separators became `-`, is still listed and resumed. The transcript is mode `0600` and is created on the first completed message, so quitting before that leaves nothing behind. Each session opened in the TUI gets its own directory. `--resume latest` opens the most recently modified transcript for this directory as the first session. A trailing partial line, from a crash during a write, is dropped. The on-disk list below is not the TUI panel. A file at `sessions/<id>.jsonl` is not read.

A picture pasted with `Ctrl+V` is stored in the session directory, not in the project directory:

```
~/.co/projects/<project>/sessions/<id>/images/<time>.png
```

The file is mode `0600`. The pasted name goes into the composer, and it becomes an image part on the next message. An `@` mention of an image file in the working directory becomes an image part the same way. Nothing is written into the working directory, so `Ctrl+V` leaves the project clean. Pictures need session history, so `no-history` turns them off. `@` of a project image still works then, because that file is already in the working directory.

```sh
co session list
co session list --limit 5
```

`co session list` prints the newest sessions for this directory, 20 by default. `--limit`, `-n`, and `CO_LIMIT` set how many. The first row is the session `--resume latest` would open. Each row is the id, the last update time in UTC, the latest model, and the title. The transcript stores a title with the first prompt: the first line, at most ten words. As soon as that prompt is sent, a background request asks the model for a short name.
