# Tasks

## 1. Split the file

- [x] 1.1 Add a splitter next to `startupPrompt` in `cmd/co/root.go`. A separator is a line whose trimmed text is `---`. Trim each query and drop empty ones. Update the `--with-file` help text to name the separator. Leave `--with` as one string. Verify with a table test in `cmd/co`: two queries, a spaced separator line, a blank query dropped, no separator, `---` inside a line, and `----` kept (`go test ./cmd/co/ -run TestSplit`).

- [x] 1.2 Use the splitter in `startupPrompt`. A file that yields no query fails with `--with-file requires a non-empty prompt`. Keep the mutual-exclusion error, the missing-file error, and the non-terminal stdin error ahead of any turn. Verify with `cmd/co/cli_test.go`: a file of only separators fails with the empty-prompt error, a multi-query file through `startCLI` fails with `startup prompt cannot be combined with piped stdin`, and the existing blank-prompt and both-flags tests still pass (`go test ./cmd/co/ -run 'TestWith'`).

## 2. Line reader follow-up

- [x] 2.1 When stdin is a terminal, stdout is not, and the file yields two or more queries, `runStartupQueries` sends each query with `runStartupPrompt` before `lineRepl`. Each call is one `session.Turn`. Print each turn like a line-reader turn: answer on stdout, reasoning and tool lines on stderr. Do not parse the queries as commands. Verify with a `cmd/co` test against an httptest chat server: each query is its own request, in order, and a query of `/stats` is sent as text (`go test ./cmd/co/ -run TestStartupFile`).

## 3. TUI queue

- [x] 3.1 Pass two or more queries from `repl` into `tui.Run`. On `Init`, with a session ready, enqueue every query after the first and start a turn for the first. Do not call `runStartupPrompt` on this path. `Dequeue` returns the oldest line as its own turn. Refuse a missing model before `Run`, with the existing model-required error. Verify in `internal/tui`: three queries show the first as the running user message and the other two above the box, in order; when that turn ends, the next turn is only the oldest queued line; a line sent while busy stays behind the lines already waiting; Esc recalls the newest; Ctrl+C clears the queue and does not start the follow-up; a failed first turn still drains (`go test ./internal/tui/ -run 'Startup|Queue'`).

- [x] 3.2 Document `--with` and `--with-file` in `site/src/content/docs/setup/settings.md`, including the separator, and describe a multi-query file in `site/src/content/docs/use/sessions.md`: one query finishes before the TUI, two or more open the TUI with the rest queued, and when a turn ends the oldest queued line runs alone. A redirected stdout runs each query as its own turn. Verify the pages name `---` and both flags.

## 4. Integration check

- [x] 4.1 Run `make test` and `make lint`. Both pass.

## Workflow follow-up

- Archive the change with `openspec-archive-change` once implemented and verified.
