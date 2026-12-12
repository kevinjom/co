---
title: API keys
description: Where co reads an API key, and how to save one with /connect.
---

`co` never stores an API key in YAML. For a provider that requires a key, `co` reads the environment variable named by `api_key_env`, then `~/.co/credentials.json`.

The credentials file is mode `0600`. Its directory is mode `0700`.

Set `api_key_env` on the provider. See [Providers](../providers/).

## Save a key in a session

`/connect` lists providers that accept a key. `/connect openrouter` prompts for that provider's key and stores it. The prompt hides what you type.

## Set a key in the environment

Outside a terminal, set the environment variable named by the provider:

```sh
OPENROUTER_API_KEY=... co --model openrouter/qwen/qwen3-coder
```
