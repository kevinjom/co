---
title: Providers
description: How co names models, and how providers are stored in YAML.
---

A model name is `provider/model-id`. The model id may contain further slashes, as in `openrouter/qwen/qwen3-coder`.

Providers live in `~/.co/models.yaml`. The first run creates that file when it is missing. A later run leaves an existing file unchanged. The generated file starts with Gemini and OpenRouter:

```yaml
providers:
  gemini:
    base_url: https://generativelanguage.googleapis.com/v1beta/openai
    api_key_env: GEMINI_API_KEY
    models:
      - gemini-flash-latest
  openrouter:
    base_url: https://openrouter.ai/api/v1
    api_key_env: OPENROUTER_API_KEY
    models:
      - qwen/qwen3-coder
```

[`co ollama`](../../install/#local-models-with-ollama) adds this block under `providers` and leaves the entries above in place:

```yaml
ollama:
  base_url: http://127.0.0.1:11434
  auth: none
  models:
    - qwen3:8b
  compat:
    reasoning_effort: true
    reasoning_delta: true
```

The default model and the other settings live in [Settings](../settings/).

## Add a provider

Add a block under `providers`. The key is the provider id you use in `provider/model-id`.

```yaml
providers:
  local:
    base_url: http://127.0.0.1:8080/v1
    api_key_env: LOCAL_API_KEY
    models:
      - my-model
```

That block selects as `local/my-model`.

A project can replace one home provider by id. Put the same id under `providers` in `./.co.yaml`. Other home providers stay. See [Which file co reads](../settings/#which-file-co-reads).

## Fields

`base_url` is required. If it already ends in `/v1` or `/openai`, `co` calls `/chat/completions` on it. Otherwise `co` calls `/v1/chat/completions`. An Ollama host needs the second form.

`auth: none` means the provider takes no API key. Any other provider needs one. `api_key_env` names the environment variable `co` checks first. Keys are on [API keys](../api-keys/).

`models` lists the model ids for this provider. Each id is the part after `provider/`.

## Reasoning

`compat.reasoning_effort` sends a `reasoning_effort` field on each request. A session starts at `high`. `/reasoning-effort` changes the level until you leave that session. With the flag off, `co` sends no `reasoning_effort` field.

`compat.reasoning_delta` reads a `reasoning` field from stream chunks and shows it while the model thinks.

`co ollama` turns both on when it creates the `ollama` provider.
