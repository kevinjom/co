---
title: Bash
description: What a bash command can read and write, and how long it may run.
---

The `bash` tool runs one shell command. The argument is `command`, a string. There is no allowlist and no working-directory argument. The command starts as soon as the model calls the tool.

Creating and editing files stays on `create_file` and `edit_file`. See [Tools](../../use/tools/).

## Access

The command's working directory is the directory where you started `co`.

The command can read the rest of the disk, including files outside that directory. It can open outbound network connections. It can write anywhere your user account can.

On macOS, `co` runs the command under `sandbox-exec` with a profile that allows every operation. If that profile cannot be applied because the process is already sandboxed, the command runs directly. On Linux, the command is not sandboxed.

On any other system, `bash` returns an error and does not run the command. If `sandbox-exec` is missing on macOS, `co` does not fall back to an unsandboxed run.

## Environment

The command inherits the environment of `co`. `TMPDIR`, `GOCACHE`, and `GOTMPDIR` are set to `~/.co/bash`, which `co` creates at mode `0700` when a command runs. `GOMODCACHE` is left as it is.

## Output

Standard input is not a terminal. The command does not take input. Standard output and standard error come back as one stream.

The result is the exit code, then the output. A non-zero exit is a normal result, so a failing test is data for the model. Failure to start, a missing sandbox, a timeout, and a cancel are errors.

Output longer than 32 KiB keeps the last 32 KiB and says `truncated: true` before that output.

```
exit: 0
hello
```

```
exit: 1
truncated: true
the last 32 KiB
```

## Time limit

A command still running after 2 minutes is killed. The model cannot raise that limit. Canceling the turn kills the command and the processes in its group. A process that leaves the group can outlive the call.

## In the transcript

The terminal interface labels the row `Bash` and shows the command under it, wrapped to the width of the transcript. The row keeps the command after the call finishes. While the call is running, the status line is `Bash` plus the command.
