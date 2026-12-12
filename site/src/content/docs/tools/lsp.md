---
title: Language server
description: How co uses a language server for definitions, references, hover, symbols, and diagnostics.
---

`co` speaks the Language Server Protocol as a client. The model calls it the same way it calls `grep`: for definitions, references, hover, symbols, and diagnostics. Rename, formatting, and code actions are not tools.

The tools are registered when at least one supported server binary is on `PATH`. The supported server is `gopls`, for `.go` files. If `gopls` is not on `PATH`, `co` logs `language tools disabled` and the model keeps using `grep`.

When the tools are available, `co` tells the model to prefer them over `grep` for definitions, references, and diagnostics. For a file you named, it tells the model to `read_file` first, to use `lsp_symbols` or `lsp_diagnostics` for that file, and to use `lsp_definition`, `lsp_references`, or `lsp_hover` once a line and column are known.

## Tools

Line and column start at 1. The column counts Unicode code points. Results are capped at 50 entries. A capped result says `truncated: true`.

| Tool | Arguments | Server method |
| --- | --- | --- |
| `lsp_definition` | `path`, `line`, `column` | `textDocument/definition` |
| `lsp_references` | `path`, `line`, `column`. Includes the declaration. | `textDocument/references` |
| `lsp_hover` | `path`, `line`, `column` | `textDocument/hover` |
| `lsp_symbols` | `path` for one file, or `query` for the workspace. One of the two. | `textDocument/documentSymbol` or `workspace/symbol` |
| `lsp_diagnostics` | `path` for one file. Omit it for the workspace. | `textDocument/diagnostic` or `workspace/diagnostic` |

The transcript line for a position tool is `path:line:column`.

A file result looks like this:

```
locations: 1
main.go:10:4
```

```
symbols: 1
function Example main.go:1:1
```

```
diagnostics: 1
main.go:3:1 error undefined: x
```

Hover is the server's text, or `hover: empty`. Hover text longer than 8192 code points is cut and marked `truncated: true`.

`lsp_symbols` with a query, and `lsp_diagnostics` with no path, call every supported server whose binary is on `PATH` and merge the lines, still capped at 50. Each of those lines starts with the binary's name, as in `gopls function Example main.go:1:1`. A result for one file does not add that prefix.

A server that did not advertise pull diagnostics makes `lsp_diagnostics` return `language server has no pull diagnostics`. `co` does not collect `textDocument/publishDiagnostics`. An unchanged pull report returns `diagnostics unchanged`.

## Go

`gopls` with no arguments is the server `co` starts. It speaks LSP on standard input and standard output. The process starts on the first call that needs it, not at startup. Its working directory is the directory where you started `co`.

A call on any extension other than `.go` returns `no language server for` that extension and does not start `gopls`.

Every session in the process shares that `gopls` process. `co` stops it on exit. After `create_file` or `edit_file`, the next request for that file uses the bytes on disk.

Canceling a turn cancels the language-server request in flight. The `gopls` process keeps running, and the next tool call can use it. The server's standard error is written to the debug log. It is not part of the transcript.

## Paths

A path the model passes in goes through the same directory limit as `read_file`. A symlink that leaves the working directory is rejected.

The `gopls` process is not limited to that directory. It may read the module cache. Tool results do not return the body of a file outside the working directory.

- A location inside the working directory is a relative path, a 1-based line, and a 1-based code-point column.
- A location outside it is an absolute path, the server's line and character, and the words `outside the working directory`. The file is not opened.
- Hover text is returned as the server sent it. That text is the signature and the docs, not a file read.
