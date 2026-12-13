# Tool notes

Why `read_file` and `create_file` behave the way they do.

## `read_file`

The default window is 2000 lines and 256 KiB. A normal source file fits in one read. The old window was 200 lines and 32 KiB. After that read, the model ran `cat` on the same path and treated the file as truncated. Raising only the line count would still clip a 2000-line file at 32 KiB, so both limits moved together. A single line that does not fit is still cut, and the result names the column to continue from.

A window that stops early says `truncated: true`.

- Hitting the line limit used to return `lines: N` and a shorter body with no `truncated` line. A caller that trusted the flag treated a partial read as the whole file.
- Filling the byte cap between lines used to say `truncated: true` and omit `cut` and `column`. The next line was missing, and the result did not name where to resume. That stop now names the dropped line and column 1.
- A blank line used to take the same path as a line that did not fit. `piece == ""` meant both "empty line" and "nothing fit in the remaining bytes", so a file like `a`, a blank line, then `b` came back as only `1|a` plus `truncated: true`. An empty line is kept. A non-empty line that cannot fit one rune is still a cut.
- An offset past the last line used to return `lines: N` and no body. The model called `read_file` again from line 1. That call now returns the file from line 1 and says the offset is past the end.

## `create_file`

An existing file is overwritten. The old call failed with `path already exists`. The model then rewrote the file with `edit_file` or `cat >`. Replacing the whole file is one call. A directory is still rejected. The write keeps the file's mode. A symlink inside the working directory is updated at its target and stays a symlink.
