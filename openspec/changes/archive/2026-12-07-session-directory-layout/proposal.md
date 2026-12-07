# Proposal

## Why

A session is already a directory, because pasted pictures live under `sessions/<id>/images/`, but the transcript is still a sibling file, `sessions/<id>.jsonl`. List and resume have to skip those directories so the picture folder is not treated as another session. The transcript belongs inside the directory that already carries the session id.

## What Changes

- **BREAKING** A session is the directory `sessions/<id>/`. The transcript is `sessions/<id>/transcript.jsonl`. Pasted pictures stay at `sessions/<id>/images/<time>.png`.
- **BREAKING** `co session list` and `--resume` read only that layout. An existing `sessions/<id>.jsonl`, and a picture directory left behind from it, are not opened, moved, or deleted.
- The JSONL records are unchanged. Picture names stored in messages stay bare timestamps. `--resume` still takes a session id or `latest`, and a trailing `.jsonl` on the id is still stripped.
- The current sessions page documents the new paths. Iteration notes stay as history.

## Capabilities

### New Capabilities

- `session-history`: On-disk session identity, transcript and picture layout, listing, and resume.

### Modified Capabilities

## Impact

- `internal/transcript`: path construction in `Open` and `Resume`, the shared scan used by `List` and `latest`, and `SessionDir` so the picture folder stays the sibling of `transcript.jsonl`.
- `cmd/co` tests that glob `sessions/*.jsonl`.
- `site/src/content/docs/use/sessions.md`.
- Existing transcripts under `~/.co` drop out of `co session list` and `--resume`. The files remain at the old paths.
