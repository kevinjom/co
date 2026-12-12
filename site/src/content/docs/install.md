---
title: Install
description: Install co, update it, or run a local model.
---

Install the latest release:

```sh
curl -fsSL https://raw.githubusercontent.com/kevinjom/co/main/install.sh | sh
```

Install a specific version:

```sh
curl -fsSL https://raw.githubusercontent.com/kevinjom/co/main/install.sh | sh -s -- 0.1.0
```

## Build from source

Building from a checkout requires Go 1.26.4 or newer.

```sh
git clone https://github.com/kevinjom/co.git
cd co
go build -o co ./cmd/co
```

Run the checkout without installing a binary:

```sh
go run ./cmd/co
```

Install the latest commit with the same toolchain:

```sh
go install github.com/kevinjom/co/cmd/co@latest
```

## Update

Update `co` to the latest stable release:

```sh
co update
```

When that release is already installed, `co update` prints `already up to date`.

## Local models with Ollama

With the `ollama` binary installed:

```sh
co ollama
```

`co ollama` talks to `http://127.0.0.1:11434`, starts a local daemon when that daemon is down, and asks you to pick a model when none is loaded. It adds an `ollama` provider to `~/.co/models.yaml` and leaves every other provider in that file. It writes the chosen model to `~/.co/config.yaml`. In a terminal, it then opens a session on that model.

```sh
co ollama --host http://127.0.0.1:11434
```

`--host` sets the server. Otherwise `co ollama` uses `OLLAMA_HOST`, then `http://127.0.0.1:11434`. A host without a scheme is treated as `http://`. `co` starts the daemon only for `127.0.0.1`, `localhost`, and `::1`.

The provider catalog is on [Providers](../setup/providers/).
