---
title: Settings
description: The settings file, which file wins, and the flags co reads.
---

The first run creates `~/.co/config.yaml` and `~/.co/models.yaml` when either file is missing. A later run leaves an existing file unchanged.

`~/.co/config.yaml` holds the default model and the settings that are safe to keep. The generated file has the keys below and no `model` key. Choosing a model adds `model`:

```yaml
model: openrouter/qwen/qwen3-coder
theme: teal
log-level: info
log-retention-days: 3
no-history: false
clear-scrollback: false
max-tool-rounds: 64
```

MCP servers, when you want them, go in `~/.co/mcp.yaml`. `co` does not create that file. See [MCP](../../tools/mcp/).

## Keys

| Key | Meaning |
| --- | --- |
| `model` | Default model, as `provider/model-id`. |
| `theme` | TUI palette: `teal`, `amber`, `rose`, `sky`, `violet`, or `ink`. Default `teal`. Each palette has a light side and a dark side. The TUI picks the side from the terminal background. |
| `log-level` | `debug`, `info`, `warn`, or `error`. Default `info`. |
| `log-retention-days` | How many daily log files to keep, including today. Default `3`. There is no flag for this key. |
| `no-history` | Skip the transcript when `true`. |
| `clear-scrollback` | Erase the terminal scrollback before the TUI starts. Off unless set. |
| `max-tool-rounds` | How many model calls in a turn may include tools. Default `64`. The next call is made with no tools. |

Log lines go to `~/.co/logs/co-YYYY-MM-DD.log`, using the local date. A file from an older day is removed when `co` starts. After midnight, the next log line opens that day's file and removes files outside the window.

`resume` is a one-shot flag. `co` does not read it from the settings file, because a saved value would reopen the same session on every launch.

## Which file co reads

A flag or its environment variable wins over the settings file.

| Source | What it sets |
| --- | --- |
| `--model`, or `CO_MODEL` | Model for this process. Does not change the config file. |
| `model` in `~/.co/config.yaml` | Default model. |
| `model` in `./.co.yaml` | Default model when the home file has none. |
| `providers` in `~/.co/models.yaml` | Home providers. |
| `providers` in `./.co.yaml` | Replaces the home provider with the same id. Other home providers stay. |
| `theme`, `log-level`, `log-retention-days`, `no-history`, `clear-scrollback`, `max-tool-rounds` in `~/.co/config.yaml` | Defaults for those settings. |

`./.co.yaml` is the project file. Leave it out of git if it names private endpoints.

`--config path` uses that file alone for flags, providers, and the default model. `co` does not read `~/.co/config.yaml`, `~/.co/models.yaml`, or `./.co.yaml`. `/models` does not write the home file. Keys still come from the environment and `~/.co/credentials.json`. `--config` does not create the home files.

## Flags

| Flag | Environment | Config | Effect |
| --- | --- | --- | --- |
| `--config` | | | Use this file alone. Replaces the home and project files. |
| `--log-level` | `CO_LOG_LEVEL` | `log-level` | `debug`, `info`, `warn`, or `error`. Default `info`. Logs go to `~/.co/logs`. |
| | `CO_LOG_RETENTION_DAYS` | `log-retention-days` | Days of log files to keep, including today. Default `3`. |
| `--model` | `CO_MODEL` | `model` | `provider/model-id` for this process. The file value is the default model. |
| `--resume` | `CO_RESUME` | | A session id, or `latest` for the newest session in this directory. Not read from the file. |
| `--with` | | | One user message, sent before the prompt. Not read from the file. |
| `--with-file` | | | User messages read from a file. A line of `---` separates queries. Not read from the file. |
| `--no-history` | `CO_NO_HISTORY` | `no-history` | Do not write the transcript. |
| `--clear-scrollback` | `CO_CLEAR_SCROLLBACK` | `clear-scrollback` | Erase the terminal scrollback before the TUI starts. Off unless set. |
| `--max-tool-rounds` | `CO_MAX_TOOL_ROUNDS` | `max-tool-rounds` | Model calls in a turn that may include tools. Default `64`. The next call has no tools. |
| `--theme` | `CO_THEME` | `theme` | TUI palette: `teal`, `amber`, `rose`, `sky`, `violet`, or `ink`. Default `teal`. |

The environment prefix is `CO_`. A hyphen in a flag name becomes an underscore.

How `--with` and `--with-file` start a session is on [Sessions](../../use/sessions/#first-messages).
