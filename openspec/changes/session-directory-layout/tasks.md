# Tasks

## 1. Session directory layout

- [ ] 1.1 Store the transcript at `sessions/<id>/transcript.jsonl`, resolve the picture folder as the sibling `images` directory, and share one scan for `List` and latest: a valid id directory that contains `transcript.jsonl`, ordered by that file's modification time. Update existing `internal/transcript` tests that assume a sibling `<id>.jsonl`. Verify `go test ./internal/transcript` passes.
- [ ] 1.2 Cover the layout cases those tests do not: `sessions/` and `sessions/<id>/` are mode `0700`, the transcript and a pasted picture are mode `0600`, a directory with no `transcript.jsonl` is omitted, a leftover `sessions/<id>.jsonl` is omitted and left unchanged, equal transcript times resume the lexicographically greater id, a missing `transcript.jsonl` is not found, and `--resume <id>.jsonl` opens `sessions/<id>/transcript.jsonl`. Verify `go test ./internal/transcript` passes.

## 2. CLI and docs

- [ ] 2.1 Point `cmd/co` tests that glob `sessions/*.jsonl` at `sessions/*/transcript.jsonl`. Verify `go test ./cmd/co` passes.
- [ ] 2.2 Update `site/src/content/docs/use/sessions.md` to `sessions/<id>/transcript.jsonl` and `sessions/<id>/images/<time>.png`, and state that a file at `sessions/<id>.jsonl` is not read. Leave `docs/iterations/` unchanged. Verify the sessions page shows both paths and that sentence.

## 3. Integration

- [ ] 3.1 Verify `go test ./internal/transcript ./cmd/co` passes.
