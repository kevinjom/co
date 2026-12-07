// Shared test helpers for package agent: the fake model and the fixture
// writers.
package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.uber.org/goleak"

	"github.com/kevinjom/co/internal/llm"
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

var _ llm.Chatter = (*scriptChat)(nil)
