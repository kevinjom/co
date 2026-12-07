// Shared test helpers for package agent: the fake model, the fake recorder,
// the canned SSE endpoint, and the fixture writers.
package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.uber.org/goleak"

	"github.com/kevinjom/co/internal/llm"
	"github.com/kevinjom/co/internal/tools"
)

// TestMain fails the package when a test leaves a goroutine behind, such as a
// title request still running after its session was dropped.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// scriptChat is a fake llm.Chatter. It replays replies in order and records
// every request it was given.
type scriptChat struct {
	mu     sync.Mutex
	err    error
	reason bool
	usage  *llm.Usage

	// replies are consumed in order. An empty list answers "ok".
	replies []llm.Message

	// requests, in order.
	requests  [][]llm.Message
	toolsNil  []bool
	models    []string
	titleReqs int
}

func (c *scriptChat) ChatStream(
	ctx context.Context,
	model string,
	messages []llm.Message,
	tools []llm.Tool,
	onChunk func(llm.StreamKind, string),
) (llm.Message, error) {
	if err := ctx.Err(); err != nil {
		return llm.Message{}, err
	}

	sent := make([]llm.Message, len(messages))
	copy(sent, messages)

	c.mu.Lock()
	c.requests = append(c.requests, sent)
	c.toolsNil = append(c.toolsNil, tools == nil)
	c.models = append(c.models, model)
	if titleRequest(sent) {
		c.titleReqs++
	}
	err := c.err
	reply, remaining := c.reply()
	c.replies = remaining
	usage := c.usage
	reason := c.reason
	c.mu.Unlock()

	if err != nil {
		return llm.Message{}, err
	}
	if usage != nil {
		reply.Usage = usage
	}
	if reason {
		if onChunk != nil {
			onChunk(llm.StreamReasoning, reply.Content.Text())
		}
		reply.Content = llm.Text("")
		return reply, nil
	}
	if onChunk != nil && reply.Content.Text() != "" {
		onChunk(llm.StreamContent, reply.Content.Text())
	}
	return reply, nil
}

// reply takes the next canned reply, or a default one.
func (c *scriptChat) reply() (llm.Message, []llm.Message) {
	if len(c.replies) > 0 {
		return c.replies[0], c.replies[1:]
	}
	return llm.Message{Role: "assistant", Content: llm.Text("ok")}, nil
}

// request returns request n as the model saw it.
func (c *scriptChat) request(t *testing.T, n int) []llm.Message {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if n >= len(c.requests) {
		t.Fatalf("%d requests, want more than %d", len(c.requests), n)
	}
	return c.requests[n]
}

func (c *scriptChat) calls(t *testing.T) int {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.requests)
}

func (c *scriptChat) last(t *testing.T) []llm.Message {
	t.Helper()
	return c.request(t, c.calls(t)-1)
}

// titleRequest reports whether messages ask for a session title.
func titleRequest(messages []llm.Message) bool {
	return len(messages) > 0 && strings.Contains(messages[0].Content.Text(), "Reply with a short title")
}

// memRecorder is a Recorder and a titler. fail makes every write fail.
type memRecorder struct {
	mu          sync.Mutex
	msgs        []llm.Message
	interrupted []bool
	skills      []string
	title       string
	calls       int
	fail        error
}

func (m *memRecorder) Record(msg llm.Message, interrupted bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if m.fail != nil {
		return m.fail
	}
	m.msgs = append(m.msgs, msg)
	m.interrupted = append(m.interrupted, interrupted)
	return nil
}

func (m *memRecorder) RecordSkillUse(name, dir, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.skills = append(m.skills, strings.Join([]string{name, dir, body}, "\n"))
	return nil
}

func (m *memRecorder) RecordTitle(title string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.title = title
	return nil
}

// sse answers chat requests with canned chunks and records the decoded bodies.
type sse struct {
	mu      sync.Mutex
	bodies  []recordedChat
	replies []sseReply
}

// sseReply writes the response for call n.
type sseReply func(w http.ResponseWriter, r *http.Request, n int)

// newSSE starts a test server. Each reply writes one response for that call
// number; calls past the end answer "ok". The server closes when the test ends.
func newSSE(t *testing.T, replies ...sseReply) (*sse, *httptest.Server) {
	t.Helper()
	s := &sse{replies: replies}
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	return s, server
}

func (s *sse) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var call recordedChat
	if err := json.Unmarshal(body, &call); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.mu.Lock()
	n := len(s.bodies)
	s.bodies = append(s.bodies, call)
	s.mu.Unlock()

	if n < len(s.replies) {
		s.replies[n](w, r, n)
		return
	}
	writeSSE(w, contentChunk("ok"))
}

// body returns the decoded request body for call n.
func (s *sse) body(t *testing.T, n int) recordedChat {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if n >= len(s.bodies) {
		t.Fatalf("%d requests, want more than %d", len(s.bodies), n)
	}
	return s.bodies[n]
}

func (s *sse) calls(t *testing.T) int {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.bodies)
}

// recordedChat is one chat request as it arrived on the wire.
type recordedChat struct {
	Messages []struct {
		Role       string `json:"role"`
		Content    string `json:"content"`
		ToolCallID string `json:"tool_call_id"`
		ToolCalls  []struct {
			ID       string `json:"id"`
			Function struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"function"`
		} `json:"tool_calls"`
	} `json:"messages"`
	Tools           []any  `json:"tools"`
	Stream          bool   `json:"stream"`
	ReasoningEffort string `json:"reasoning_effort"`
}

// users lists the user lines of one request, in order.
func (c recordedChat) users() []string {
	var out []string
	for _, msg := range c.Messages {
		if msg.Role == "user" {
			out = append(out, msg.Content)
		}
	}
	return out
}

func writeSSE(w http.ResponseWriter, chunks ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, chunk := range chunks {
		_, _ = io.WriteString(w, "data: "+chunk+"\n\n")
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}

// holdSSE writes one chunk, flushes, then blocks until the request ends.
func holdSSE(chunk string) func(http.ResponseWriter, *http.Request, int) {
	return func(w http.ResponseWriter, r *http.Request, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "cannot flush", http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, "data: "+chunk+"\n\n")
		flusher.Flush()
		<-r.Context().Done()
	}
}

func contentChunk(text string) string { return fieldChunk("content", text) }

func fieldChunk(field, text string) string {
	return chunk(map[string]any{field: text})
}

func toolChunk(id, name, arguments string) string {
	call := map[string]any{
		"function": map[string]any{"name": name, "arguments": arguments},
	}
	if id != "" {
		call["id"] = id
		call["type"] = "function"
	}
	return chunk(map[string]any{"tool_calls": []any{call}})
}

func chunk(delta map[string]any) string {
	payload, err := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"delta": delta}},
	})
	if err != nil {
		panic(err)
	}
	return string(payload)
}

// assertConversation compares a session against the messages that should follow
// the system prompt, ignoring what only a model request carried.
func assertConversation(t *testing.T, got []llm.Message, want []llm.Message) {
	t.Helper()
	if len(got) != len(want)+1 || got[0].Role != "system" {
		t.Fatalf("session has %d messages, want %d after the system prompt:\n%s",
			len(got), len(want)+1, joined(got))
	}
	for i, msg := range want {
		if got[i+1].Role != msg.Role || got[i+1].Content.Text() != msg.Content.Text() {
			t.Fatalf("message %d is %s %q, want %s %q",
				i, got[i+1].Role, got[i+1].Content.Text(), msg.Role, msg.Content.Text())
		}
	}
}

// joined flattens messages into role and text lines.
func joined(messages []llm.Message) string {
	parts := make([]string, 0, len(messages))
	for _, msg := range messages {
		parts = append(parts, msg.Role+": "+msg.Content.Text())
	}
	return strings.Join(parts, "\n")
}

// idleLanguage is a language server that answers nothing.
type idleLanguage struct{}

func (idleLanguage) Definition(context.Context, string, int, int) (string, error) {
	return "", nil
}

func (idleLanguage) References(context.Context, string, int, int) (string, error) {
	return "", nil
}

func (idleLanguage) Hover(context.Context, string, int, int) (string, error) {
	return "", nil
}

func (idleLanguage) Symbols(context.Context, string, string) (string, error) {
	return "", nil
}

func (idleLanguage) Diagnostics(context.Context, string) (string, error) {
	return "", nil
}

// idleMCP is an MCP catalog with no tools.
type idleMCP struct{}

func (idleMCP) Search(context.Context, string) (string, error) { return "", nil }
func (idleMCP) Call(context.Context, string, string, map[string]any) (string, error) {
	return "", nil
}

func offersGrep(defs []llm.Tool) bool {
	for _, def := range defs {
		if def.Function.Name == "grep" {
			return true
		}
	}
	return false
}

func writeAgentSkill(t *testing.T, cwd, name, description, body string) {
	t.Helper()
	dir := filepath.Join(cwd, ".agents", "skills", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	text := "---\nname: " + name + "\ndescription: " + description + "\n---\n" + body
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdirGit(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func writeAgentsmd(t *testing.T, path, body string) {
	t.Helper()
	writeAgentsmdBytes(t, path, []byte(body))
}

func writeAgentsmdBytes(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

var (
	_ llm.Chatter    = (*scriptChat)(nil)
	_ tools.Language = idleLanguage{}
	_ tools.MCP      = idleMCP{}
)
