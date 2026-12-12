---
title: Overview
description: co is a coding assistant for the directory you start it in.
---

:::caution
**Status:** actively under development and not stable. Interfaces, behavior, and on-disk configuration may change without notice.
:::

`co` is a coding assistant for the directory you start it in. It talks to an OpenAI-compatible chat endpoint. The model can list, read, search, create, and edit files in that directory, fetch web pages, and run a shell command.

File tools stay inside the directory you started in, including through symlinks. A shell command can read the rest of the disk, use the network, and write anywhere your user account can.

When both standard input and standard output are a terminal, `co` opens a full-screen interface that can hold more than one session. Otherwise it uses a line reader and a single session. A pipe on standard input is read until it ends. `--with` and `--with-file` cannot be combined with that pipe.

## Next

- [Install](install/) a release, or run a local model with Ollama
- [Providers](setup/providers/), [API keys](setup/api-keys/), and [settings](setup/settings/)
- [Sessions](use/sessions/): starting `co`, commands, and saved transcripts
- [Tools](use/tools/) the model can call, including [bash](tools/bash/), the [language server](tools/lsp/), and [MCP](tools/mcp/)
