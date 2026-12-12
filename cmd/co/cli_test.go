package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kevinjom/co/internal/command"
	"github.com/kevinjom/co/internal/config"
	"github.com/kevinjom/co/internal/llm"
	"github.com/kevinjom/co/internal/logs"
	"github.com/kevinjom/co/internal/provider"
	"github.com/kevinjom/co/internal/transcript"

	"github.com/spf13/viper"
)

func writeSSE(w http.ResponseWriter, chunks ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, chunk := range chunks {
		_, _ = io.WriteString(w, "data: "+chunk+"\n\n")
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}

func contentChunk(text string) string {
	payload, err := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"delta": map[string]any{"content": text}}},
	})
	if err != nil {
		panic(err)
	}
	return string(payload)
}

func toolChunk(id, name, arguments string) string {
	payload, err := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{
			map[string]any{
				"id":   id,
				"type": "function",
				"function": map[string]any{
					"name":      name,
					"arguments": arguments,
				},
			},
		}}}},
	})
	if err != nil {
		panic(err)
	}
	return string(payload)
}

func prepare(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CO_MODEL", "")
	t.Setenv("OLLAMA_HOST", "")
	t.Setenv("CO_LOG_LEVEL", "")
	t.Setenv("CO_LOG_RETENTION_DAYS", "")
	t.Setenv("CO_NO_HISTORY", "")
	t.Setenv("CO_CLEAR_SCROLLBACK", "")
	t.Setenv("CO_MAX_TOOL_ROUNDS", "")
	t.Setenv("CO_RESUME", "")
	t.Setenv("CO_LIMIT", "")
	t.Setenv("CO_THEME", "")
	// A build cache inherited from the environment can hold temp paths, which
	// makes ephemeralBinary mistake a test binary for a go run copy.
	t.Setenv("GOCACHE", filepath.Join(t.TempDir(), "cache"))
	t.Chdir(t.TempDir())
	viper.Reset()
}

func startCLI(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	viper.Reset()
	cmd, err := newRootCmd()
	if err != nil {
		t.Fatal(err)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(args)
	defer func() { _ = closeLogSink() }()
	runErr := cmd.ExecuteContext(context.Background())
	return stdout.String(), stderr.String(), runErr
}

func TestConfigFileSetsSupportedFlags(t *testing.T) {
	prepare(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	writeHomeFile(t, provider.HomeConfig(home), `
log-level: debug
no-history: true
clear-scrollback: true
max-tool-rounds: 8
resume: latest
`)

	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if viper.GetString("log-level") != "debug" {
		t.Fatalf("log-level %q", viper.GetString("log-level"))
	}
	if !viper.GetBool("no-history") || !viper.GetBool("clear-scrollback") {
		t.Fatalf("no-history %v clear-scrollback %v", viper.GetBool("no-history"), viper.GetBool("clear-scrollback"))
	}
	if viper.GetInt("max-tool-rounds") != 8 {
		t.Fatalf("max-tool-rounds %d", viper.GetInt("max-tool-rounds"))
	}
	if viper.GetString("resume") != "" {
		t.Fatalf("resume from config %q", viper.GetString("resume"))
	}

	t.Setenv("CO_LOG_LEVEL", "error")
	t.Setenv("CO_NO_HISTORY", "false")
	t.Setenv("CO_CLEAR_SCROLLBACK", "false")
	t.Setenv("CO_MAX_TOOL_ROUNDS", "3")
	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if viper.GetString("log-level") != "error" || viper.GetBool("no-history") || viper.GetBool("clear-scrollback") {
		t.Fatalf("log-level %q no-history %v clear-scrollback %v", viper.GetString("log-level"), viper.GetBool("no-history"), viper.GetBool("clear-scrollback"))
	}
	if viper.GetInt("max-tool-rounds") != 3 {
		t.Fatalf("max-tool-rounds %d", viper.GetInt("max-tool-rounds"))
	}

	t.Setenv("CO_LOG_LEVEL", "")
	t.Setenv("CO_NO_HISTORY", "")
	t.Setenv("CO_CLEAR_SCROLLBACK", "")
	t.Setenv("CO_MAX_TOOL_ROUNDS", "")
	_, _, err = startCLI(t, "", "--log-level", "warn", "--no-history=false", "--clear-scrollback=false", "--max-tool-rounds=4")
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if viper.GetString("log-level") != "warn" || viper.GetBool("no-history") || viper.GetBool("clear-scrollback") {
		t.Fatalf("log-level %q no-history %v clear-scrollback %v", viper.GetString("log-level"), viper.GetBool("no-history"), viper.GetBool("clear-scrollback"))
	}
	if viper.GetInt("max-tool-rounds") != 4 {
		t.Fatalf("max-tool-rounds %d", viper.GetInt("max-tool-rounds"))
	}
}

func TestClearScrollbackDefaultsOff(t *testing.T) {
	prepare(t)
	cmd, err := newRootCmd()
	if err != nil {
		t.Fatal(err)
	}
	flag := cmd.Flags().Lookup("clear-scrollback")
	if flag == nil || flag.DefValue != "false" {
		t.Fatalf("flag %+v", flag)
	}

	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if viper.GetBool("clear-scrollback") {
		t.Fatal("clear-scrollback defaulted on")
	}

	t.Setenv("CO_CLEAR_SCROLLBACK", "true")
	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if !viper.GetBool("clear-scrollback") {
		t.Fatal("CO_CLEAR_SCROLLBACK was ignored")
	}
}

func TestMaxToolRoundsDefaultsTo64(t *testing.T) {
	prepare(t)
	cmd, err := newRootCmd()
	if err != nil {
		t.Fatal(err)
	}
	flag := cmd.Flags().Lookup("max-tool-rounds")
	if flag == nil || flag.DefValue != "64" {
		t.Fatalf("flag %+v", flag)
	}
	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if viper.GetInt("max-tool-rounds") != 64 {
		t.Fatalf("max-tool-rounds %d", viper.GetInt("max-tool-rounds"))
	}
}

func TestThemeSetting(t *testing.T) {
	prepare(t)
	cmd, err := newRootCmd()
	if err != nil {
		t.Fatal(err)
	}
	flag := cmd.Flags().Lookup("theme")
	if flag == nil || flag.DefValue != "teal" {
		t.Fatalf("flag %+v", flag)
	}
	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if config.Current().Theme != "teal" {
		t.Fatalf("theme %q", config.Current().Theme)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	writeHomeFile(t, provider.HomeConfig(home), "theme: rose\n")
	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if config.Current().Theme != "rose" {
		t.Fatalf("theme %q", config.Current().Theme)
	}

	t.Setenv("CO_THEME", "sky")
	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if config.Current().Theme != "sky" {
		t.Fatalf("theme %q", config.Current().Theme)
	}

	t.Setenv("CO_THEME", "")
	_, _, err = startCLI(t, "", "--theme", "ink")
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if config.Current().Theme != "ink" {
		t.Fatalf("theme %q", config.Current().Theme)
	}

	_, _, err = startCLI(t, "", "--theme", "nope")
	if !errors.As(err, &exitErr) || exitErr.Code != 2 || !strings.Contains(err.Error(), "theme") {
		t.Fatalf("err = %v", err)
	}
}

func TestLogRetention(t *testing.T) {
	prepare(t)
	cmd, err := newRootCmd()
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Flags().Lookup("log-retention-days") != nil || cmd.PersistentFlags().Lookup("log-retention-days") != nil {
		t.Fatal("log retention is a flag")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	writeHomeFile(t, provider.HomeConfig(home), "log-retention-days: 2\n")
	dir := logs.Dir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	yesterday := filepath.Join(dir, "co-"+now.AddDate(0, 0, -1).Format("2006-01-02")+".log")
	older := filepath.Join(dir, "co-"+now.AddDate(0, 0, -2).Format("2006-01-02")+".log")
	notes := filepath.Join(dir, "notes.txt")
	for _, path := range []string{yesterday, older, notes} {
		if err := os.WriteFile(path, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if config.Current().LogRetentionDays != 2 {
		t.Fatalf("retention %d", config.Current().LogRetentionDays)
	}
	if _, err := os.Stat(older); !os.IsNotExist(err) {
		t.Fatalf("older log %v", err)
	}
	if _, err := os.Stat(yesterday); err != nil {
		t.Fatalf("yesterday %v", err)
	}
	if _, err := os.Stat(notes); err != nil {
		t.Fatalf("notes %v", err)
	}

	t.Setenv("CO_LOG_RETENTION_DAYS", "1")
	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if config.Current().LogRetentionDays != 1 {
		t.Fatalf("retention %d", config.Current().LogRetentionDays)
	}
	if _, err := os.Stat(yesterday); !os.IsNotExist(err) {
		t.Fatalf("yesterday %v", err)
	}

	t.Setenv("CO_LOG_RETENTION_DAYS", "0")
	_, _, err = startCLI(t, "", "version")
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 || !strings.Contains(err.Error(), "log-retention-days") {
		t.Fatalf("err = %v", err)
	}
}

func TestMaxToolRoundsRejectsNonPositive(t *testing.T) {
	prepare(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	writeHomeFile(t, provider.HomeConfig(home), "max-tool-rounds: 0\n")
	_, _, err = startCLI(t, "", "version")
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "max-tool-rounds") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigMaxToolRoundsStopsToolCalls(t *testing.T) {
	var mu sync.Mutex
	var withTools, without int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		if isTitleRequest(body) {
			writeSSE(w, contentChunk("A short title"))
			return
		}
		var payload struct {
			Tools []any `json:"tools"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Errorf("decode: %v", err)
			return
		}
		mu.Lock()
		if len(payload.Tools) > 0 {
			withTools++
			mu.Unlock()
			writeSSE(w, toolChunk("call_list_dir", "list_dir", `{"path":"."}`))
			return
		}
		without++
		mu.Unlock()
		writeSSE(w, contentChunk("stopped"))
	}))
	defer server.Close()

	prepare(t)
	writeOllamaConfig(t, server.URL, "test-model")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	configPath := provider.HomeConfig(home)
	body, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, append(body, []byte("max-tool-rounds: 1\n")...), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, _, err := startCLI(t, "hi\n", "--model", "ollama/test-model", "--no-history")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "stopped\n" {
		t.Fatalf("stdout %q", stdout)
	}
	mu.Lock()
	defer mu.Unlock()
	if withTools != 1 || without != 1 {
		t.Fatalf("with tools %d without %d", withTools, without)
	}
}

func TestStartupWritesDefaultFiles(t *testing.T) {
	prepare(t)
	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	configText := readHomeConfig(t)
	if !strings.Contains(configText, "theme: teal") || !strings.Contains(configText, "log-level: info") || !strings.Contains(configText, "max-tool-rounds: 64") {
		t.Fatalf("config:\n%s", configText)
	}
	if strings.Contains(configText, "model:") || strings.Contains(configText, "providers:") {
		t.Fatalf("config:\n%s", configText)
	}
	modelsText := readHomeModels(t)
	if !strings.Contains(modelsText, "gemini:") || !strings.Contains(modelsText, "GEMINI_API_KEY") || !strings.Contains(modelsText, "gemini-flash-latest") {
		t.Fatalf("models:\n%s", modelsText)
	}
	if !strings.Contains(modelsText, "openrouter:") || !strings.Contains(modelsText, "OPENROUTER_API_KEY") || !strings.Contains(modelsText, "qwen/qwen3-coder") {
		t.Fatalf("models:\n%s", modelsText)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	keptConfig := "log-level: error\n"
	keptModels := "providers:\n  kept:\n    base_url: http://kept.example/v1\n    auth: none\n    models:\n      - a\n"
	writeHomeFile(t, provider.HomeConfig(home), keptConfig)
	writeHomeFile(t, provider.HomeModels(home), keptModels)
	if _, _, err := startCLI(t, "", "version"); err != nil {
		t.Fatal(err)
	}
	if readHomeConfig(t) != keptConfig || readHomeModels(t) != keptModels {
		t.Fatalf("config:\n%s\nmodels:\n%s", readHomeConfig(t), readHomeModels(t))
	}
}

func TestConfigFlagDoesNotWriteHome(t *testing.T) {
	prepare(t)
	path := filepath.Join(t.TempDir(), "only.yaml")
	if err := os.WriteFile(path, []byte("log-level: warn\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := startCLI(t, "", "--config", path, "version"); err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(provider.HomeConfig(home)); !os.IsNotExist(statErr) {
		t.Fatal("home config was written")
	}
	if _, statErr := os.Stat(provider.HomeModels(home)); !os.IsNotExist(statErr) {
		t.Fatal("home models were written")
	}
}

func TestVersionWritesToStdout(t *testing.T) {
	prepare(t)
	stdout, stderr, err := startCLI(t, "", "version")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stdout, "co dev (commit: unknown, built: unknown)\n") {
		t.Fatalf("stdout %q", stdout)
	}
	if !strings.Contains(stdout, "go: ") {
		t.Fatalf("stdout %q", stdout)
	}
	if strings.Contains(stderr, "Usage:") || strings.Contains(stdout, "Usage:") {
		t.Fatalf("usage leaked stdout=%q stderr=%q", stdout, stderr)
	}
}

func TestMissingModelIsUsageError(t *testing.T) {
	prepare(t)
	stdout, stderr, err := startCLI(t, "")
	var exitErr *exitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("err = %v", err)
	}
	if exitErr.Code != 2 {
		t.Fatalf("code = %d", exitErr.Code)
	}
	if strings.Contains(stdout, "Usage:") || strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked stdout=%q stderr=%q", stdout, stderr)
	}
}

func TestPipedTurnSeparatesAnswerAndToolTrace(t *testing.T) {
	var mu sync.Mutex
	var chats int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		switch r.URL.Path {
		case "/v1/chat/completions":
			if isTitleRequest(body) {
				writeSSE(w, contentChunk("Count the lines"))
				return
			}
			var payload struct {
				Tools  []any `json:"tools"`
				Stream bool  `json:"stream"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Errorf("decode chat: %v", err)
				return
			}
			if !payload.Stream {
				t.Errorf("chat request did not stream")
			}
			mu.Lock()
			chats++
			n := chats
			mu.Unlock()
			if n == 1 {
				writeSSE(w, toolChunk("call_list_dir", "list_dir", `{"path":"."}`))
				return
			}
			writeSSE(w, contentChunk("There are "), contentChunk("3 lines."))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	prepare(t)
	writeOllamaConfig(t, server.URL, "test-model")

	stdout, stderr, err := startCLI(
		t,
		"how many lines?\n",
		"--model",
		"ollama/test-model",
	)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "There are 3 lines.\n" {
		t.Fatalf("stdout %q", stdout)
	}
	if !strings.Contains(stderr, "tool list_dir path=.") {
		t.Fatalf("stderr %q", stderr)
	}
	if strings.Contains(stdout, "tool ") {
		t.Fatalf("tool trace leaked to stdout %q", stdout)
	}
	if strings.Contains(stderr, "resume with:") {
		t.Fatalf("eof printed a resume hint: %q", stderr)
	}
	assertSessionRoles(t, "user", "assistant", "tool", "assistant")
}

func TestNoHistoryWritesNothing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			writeSSE(w, contentChunk("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	prepare(t)
	writeOllamaConfig(t, server.URL, "test-model")
	stdout, stderr, err := startCLI(
		t,
		"hi\nexit\n",
		"--model",
		"ollama/test-model",
		"--no-history",
	)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "ok\n" {
		t.Fatalf("stdout %q", stdout)
	}
	if strings.Contains(stderr, "resume with:") {
		t.Fatalf("resume hint %q", stderr)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(home, ".co", "projects", "*", "sessions", "*", "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("session files %v", matches)
	}
}

func TestMissingOllamaProviderNamesTheSetupCommand(t *testing.T) {
	prepare(t)
	_, stderr, err := startCLI(t, "", "--model", "ollama/qwen3.5:4b")
	if err == nil || !strings.Contains(err.Error(), `unknown provider "ollama": run co ollama`) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestBareModelIsUsageError(t *testing.T) {
	prepare(t)
	_, _, err := startCLI(t, "", "--model", "test-model")
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
}

func TestSlashModelsIsNotATurn(t *testing.T) {
	var mu sync.Mutex
	var chats int
	var chatModel string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
				return
			}
			if isTitleRequest(body) {
				writeSSE(w, contentChunk("A short title"))
				return
			}
			var payload struct {
				Model string `json:"model"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Errorf("decode: %v", err)
				return
			}
			mu.Lock()
			chats++
			chatModel = payload.Model
			mu.Unlock()
			writeSSE(w, contentChunk("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	prepare(t)
	writeOllamaConfig(t, server.URL, "test-model")
	stdout, stderr, err := startCLI(
		t,
		"/models\n/nope\n/models ollama/missing\nhi\n",
		"--model",
		"ollama/test-model",
	)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "ok\n" {
		t.Fatalf("stdout %q", stdout)
	}
	if !strings.Contains(stderr, "ollama/test-model") || !strings.Contains(stderr, "unknown command") {
		t.Fatalf("stderr %q", stderr)
	}
	if !strings.Contains(stderr, "missing") {
		t.Fatalf("stderr %q", stderr)
	}
	mu.Lock()
	defer mu.Unlock()
	if chats != 1 || chatModel != "test-model" {
		t.Fatalf("chats=%d model=%q", chats, chatModel)
	}
}

func TestCompactThenRunsThePrompt(t *testing.T) {
	var mu sync.Mutex
	var bodies [][]byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		if isTitleRequest(body) {
			writeSSE(w, contentChunk("A short title"))
			return
		}
		mu.Lock()
		bodies = append(bodies, append([]byte(nil), body...))
		mu.Unlock()
		text := "noted"
		raw := string(body)
		if strings.Contains(raw, "Summarize the conversation so far") {
			text = "kept the facts"
		}
		if strings.Contains(raw, "The conversation so far was summarized") {
			text = "answered"
		}
		writeSSE(w, contentChunk(text))
	}))
	defer server.Close()

	prepare(t)
	writeOllamaConfig(t, server.URL, "test-model")
	stdout, stderr, err := startCLI(
		t,
		"/compact-then\n/compact\nhi\n/compact-then /stats\n",
		"--model",
		"ollama/test-model",
		"--no-history",
	)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "noted\nanswered\n" {
		t.Fatalf("stdout %q", stdout)
	}
	for _, want := range []string{
		"usage: /compact-then <prompt>",
		"unknown command \"/compact\"",
		"summary:\nkept the facts\n",
	} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "user turns:") {
		t.Fatalf("the prompt ran as /stats:\n%s", stderr)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 3 {
		t.Fatalf("chat requests %d, want 3", len(bodies))
	}
	turn, summary, follow := string(bodies[0]), string(bodies[1]), string(bodies[2])
	if !strings.Contains(turn, "hi") || !strings.Contains(turn, `"tools"`) {
		t.Fatalf("first turn %s", turn)
	}
	if strings.Contains(summary, `"tools"`) {
		t.Fatalf("the summary request included tools: %s", summary)
	}
	for _, want := range []string{"prompt id=", "/stats", "/prompt id="} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary request missing %q:\n%s", want, summary)
		}
	}
	for _, want := range []string{"kept the facts", "/stats", `"tools"`} {
		if !strings.Contains(follow, want) {
			t.Fatalf("follow-up missing %q:\n%s", want, follow)
		}
	}
}

func TestThemeCommandSavesThePalette(t *testing.T) {
	prepare(t)
	writeOllamaConfig(t, "http://127.0.0.1:9", "test-model")
	stdout, stderr, err := startCLI(t, "/theme\n/theme rose\n/theme nope\nexit\n", "--no-history")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "" {
		t.Fatalf("stdout %q", stdout)
	}
	if !strings.Contains(stderr, "teal\n") || !strings.Contains(stderr, "theme rose\n") || !strings.Contains(stderr, "invalid theme") {
		t.Fatalf("stderr %q", stderr)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(provider.HomeConfig(home))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "theme: rose") {
		t.Fatalf("config:\n%s", text)
	}
}

func TestConnectListsKeyProviders(t *testing.T) {
	prepare(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	settings := "model: ollama/test-model\n"
	models := `
providers:
  ollama:
    base_url: http://127.0.0.1:11434
    auth: none
    models:
      - test-model
  gemini:
    base_url: https://generativelanguage.googleapis.com/v1beta/openai
    api_key_env: GEMINI_API_KEY
    models:
      - gemini-2.5-flash
  openrouter:
    base_url: https://openrouter.ai/api/v1
    api_key_env: OPENROUTER_API_KEY
    models:
      - qwen/qwen3-coder
`
	writeHomeFile(t, provider.HomeConfig(home), settings)
	writeHomeFile(t, provider.HomeModels(home), models)

	stdout, stderr, err := startCLI(t, "/connect\nexit\n", "--no-history")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "" {
		t.Fatalf("stdout %q", stdout)
	}
	if !strings.Contains(stderr, "gemini\n") || !strings.Contains(stderr, "openrouter\n") {
		t.Fatalf("stderr %q", stderr)
	}
	for _, line := range strings.Split(stderr, "\n") {
		if line == "ollama" {
			t.Fatalf("auth none was listed: %q", stderr)
		}
	}
}

func TestSlashModelsSwitchesAndPersists(t *testing.T) {
	var mu sync.Mutex
	var chatModel string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
				return
			}
			if isTitleRequest(body) {
				writeSSE(w, contentChunk("A short title"))
				return
			}
			var payload struct {
				Model string `json:"model"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Errorf("decode: %v", err)
				return
			}
			mu.Lock()
			chatModel = payload.Model
			mu.Unlock()
			writeSSE(w, contentChunk("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	prepare(t)
	writeOllamaConfig(t, server.URL, "test-model", "other")
	stdout, stderr, err := startCLI(
		t,
		"/models ollama/other\nhi\n",
		"--model",
		"ollama/test-model",
	)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "ok\n" {
		t.Fatalf("stdout %q", stdout)
	}
	if !strings.Contains(stderr, "model ollama/other") {
		t.Fatalf("stderr %q", stderr)
	}
	mu.Lock()
	if chatModel != "other" {
		t.Fatalf("chat model %q", chatModel)
	}
	mu.Unlock()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(provider.HomeConfig(home))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "ollama/other") {
		t.Fatalf("config %s", data)
	}

	matches, err := filepath.Glob(filepath.Join(home, ".co", "projects", "*", "sessions", "*", "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("session files %v", matches)
	}
	session, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	text := string(session)
	if !strings.Contains(text, `"type":"session"`) || !strings.Contains(text, `"model":"ollama/test-model"`) {
		t.Fatalf("header missing startup model: %s", text)
	}
	if !strings.Contains(text, `"type":"model"`) || !strings.Contains(text, `"model":"ollama/other"`) {
		t.Fatalf("model record missing: %s", text)
	}
}

func TestExitPrintsResumeAndContinueKeepsTheSession(t *testing.T) {
	var mu sync.Mutex
	var chats []struct {
		Model    string
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
				return
			}
			if isTitleRequest(raw) {
				writeSSE(w, contentChunk("A short title"))
				return
			}
			var body struct {
				Model    string `json:"model"`
				Messages []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"messages"`
			}
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Errorf("decode: %v", err)
				return
			}
			mu.Lock()
			chats = append(chats, struct {
				Model    string
				Messages []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				}
			}{Model: body.Model, Messages: body.Messages})
			mu.Unlock()
			writeSSE(w, contentChunk("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	prepare(t)
	writeOllamaConfig(t, server.URL, "test-model")
	_, stderr, err := startCLI(
		t,
		"hi\nexit\n",
		"--model",
		"ollama/test-model",
	)
	if err != nil {
		t.Fatal(err)
	}
	id := resumeHint(t, stderr)

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(provider.HomeConfig(home), []byte("model: \"ollama/other\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err = startCLI(
		t,
		"again\nexit\n",
		"--resume",
		id,
	)
	if err != nil {
		t.Fatal(err)
	}
	if resumeHint(t, stderr) != id {
		t.Fatalf("second hint %q want %s", stderr, id)
	}

	matches, err := filepath.Glob(filepath.Join(home, ".co", "projects", "*", "sessions", "*", "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || filepath.Base(filepath.Dir(matches[0])) != id {
		t.Fatalf("session files %v id %s", matches, id)
	}
	text, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(text), `"type":"session"`) != 1 || !strings.Contains(string(text), "again") {
		t.Fatalf("transcript %s", text)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(chats) != 2 {
		t.Fatalf("chats = %d", len(chats))
	}
	if chats[1].Model != "test-model" {
		t.Fatalf("resumed model %q", chats[1].Model)
	}
	var sawHi, sawAgain bool
	for _, msg := range chats[1].Messages {
		if msg.Role == "user" && msg.Content == "hi" {
			sawHi = true
		}
		if msg.Role == "user" && msg.Content == "again" {
			sawAgain = true
		}
	}
	if !sawHi || !sawAgain {
		t.Fatalf("messages %+v", chats[1].Messages)
	}
}

func TestResumeMissingSessionIsUsageError(t *testing.T) {
	prepare(t)
	_, stderr, err := startCLI(t, "", "--resume", "missing")
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestResumeLatestIsUsageError(t *testing.T) {
	prepare(t)
	_, stderr, err := startCLI(t, "", "--resume", "latest")
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestWithRejectsBlankPrompt(t *testing.T) {
	prepare(t)
	_, stderr, err := startCLI(t, "", "--with", "  ")
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestWithFileRejectsBlankPrompt(t *testing.T) {
	prepare(t)
	path := filepath.Join(t.TempDir(), "prompt.txt")
	if err := os.WriteFile(path, []byte("  \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := startCLI(t, "", "--with-file", path)
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestWithAndWithFileConflict(t *testing.T) {
	prepare(t)
	path := filepath.Join(t.TempDir(), "prompt.txt")
	if err := os.WriteFile(path, []byte("from file"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := startCLI(t, "", "--with", "from flag", "--with-file", path)
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "--with and --with-file cannot be used together") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestSplitQueries(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "two queries",
			text: "fix the parser\n---\nadd a test",
			want: []string{"fix the parser", "add a test"},
		},
		{
			name: "spaced separator",
			text: "fix the parser\n  ---  \nadd a test",
			want: []string{"fix the parser", "add a test"},
		},
		{
			name: "blank query dropped",
			text: "fix the parser\n---\n \n---\nadd a test",
			want: []string{"fix the parser", "add a test"},
		},
		{
			name: "no separator",
			text: "fix the parser",
			want: []string{"fix the parser"},
		},
		{
			name: "dashes inside a line",
			text: "use --- in place",
			want: []string{"use --- in place"},
		},
		{
			name: "longer dash line",
			text: "fix the parser\n----\nadd a test",
			want: []string{"fix the parser\n----\nadd a test"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := splitQueries(tt.text)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("splitQueries() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestWithFileSeparatorsOnly(t *testing.T) {
	prepare(t)
	path := filepath.Join(t.TempDir(), "prompt.txt")
	if err := os.WriteFile(path, []byte("---\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := startCLI(t, "", "--with-file", path)
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "--with-file requires a non-empty prompt") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestWithFilePipedStdin(t *testing.T) {
	prepare(t)
	path := filepath.Join(t.TempDir(), "prompt.txt")
	if err := os.WriteFile(path, []byte("fix the parser\n---\nadd a test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := startCLI(t, "", "--with-file", path)
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "startup prompt cannot be combined with piped stdin") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestStartupFile(t *testing.T) {
	var mu sync.Mutex
	var bodies [][]byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if isTitleRequest(body) {
			writeSSE(w, contentChunk("A short title"))
			return
		}
		mu.Lock()
		bodies = append(bodies, append([]byte{}, body...))
		n := len(bodies)
		mu.Unlock()
		switch n {
		case 1:
			writeSSE(w, contentChunk("one"))
		case 2:
			writeSSE(w, contentChunk("two"))
		default:
			writeSSE(w, contentChunk("three"))
		}
	}))
	defer server.Close()

	prepare(t)
	writeOllamaConfig(t, server.URL, "test-model")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	cat, err := provider.Load(provider.LoadOptions{
		Home:       home,
		ProjectDir: cwd,
		FlagModel:  "ollama/test-model",
	})
	if err != nil {
		t.Fatal(err)
	}
	app := command.New(cat, home, cwd, true, 4)
	defer app.Close()
	if err := app.Activate(t.Context(), "ollama/test-model"); err != nil {
		t.Fatal(err)
	}

	cmd, err := newRootCmd()
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetIn(strings.NewReader(""))
	signals := startSignals(t.Context())
	defer signals.close()

	err = runStartupQueries(cmd, signals, app, []string{"fix the parser", "add a test", "/stats"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "one\ntwo\nthree\n" {
		t.Fatalf("stdout %q stderr %q", stdout.String(), stderr.String())
	}
	mu.Lock()
	got := append([][]byte{}, bodies...)
	mu.Unlock()
	if len(got) != 3 {
		t.Fatalf("turns %d", len(got))
	}
	if !slices.Equal(userTexts(t, got[0]), []string{"fix the parser"}) {
		t.Fatalf("first turn %#v", userTexts(t, got[0]))
	}
	if !slices.Equal(userTexts(t, got[1]), []string{"fix the parser", "add a test"}) {
		t.Fatalf("second turn %#v", userTexts(t, got[1]))
	}
	if !slices.Equal(userTexts(t, got[2]), []string{"fix the parser", "add a test", "/stats"}) {
		t.Fatalf("third turn %#v", userTexts(t, got[2]))
	}
}

func userTexts(t *testing.T, body []byte) []string {
	t.Helper()
	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	texts := []string{}
	for _, msg := range payload.Messages {
		if msg.Role == "user" {
			texts = append(texts, msg.Content)
		}
	}
	return texts
}

func TestOllamaUsesTheRunningModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			_, _ = io.WriteString(w, `{"models":[{"name":"b"}]}`)
		case "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"b"},{"id":"a"},{"id":"a"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	prepare(t)
	useInstalledOllama(t)
	stdout, stderr, err := startCLI(t, "", "ollama", "--host", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "model: ollama/b\n" {
		t.Fatalf("stdout %q stderr %q", stdout, stderr)
	}
	if strings.Contains(stderr, "Which model?") {
		t.Fatalf("asked despite a running model: %q", stderr)
	}
	configText := readHomeConfig(t)
	if strings.Contains(configText, "providers:") || !strings.Contains(configText, `model: "ollama/b"`) {
		t.Fatalf("config:\n%s", configText)
	}
	modelsText := readHomeModels(t)
	if strings.Contains(modelsText, "model:") || !strings.Contains(modelsText, server.URL) || !strings.Contains(modelsText, "auth: none") {
		t.Fatalf("models:\n%s", modelsText)
	}
	if !strings.Contains(modelsText, "https://generativelanguage.googleapis.com/v1beta/openai") || !strings.Contains(modelsText, "https://openrouter.ai/api/v1") {
		t.Fatalf("models:\n%s", modelsText)
	}
	if !strings.Contains(modelsText, "reasoning_effort: true") || !strings.Contains(modelsText, "reasoning_delta: true") {
		t.Fatalf("models:\n%s", modelsText)
	}
	a := strings.Index(modelsText, `"a"`)
	b := strings.Index(modelsText, `"b"`)
	if a < 0 || b < a {
		t.Fatalf("models:\n%s", modelsText)
	}
}

func TestOllamaRefreshKeepsCompatAndUsesRunningModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			_, _ = io.WriteString(w, `{"models":[{"name":"qwen3:8b"}]}`)
		case "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"qwen3:8b"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	prepare(t)
	useInstalledOllama(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	writeHomeFile(t, provider.HomeConfig(home), `model: "openrouter/keep"
log-level: debug
clear-scrollback: true
`)
	writeHomeFile(t, provider.HomeModels(home), `providers:
  ollama:
    base_url: http://old.example:11434
    auth: none
    models:
      - old
    compat:
      reasoning_effort: false
      reasoning_delta: false
  openrouter:
    base_url: https://openrouter.ai/api/v1
    api_key_env: OPENROUTER_API_KEY
    models:
      - qwen/qwen3-coder
`)

	stdout, _, err := startCLI(t, "", "ollama", "--host", server.URL+"/")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "model: ollama/qwen3:8b\n" {
		t.Fatalf("stdout %q", stdout)
	}
	configText := readHomeConfig(t)
	modelAt := strings.Index(configText, "model:")
	logAt := strings.Index(configText, "log-level:")
	if modelAt < 0 || logAt < modelAt {
		t.Fatalf("config:\n%s", configText)
	}
	if !strings.Contains(configText, `model: "ollama/qwen3:8b"`) || !strings.Contains(configText, "log-level: debug") {
		t.Fatalf("config:\n%s", configText)
	}
	if !strings.Contains(configText, "clear-scrollback: true") || strings.Contains(configText, "providers:") || strings.Contains(configText, "old.example") {
		t.Fatalf("config:\n%s", configText)
	}
	modelsText := readHomeModels(t)
	if strings.Contains(modelsText, "model:") || strings.Contains(modelsText, "old.example") || strings.Contains(modelsText, "reasoning_effort: true") {
		t.Fatalf("models:\n%s", modelsText)
	}
	if !strings.Contains(modelsText, server.URL) || !strings.Contains(modelsText, `"qwen3:8b"`) {
		t.Fatalf("models:\n%s", modelsText)
	}
	if !strings.Contains(modelsText, "https://openrouter.ai/api/v1") || !strings.Contains(modelsText, "qwen/qwen3-coder") {
		t.Fatalf("models:\n%s", modelsText)
	}
}

func TestOllamaNotInstalledLeavesTheDefaultCatalog(t *testing.T) {
	prepare(t)
	look := ollamaLookPath
	t.Cleanup(func() { ollamaLookPath = look })
	ollamaLookPath = func(string) (string, error) { return "", errors.New("not found") }

	_, _, err := startCLI(t, "", "ollama")
	if err == nil || !strings.Contains(err.Error(), "ollama is not installed") {
		t.Fatalf("err = %v", err)
	}
	configText := readHomeConfig(t)
	if strings.Contains(configText, "model:") || strings.Contains(configText, "providers:") {
		t.Fatalf("config:\n%s", configText)
	}
	modelsText := readHomeModels(t)
	if !strings.Contains(modelsText, "gemini:") || !strings.Contains(modelsText, "openrouter:") || strings.Contains(modelsText, "ollama:") {
		t.Fatalf("models:\n%s", modelsText)
	}
}

func TestOllamaAsksWhenNothingIsLoaded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			_, _ = io.WriteString(w, `{"models":[]}`)
		case "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"b"},{"id":"a"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	prepare(t)
	useInstalledOllama(t)
	stdout, stderr, err := startCLI(t, "2\n", "ollama", "--host", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "model: ollama/b\n" {
		t.Fatalf("stdout %q stderr %q", stdout, stderr)
	}
	if !strings.Contains(stderr, "1. a") || !strings.Contains(stderr, "2. b") {
		t.Fatalf("stderr %q", stderr)
	}
	if !strings.Contains(stderr, "Which model?") {
		t.Fatalf("stderr %q", stderr)
	}
	if !strings.Contains(readHomeConfig(t), `model: "ollama/b"`) {
		t.Fatalf("config:\n%s", readHomeConfig(t))
	}
}

func TestOllamaStartsDaemonThenAsks(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	host := "http://" + addr

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			_, _ = io.WriteString(w, `{"models":[]}`)
		case "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"a"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer func() {
		if server.Listener != nil {
			server.Close()
		}
	}()

	prepare(t)
	useInstalledOllama(t)
	var started int
	ollamaStart = func(got string) error {
		started++
		if got != host {
			t.Errorf("host %q", got)
		}
		listen, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		server.Listener = listen
		server.Start()
		return nil
	}

	stdout, stderr, err := startCLI(t, "a\n", "ollama", "--host", host)
	if err != nil {
		t.Fatal(err)
	}
	if started != 1 {
		t.Fatalf("started %d", started)
	}
	if stdout != "model: ollama/a\n" {
		t.Fatalf("stdout %q stderr %q", stdout, stderr)
	}
	if !strings.Contains(stderr, "Which model?") {
		t.Fatalf("stderr %q", stderr)
	}
}

func TestOllamaHostFromEnv(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			_, _ = io.WriteString(w, `{"models":[{"name":"local"}]}`)
		case "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"local"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	prepare(t)
	useInstalledOllama(t)
	t.Setenv("OLLAMA_HOST", server.URL)
	if _, _, err := startCLI(t, "", "ollama"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readHomeConfig(t), `model: "ollama/local"`) {
		t.Fatalf("config:\n%s", readHomeConfig(t))
	}
	if !strings.Contains(readHomeModels(t), server.URL) {
		t.Fatalf("models:\n%s", readHomeModels(t))
	}
}

func TestOllamaEmptyHostIsUsageError(t *testing.T) {
	prepare(t)
	useInstalledOllama(t)
	_, _, err := startCLI(t, "", "ollama", "--host", "")
	var exitErr *exitError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("err = %v", err)
	}
}

func useInstalledOllama(t *testing.T) {
	t.Helper()
	look := ollamaLookPath
	start := ollamaStart
	t.Cleanup(func() {
		ollamaLookPath = look
		ollamaStart = start
	})
	ollamaLookPath = func(string) (string, error) { return "ollama", nil }
	ollamaStart = func(string) error {
		t.Fatal("ollama serve was started")
		return nil
	}
}

func readHomeConfig(t *testing.T) string {
	t.Helper()
	return readHomeFile(t, provider.HomeConfig)
}

func readHomeModels(t *testing.T) string {
	t.Helper()
	return readHomeFile(t, provider.HomeModels)
}

func readHomeFile(t *testing.T, pathFn func(string) string) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(pathFn(home))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeHomeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeOllamaConfig(t *testing.T, baseURL string, models ...string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	var settings strings.Builder
	if len(models) > 0 {
		fmt.Fprintf(&settings, "model: %q\n", "ollama/"+models[0])
	}
	var catalog strings.Builder
	fmt.Fprintf(&catalog, "providers:\n  ollama:\n    base_url: %q\n    auth: none\n    models:\n", baseURL)
	for _, model := range models {
		fmt.Fprintf(&catalog, "      - %q\n", model)
	}
	writeHomeFile(t, provider.HomeConfig(home), settings.String())
	writeHomeFile(t, provider.HomeModels(home), catalog.String())
}

func resumeHint(t *testing.T, stderr string) string {
	t.Helper()
	const prefix = "resume with: co --resume "
	var id string
	for _, line := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(line, prefix) {
			id = strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	if id == "" {
		t.Fatalf("resume hint missing in %q", stderr)
	}
	return id
}

func assertSessionRoles(t *testing.T, roles ...string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(home, ".co", "projects", "*", "sessions", "*", "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("session files %v", matches)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	var header struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		t.Fatal(err)
	}
	if header.Type != "session" {
		t.Fatalf("header %s", lines[0])
	}
	var got []string
	prevSeq := 0
	for i, line := range lines[1:] {
		var kind struct {
			Type string `json:"type"`
			Seq  int    `json:"seq"`
		}
		if err := json.Unmarshal([]byte(line), &kind); err != nil {
			t.Fatal(err)
		}
		if kind.Seq <= prevSeq {
			t.Fatalf("line %d seq %d", i+2, kind.Seq)
		}
		prevSeq = kind.Seq
		if kind.Type == "title" {
			continue
		}
		if kind.Type != "message" {
			t.Fatalf("line %d type %s", i+2, kind.Type)
		}
		var rec struct {
			Message struct {
				Role string `json:"role"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		got = append(got, rec.Message.Role)
	}
	if strings.Join(got, ",") != strings.Join(roles, ",") {
		t.Fatalf("roles %v want %v file %s", got, roles, data)
	}
}

func isTitleRequest(body []byte) bool {
	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return false
	}
	for _, msg := range payload.Messages {
		if msg.Role == "system" && strings.Contains(msg.Content, "Reply with a short title") {
			return true
		}
	}
	return false
}

func TestSessionListWritesNewestFirst(t *testing.T) {
	prepare(t)
	ids := seedSessions(t, 2)
	stdout, stderr, err := startCLI(t, "", "session", "list")
	if err != nil {
		t.Fatal(err)
	}
	rows := sessionRows(t, stdout)
	if len(rows) != 2 {
		t.Fatalf("rows %v", rows)
	}
	newest := rows[0]
	hasID := strings.Contains(newest, ids[1])
	hasPrompt := strings.Contains(newest, "prompt 1")
	hasModel := strings.Contains(newest, "ollama/test-model")
	if !hasID || !hasPrompt || !hasModel {
		t.Fatalf("newest row %q", newest)
	}
	if !strings.Contains(rows[0], "2026-01-01T01:00:00Z") {
		t.Fatalf("updated %q", rows[0])
	}
	if !strings.Contains(rows[1], ids[0]) || !strings.Contains(rows[1], "prompt 0") {
		t.Fatalf("older row %q", rows[1])
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestSessionListDefaultsToTwenty(t *testing.T) {
	prepare(t)
	ids := seedSessions(t, 21)
	stdout, _, err := startCLI(t, "", "session", "list")
	if err != nil {
		t.Fatal(err)
	}
	rows := sessionRows(t, stdout)
	if len(rows) != 20 {
		t.Fatalf("rows = %d", len(rows))
	}
	if !strings.Contains(rows[0], ids[20]) {
		t.Fatalf("newest missing in %q", rows[0])
	}
	if strings.Contains(stdout, ids[0]) {
		t.Fatal("oldest session was included")
	}
}

func TestSessionListLimitFlag(t *testing.T) {
	prepare(t)
	ids := seedSessions(t, 3)
	stdout, _, err := startCLI(t, "", "session", "list", "--limit", "1")
	if err != nil {
		t.Fatal(err)
	}
	rows := sessionRows(t, stdout)
	if len(rows) != 1 || !strings.Contains(rows[0], ids[2]) {
		t.Fatalf("rows %v", rows)
	}

	t.Setenv("CO_LIMIT", "1")
	stdout, _, err = startCLI(t, "", "session", "list", "--limit", "2")
	if err != nil {
		t.Fatal(err)
	}
	rows = sessionRows(t, stdout)
	if len(rows) != 2 || !strings.Contains(rows[0], ids[2]) || !strings.Contains(rows[1], ids[1]) {
		t.Fatalf("flag did not override env: %v", rows)
	}
}

func TestSessionListUsesEnvLimit(t *testing.T) {
	prepare(t)
	ids := seedSessions(t, 2)
	t.Setenv("CO_LIMIT", "1")
	stdout, _, err := startCLI(t, "", "session", "list")
	if err != nil {
		t.Fatal(err)
	}
	rows := sessionRows(t, stdout)
	if len(rows) != 1 || !strings.Contains(rows[0], ids[1]) {
		t.Fatalf("rows %v", rows)
	}
}

func TestSessionListRejectsBadLimit(t *testing.T) {
	prepare(t)
	assertUsage := func(args ...string) {
		t.Helper()
		stdout, stderr, err := startCLI(t, "", args...)
		var exitErr *exitError
		if !errors.As(err, &exitErr) || exitErr.Code != 2 {
			t.Fatalf("args %v err = %v", args, err)
		}
		if strings.Contains(stdout, "Usage:") || strings.Contains(stderr, "Usage:") {
			t.Fatalf("usage leaked stdout=%q stderr=%q", stdout, stderr)
		}
	}
	assertUsage("session", "list", "--limit", "0")
	assertUsage("session", "list", "--limit=-3")
	t.Setenv("CO_LIMIT", "many")
	assertUsage("session", "list")
}

func TestSessionListEmpty(t *testing.T) {
	prepare(t)
	stdout, stderr, err := startCLI(t, "", "session", "list")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "" {
		t.Fatalf("stdout %q", stdout)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Fatalf("usage leaked %q", stderr)
	}
}

func TestSessionListStaysInThisDirectory(t *testing.T) {
	prepare(t)
	ids := seedSessions(t, 1)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	w, err := transcript.Open(home, other, "ollama/elsewhere")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("other project")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	stdout, _, err := startCLI(t, "", "session", "list")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout, w.ID()) || strings.Contains(stdout, "other project") {
		t.Fatalf("listed another directory: %s", stdout)
	}
	rows := sessionRows(t, stdout)
	if len(rows) != 1 || !strings.Contains(rows[0], ids[0]) {
		t.Fatalf("rows %v", rows)
	}
}

func seedSessions(t *testing.T, n int) []string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, n)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range n {
		w, err := transcript.Open(home, dir, "ollama/test-model")
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Record(llm.Message{Role: "user", Content: llm.Text(fmt.Sprintf("prompt %d", i))}, false); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		when := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(sessionPath(t, home, w.ID()), when, when); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, w.ID())
	}
	return ids
}

func sessionPath(t *testing.T, home, id string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(home, ".co", "projects", "*", "sessions", id, "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("session files %v", matches)
	}
	return matches[0]
}

func sessionRows(t *testing.T, stdout string) []string {
	t.Helper()
	text := strings.TrimSuffix(stdout, "\n")
	if text == "" {
		t.Fatal("empty session list")
	}
	lines := strings.Split(text, "\n")
	header := lines[0]
	for _, column := range []string{"ID", "UPDATED", "MODEL", "TITLE"} {
		if !strings.Contains(header, column) {
			t.Fatalf("header %q", header)
		}
	}
	return lines[1:]
}
