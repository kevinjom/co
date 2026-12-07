# Design

## Context

See proposal.md for why the transcript moves. Today `Open` and `Resume` build `sessions/<id>.jsonl`, while `SessionDir` returns `sessions/<id>/images` by joining the session id again beside that file. `List` and `latestID` each skip every directory and take the id from a `*.jsonl` file name. Those two scans are the behavior that would drift if only one were updated.

An old session already occupies `sessions/<id>/` for its pictures. A scan that treats every valid directory as a session would surface those leftovers.

## Goals / Non-Goals

**Goals:**

- One reader and one writer path for the transcript.
- `List` and `--resume latest` share the rule for which directories are sessions.
- Session directories and picture files keep the modes they have today.

**Non-Goals:**

- A migrator, a dual reader, or a warning when an old `sessions/<id>.jsonl` is present.
- A JSONL schema change. The record version stays 1.
- Renaming `SessionDir`. It still returns the picture folder.
- Editing `docs/iterations/`. Those notes record the layout of the versions that wrote them.

## Decisions

### The transcript file has a fixed name

`Open` and `Resume` use `sessions/<id>/transcript.jsonl`. The id is the directory name, so list and latest no longer strip `.jsonl` from a file name.

Alternatives: `transcripts.jsonl` names a collection this session does not have. Keeping `<id>.jsonl` inside the directory repeats the id. A new parent such as `sessions-v2/` avoids the old picture directories, and it also strands every new session away from the picture path the docs already teach.

### A session is a directory that contains the transcript

One scan returns candidates `{id, path, modTime}`. `List` and `latestID` both use it. A candidate is a child directory with a valid id and a `transcript.jsonl` inside. The modification time is that file's time. Files in `sessions/`, directories with an invalid name, and directories without `transcript.jsonl` are skipped. A missing `transcript.jsonl` is an absent session, including an old picture directory and a paste that never stored a record.

`--resume latest` keeps the current tie break: lexicographically greater id.

Alternative: sort by the directory's modification time. Appending to the transcript does not update that time, and saving a picture does, so latest would change which session opens.

### Resume does not fall back to the old file

Resume opens `sessions/<id>/transcript.jsonl` and returns the existing not-found error when the file is absent. The CLI and `Resume` keep stripping one trailing `.jsonl` from the argument. The suffix is not part of the stored id, and stripping it does not open `sessions/<id>.jsonl`.

### Picture folder is the sibling of the transcript

`SessionDir` becomes `filepath.Join(filepath.Dir(w.path), "images")`. With the transcript at `sessions/<id>/transcript.jsonl`, that is still `sessions/<id>/images`. The old join added the id a second time and would produce `sessions/<id>/<id>/images`.

`ensure` creates the session directory at mode `0700` and chmods both that directory and its parent `sessions/` to `0700`. MkdirAll alone leaves the parent subject to the umask, which today is avoided because the transcript's parent is `sessions/` itself. Picture files stay mode `0600`.

### Old files are not touched

No startup pass renames `sessions/<id>.jsonl`. The scan never opens a non-directory, so it does not need a special case to ignore the old name.

## Risks / Trade-offs

- [Existing transcripts disappear from list and resume] → The files stay at `sessions/<id>.jsonl`. The sessions page states that this version does not read them. A person can recover one by moving that file to `sessions/<id>/transcript.jsonl`; pictures are already in `sessions/<id>/images/`.
- [A new id matches an old picture directory] → `Open` draws a timestamp plus two random bytes. If that id already exists, the new transcript would be written into the old directory and would see its pictures. Accepted. The collision is one in 65536 inside the same second, and `Open` does not look for a leftover directory.
- [Rollback to an older binary] → Older `co` still reads `sessions/<id>.jsonl`, which this change leaves in place. Sessions created after the upgrade are directories, and an older binary skips directories, so those sessions disappear until the new binary is restored.

## Migration Plan

Ship the new layout with no rewrite of `~/.co`. Old transcript files and their picture directories remain where they are. Rollback is the previous binary: it reads the old files, and it does not list sessions the new binary created.

There is no automatic move. Hand recovery of one session, when someone wants it, is:

```
mv ~/.co/projects/<project>/sessions/<id>.jsonl \
   ~/.co/projects/<project>/sessions/<id>/transcript.jsonl
```

The picture directory is already the destination's `images/` folder. Create `sessions/<id>/` first when the session has no pictures.
