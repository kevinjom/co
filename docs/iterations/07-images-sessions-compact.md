# 07 — Images, sessions, and compact

Baseline commit: `a14b464254ba2f8a05d51eaa4047e8a83a11b1fe` (`a14b464`, tag `v0.3.1`)

| | |
| --- | --- |
| Subject | Merge pull request #24 from kevinjom/feat/agent-skills |
| Author | Kevin Fan |
| Date | 2026-12-12 17:42:37 +0800 |
| Branch | `main` |

This file describes what changed after [06](06-mcp-update-compact.md). The next iteration starts here:

```
git log --oneline a14b464254ba2f8a05d51eaa4047e8a83a11b1fe..HEAD
git diff a14b464254ba2f8a05d51eaa4047e8a83a11b1fe..HEAD
```

## What co is now

This range adds a startup prompt, pictures in a turn, a per-session reasoning effort, one directory per session, query-scoped compaction, and skills loaded from the home directory. `/compact` is an unknown command. A transcript left at `sessions/<id>.jsonl` stays where it is.

The notable feature commits in this range are:

- `8132ad1` `feat: support startup prompt with --with`
- `bb056de` `feat: support supply prompt from a file`
- `dffdb4e` `feat: support image in user input`
- `337430e` `feat: support change reasoning effort during session`
- `5add943` `refactor: restructuring how session data is stored`
- `b026273` `feat(breaking change): query aware compaction`
- `7b8bff7` `fix: some tool and agent loop issues`
- `9a68f7d` `feat: support agent skills from home directory`

## Startup prompt

`co --with '...'` and `co --with-file path` send one user message before the prompt. The two flags together fail with `--with and --with-file cannot be used together`. A prompt that is empty after trimming fails. `--with-file` reads that path and uses the trimmed file. A missing file fails as `reading --with-file: ...`.

Piped stdin fails with `startup prompt cannot be combined with piped stdin`. A model has to be selected already, with `--model` or `model` in config. Without one the error is `model is required: set --model as provider/model-id, or set model in ~/.co/config.yaml`.

On a terminal the turn finishes before the TUI opens, and the TUI shows the stored messages. Reasoning and tool lines from that turn are not printed while it runs. When stdout is not a terminal, the answer goes to stdout and reasoning and tool lines go to stderr, then the line reader waits for the next line.

## Pictures

In the TUI, Ctrl+V pastes a picture from the clipboard. Paste is macOS only. `pngpaste` is tried first. When it is missing or returns nothing, `osascript` reads a PNG from the pasteboard. Any other system reports `image paste needs macOS`. A clipboard with no PNG reports `clipboard has no image`.

The picture is written under the session:

```
~/.co/projects/<project>/sessions/<id>/images/<time>.png
```

`<time>` is the local time `20060102-150405`. A second paste in the same second is `<time>-1.png`, then `-2`, up to 999. The file is mode `0600` and the directory is mode `0700`. The composer receives the bare file name, with a space after it. Nothing is written into the working directory.

One message holds at most 4 pictures. A fifth paste says `at most 4 images per message`. A paste during a turn says `wait for the turn to finish`. With `no-history` there is no session directory, and the note is `images need session history, which is off`.

An `@path` whose extension is `.png`, `.jpg`, `.jpeg`, `.gif`, or `.webp` becomes an image part the same way. The path has to stay inside the working directory. A symlink that leaves it is refused. A file that is gone is skipped, and the turn still runs. An `@` mention of a picture already in the working directory still works when `no-history` is set.

The stored message keeps the text as typed. On the request, each image is an `image_url` part with a data URL. A pasted bare name is rewritten to the absolute path of the file, so the model is told where it is. An `@` path is left as written. Images attach to the first line of the turn. A text-only message stays a plain string.

## Reasoning effort

`/reasoning-effort` lists `low`, `medium`, and `high`. `/reasoning-effort level` uses that level for later requests in this session. The default is `high`. The next launch starts at `high` again. The choice is not written to config.

The TUI shows the level beside the model name. The line reader prints `reasoning effort <level>`.

`reasoning_effort` is sent only when the provider's compat includes it. A provider that omits the field keeps omitting it. An empty level is ignored. Ollama maps the field onto thinking and rejects models that lack it, such as `qwen3-coder`. That rejection is sent once more without the field.

## Session directories

A transcript is a file inside a session directory:

```
~/.co/projects/<project>/sessions/<id>/transcript.jsonl
```

`<project>` writes each hyphen in the absolute path as `--` and each separator as `-`, so `/Users/a/b-c` and `/Users/a-b/c` stay distinct. A transcript stored under the older key, where only separators became `-`, is still listed and resumed.

`sessions/` and each session directory are mode `0700`. The transcript is mode `0600` and is created on the first stored record. A session that stores nothing and receives no pasted picture leaves no directory.

`co session list` includes a directory only when its name is a valid session id and it contains `transcript.jsonl`. A valid id is letters, digits, `-`, `_`, and `.`, and is not `.` or `..`. A file at `sessions/<id>.jsonl` is not opened, moved, or deleted, and `--resume <id>` reports that the session was not found. `--resume <id>.jsonl` drops the suffix and opens `sessions/<id>/transcript.jsonl`. `--resume latest` opens the transcript with the newest modification time. Two transcripts with the same time use the lexicographically greater id.

## /compact-then

`/compact-then <prompt>` is the compaction command. `/compact` is an unknown command. `/compact-then` with no prompt reports `usage: /compact-then <prompt>` and leaves the session unchanged.

The current model writes a summary scoped to that prompt. The summary request carries no tools. The instruction fences the prompt:

```
<prompt id="<token>">
<prompt>
</prompt id="<token>">
```

`<token>` is 8 random hex characters, new for each call. The instruction says to keep what the prompt needs, including the recent working state it builds on, and to leave out what the prompt does not need. It also says not to answer or perform the prompt.

The summary is stored with role `summary`. The request that asked for it is not stored. The earlier turns stay in the transcript, on screen, and after `--resume`. Later requests send the system prompt, then one user message that begins `The conversation so far was summarized. Continue from this summary.` followed by the summary text, then the messages stored after the summary. Compacting again summarizes that summary and the turns since it. Turns before the latest summary are not sent.

The prompt is then sent as the next user message, as typed. `/compact-then /stats` sends `/stats` to the model, and the stats command does not run. The turn after the summary has tools.

Compaction is refused when there is no model, when a turn is running, when no turn since the latest summary is stored, or when an assistant tool call has no tool result. A refused, failed, or canceled compaction leaves the session unchanged and does not send the prompt. In the TUI a failed summary puts `/compact-then <prompt>` back into an empty composer. While compacting, the prompt sits in the queue. A line typed during a successful compaction is sent after the prompt, in the same turn.

The line reader prints the summary on stderr.

## Skills at home

At startup `co` reads three skill roots, each one directory deep. The working directory wins, then `~/.co/skills`, then `~/.agents/skills`. A missing root adds nothing.

| Root | Recorded directory |
| --- | --- |
| `<working directory>/.agents/skills/<name>/SKILL.md` | `.agents/skills/<name>` |
| `~/.co/skills/<name>/SKILL.md` | none |
| `~/.agents/skills/<name>/SKILL.md` | none |

A home skill's prompt says `Skill <name> is active.` and names no path. A project skill still says its files are in `.agents/skills/<name>/`. Reserved command names are skipped in every root, including `compact-then` and `reasoning-effort`.

## Tools and the loop

`read_file` still returns a window of at most 32 KiB, 200 lines by default. A line that does not fit is returned from its start, and the result adds:

```
cut: <line>
column: <byte>
```

Passing that column back reads the rest of the line. Column counts bytes from 1 and snaps forward to a rune boundary. A canceled read stops on the next line of the scan.

`edit_file` treats a `\n` in `old_string` as a match for a CRLF file and writes the replacement with the file's line endings. Bytes outside the snippet stay as they were.

`list_dir` marks a symlink whose target is a directory as `dir`.

A shell command killed by a timeout or a cancel keeps the output it already printed, then `stopped:` and the exit code. The tool is still reported as failed.

After the tool-round cap, the last response is requested with no tools. Tool calls in that response are dropped before it is stored. When that response has no text, the stored reply is `Tool round limit reached.` The next turn has no dangling tool call.

The language-server stderr reader drains in 32 KiB reads, so a long line no longer fills the pipe and blocks the server.

The `@` picker applies `.gitignore` from parent to child, and the later rule wins. A nested `!keep.log` un-ignores a parent `*.log`.

## Smaller changes

A clarifying question wraps to the width of the transcript. Option rows stay on one line, with `· N more` when the list runs past the screen.

`co update` redraws one progress line on a terminal stderr, `downloading <tag>...`, and clears it before `updated <path> to <tag>`. A failure leaves that line in place. Piped stderr is unchanged.
