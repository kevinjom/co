---
title: Tools
description: The tools the model can call, and the directory limit on file tools.
---

The model can call the tools below. File tools stay inside the directory you started `co` in. A shell command does not. See [Bash](../../tools/bash/).

Language-server tools are registered when a supported server is on `PATH`. Today that server is `gopls`, for `.go` files. See [Language server](../../tools/lsp/).

MCP servers in `~/.co/mcp.yaml` add `mcp_search` and `mcp_call`. See [MCP](../../tools/mcp/).

| Tool | What it does |
| --- | --- |
| `list_dir` | Lists one directory level. `path` defaults to `.`. |
| `read_file` | Reads a window of a text file. Defaults to 2000 lines from line 1, and stops at 256 KiB. A window that stops early says `truncated: true`. A cut names the line and the column to continue from. An offset past the end returns the file from line 1 and says the offset is past the end. |
| `create_file` | Creates a file. Overwrites the path if it already exists. |
| `edit_file` | Replaces one snippet that appears once. Other bytes stay as they are. |
| `bash` | Runs a shell command. See [Bash](../../tools/bash/). |
| `ask_user` | Asks you one question, then continues the same turn. |
| `grep` | Searches with a Go regular expression. Skips `.git`. Returns at most 50 matches. |
| `web_search` | Searches DuckDuckGo. Defaults to 8 results, at most 10. |
| `web_fetch` | Fetches one `http` or `https` page and returns it as Markdown. |
| `lsp_definition` | Definition of the symbol at a line and column. |
| `lsp_references` | References to that symbol, including the declaration. |
| `lsp_hover` | Hover text from the language server. |
| `lsp_symbols` | Symbols in one file (`path`) or a workspace search (`query`). |
| `lsp_diagnostics` | Diagnostics for one file, or the workspace when `path` is omitted. |
| `mcp_search` | Searches the MCP servers in `~/.co/mcp.yaml`. |
| `mcp_call` | Calls one tool from an `mcp_search` hit. |

## Paths

`co` resolves each path the model passes to a file tool. A path that leaves the working directory is rejected, including a symlink that points outside it.

`create_file` creates a file and overwrites it when the path already exists. `edit_file` replaces one snippet that appears once in the file.

Line and column numbers start at 1. A language-server result may name a file outside the working directory. That result does not include the file body. Rename, formatting, and code actions are not tools.

## Questions

`ask_user` waits for your answer. The model then continues in the same turn.

The model may pass `options` when a short list would settle the question, and `multiple` when more than one option can apply. It prefixes one option with `(recommended)` only when it strongly prefers that option in this context. Otherwise the options stay unmarked. You can pick options and type your own words.

In the terminal interface, Up and Down move, Space selects, and Enter sends.

On the line reader, `co` prints the question on standard error, numbers the options, and waits at `reply: `. Reply with an option number, your own words, or both as `1 -- words`. When `multiple` is set, reply as `1 2 -- words`.

When standard input is not a terminal, the call returns `ask_user needs a terminal`.
