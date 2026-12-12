---
title: Sessions
description: Start co, run commands, and find saved transcripts.
---

A session is one conversation in the directory where you started `co`. Each directory keeps its own transcripts.

```sh
co
co --model ollama/qwen3:8b
co --resume latest
co --resume 20261102T120000Z-ab12 --no-history
co session list
```

Flags, environment variables, and `config.yaml` are on [Settings](../../setup/settings/).

## Start

With no model selected, a terminal on both standard input and standard output opens the model picker. `/` lists commands there, so you can run `/connect` and save a key before choosing a model. Esc in that picker quits.

Any other start, with no model selected, exits and asks for `--model` or for `model` in `~/.co/config.yaml`.

## First messages

`--with text` sends that text as one user message before the prompt.

`--with-file path` reads user messages from a file. A line whose text is `---` separates queries. A blank query is dropped. The two flags cannot be combined. Neither flag can be combined with a pipe on standard input: `co` exits with `startup prompt cannot be combined with piped stdin`. Each query is sent as typed, so a line such as `/stats` in the file is a message to the model, not a command.

In the terminal interface, one query is sent before the interface opens, and the stored messages are on screen. Two or more queries open the interface with the first query running and the rest queued above the input, in order. When a turn ends, the oldest queued line runs as its own turn and the rest stay queued. A line you type during a turn is queued the same way. Esc recalls the newest queued line into the input.

Ctrl+C while a turn is running stops that turn, clears the queue, and drops queries that have not started. Other sessions keep running. Ctrl+C while the session on screen is idle quits.

On the line reader, each query runs as its own turn, and the prompt waits after the last one.

## Commands

In the terminal interface, type `/` to list commands. Tab completes a name. The list has two groups, `commands` and `skills`. Up and Down move through the names. The headings stay put. Enter runs the highlighted command.

| Command | Effect |
| --- | --- |
| `/models` | List configured models. In the terminal interface this opens a picker. |
| `/models provider/model-id` | Switch the model for the session on screen. The choice is saved to `~/.co/config.yaml`, unless you passed `--config`. |
| `/connect` | List providers that accept an API key. |
| `/connect provider` | Save an API key for that provider. |
| `/new` | Start another session on the model of the session on screen, and show it. Other sessions keep running. Terminal interface only. |
| `/sessions` | Switch the session on screen. In the terminal interface this opens a picker. Terminal interface only. |
| `/theme` | List palettes. In the terminal interface this opens a picker. |
| `/theme name` | Switch the palette. The choice is saved to `~/.co/config.yaml`, unless you passed `--config`. |
| `/skill` | List skills. In the terminal interface this opens a picker. Choosing one inserts `/name` and leaves the cursor after it. |
| `/name` | Use that skill for this turn. Type the rest of the message, then send. |
| `/stats` | Show counts for this session. |
| `/reasoning-effort` | List reasoning efforts. In the terminal interface this opens a picker. The level in use is shown beside the model name. |
| `/reasoning-effort level` | Use that level for later requests in this session. The next launch starts at `high` again. |
| `/compact-then prompt` | Summarize the conversation for that prompt, then send the prompt as the next turn. |
| `exit`, `quit` | Leave. When a transcript was written, `co` prints the id to resume. |

The command group is `/models`, `/connect`, `/new`, `/sessions`, `/stats`, `/compact-then`, `/reasoning-effort`, `/theme`, and `/skill`. The skills group is one `/name` for each skill. Tab or Enter on a skill inserts `/name` and leaves the cursor after it, the same way `@` inserts a file path, so you can type the rest of the turn before sending it.

`/new` and `/sessions` are terminal-interface commands. The line reader keeps a single session.

### Stats

`/stats` counts the session on screen, including messages loaded with `--resume`.

| Line | What it counts |
| --- | --- |
| User turns | User messages. |
| Assistant answers | Assistant messages that have text. |
| Tool calls | Tool results. |
| Tokens | Input and output tokens the provider reported for each model request. |
| Context | The input size of the latest of those requests. |

The request that names the session is not included. A `/compact-then` summary counts in the token lines, and as context when it is the latest request. It is not a user turn or an assistant answer.

When no request reported usage, the token lines say `unknown`. When some did and some did not, the total is marked `incomplete`. Switching models keeps one set of totals.

The terminal interface writes the block into the transcript. The line reader prints it on standard error.

### Compact

`/compact-then prompt` runs between turns. The current model writes a summary for that prompt. That request is not stored as a turn. The prompt is then sent as the next turn.

The summary keeps what the prompt needs from the latest context. Later requests send the summary in place of the earlier turns. Compacting again summarizes the summary plus the turns since the last compact.

The earlier turns stay on screen, in the transcript, and after `--resume`. The line reader prints the summary on standard error.

A prompt about something other than the current thread belongs in a new session.

## Skills

A skill is a directory with a `SKILL.md` file, as in the [Agent Skills specification](https://agentskills.io/specification). `co` reads these directories at startup:

1. `<working directory>/.agents/skills/<name>/SKILL.md`
2. `~/.co/skills/<name>/SKILL.md`
3. `~/.agents/skills/<name>/SKILL.md`

The same name in an earlier directory wins. The working directory wins over `~/.co/skills`, which wins over `~/.agents/skills`.

The system prompt lists each skill's name and description. A message that starts with `/name`, or with `/skill name`, follows that skill for that turn only. `co` does not run scripts from a skill.

## AGENTS.md

`co` reads the closest [`AGENTS.md`](https://agents.md/) from the working directory up through the git root, and adds that file to the system prompt. The git root is the nearest directory that contains a `.git` entry, and that directory is included. Outside a git repository, `co` reads only `<working directory>/AGENTS.md`.

A closer file that is empty, non-text, or unreadable leaves the prompt unchanged and hides any parent file. There is no `~/.co/AGENTS.md`.

Tool rules still apply. When your message conflicts with the file, your message wins. `co` does not run commands from the file on its own.

## Terminal interface

The transcript fills the terminal. When the terminal is at least 60 columns wide, a session list sits on the right. Each row is a status icon and the session title. The icon animates while that session is working. The list shows only the sessions opened in this process.

The mouse wheel, trackpad, PgUp, and PgDn scroll the transcript. It stays pinned to the bottom until you scroll up.

Ctrl+J inserts a newline.

| Key | Effect |
| --- | --- |
| `/` | List commands and skills. |
| Tab | Complete a command, or insert the highlighted skill or file. |
| Enter | Run the highlighted command, insert the highlighted skill or file, or send the line. |
| Up, Down | Move through the open list. |
| Esc | Close the file list, leave the model picker, or recall the newest queued line. |
| Ctrl+J | Insert a newline. |
| Ctrl+C | Stop the turn on screen, or quit when that session is idle. |
| Ctrl+V | Paste an image into the composer. |

### Files

Type `@` to open a fuzzy file list for this directory. The text after `@` is the query. Up and Down move, Tab or Enter inserts `@path`, and Esc closes the list. The list skips `.git` and paths excluded by `.gitignore`.

An `@` mention of an image file in the working directory becomes an image on the next message.

## Line reader

When either standard input or standard output is not a terminal, `co` uses a line reader and a single session. The answer is written to standard output. Reasoning and tool lines go to standard error.

When standard input is a terminal, the prompt is `> ` on standard error. When standard input is a pipe, `co` reads lines until the pipe ends and does not print a prompt.

## Transcripts

```
~/.co/projects/<project>/sessions/<id>/transcript.jsonl
```

`<project>` is the absolute path of the directory, with each hyphen written as `--` and each separator written as `-`. Two directories cannot share a folder. A transcript stored with the older key, where only separators became `-`, is still listed and can be resumed.

The transcript is mode `0600`. `co` creates it on the first completed message, so quitting before that leaves nothing behind. Each session opened in the terminal interface gets its own directory.

`--resume latest` opens the most recently modified transcript for this directory as the first session. A trailing partial line, from a crash during a write, is dropped. A file at `sessions/<id>.jsonl` is not read. The list in the terminal is the sessions opened in this process, not this directory of files.

## Images

A picture pasted with Ctrl+V is stored in the session directory:

```
~/.co/projects/<project>/sessions/<id>/images/<time>.png
```

The file is mode `0600`. The pasted name goes into the composer and becomes an image on the next message. Nothing is written into the working directory.

Pictures need session history. `no-history` turns pasted pictures off. An `@` mention of an image that is already in the working directory still works with `no-history`.

## List saved sessions

```sh
co session list
co session list --limit 5
```

`co session list` prints the newest sessions for this directory, 20 by default. `--limit`, `-n`, and `CO_LIMIT` set how many. The first row is the session `--resume latest` would open.

Each row is the id, the last update time in UTC, the latest model, and the title. The transcript stores a title with the first prompt: the first line, at most ten words. As soon as that prompt is sent, a background request asks the model for a short name.
