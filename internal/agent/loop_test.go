package agent

import (
	"strings"
	"testing"

	"github.com/kevinjom/co/internal/llm"
)

func TestToolRoundLimitDropsUnrunCalls(t *testing.T) {
	call := func(id string) llm.ToolCall {
		return llm.ToolCall{
			ID:   id,
			Type: "function",
			Function: llm.FunctionCall{
				Name:      "list_dir",
				Arguments: llm.Arguments{},
			},
		}
	}
	chat := &scriptChat{replies: []llm.Message{
		{Role: "assistant", ToolCalls: []llm.ToolCall{call("c1")}},
		{Role: "assistant", ToolCalls: []llm.ToolCall{call("c2")}},
	}}
	session := NewSession(chat, "m", t.TempDir(), nil)
	session.SetMaxToolRounds(1)

	got, err := session.Turn(t.Context(), "look", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != toolRoundLimit {
		t.Fatalf("answer %q", got)
	}
	last := session.Messages()
	final := last[len(last)-1]
	if final.Role != "assistant" || len(final.ToolCalls) != 0 || final.Content.Text() != toolRoundLimit {
		t.Fatalf("final message %+v", final)
	}

	if _, err := session.Turn(t.Context(), "next", nil); err != nil {
		t.Fatal(err)
	}
	req := chat.last(t)
	for i, msg := range req {
		if msg.Role != "assistant" || len(msg.ToolCalls) == 0 {
			continue
		}
		if i+1 >= len(req) || req[i+1].Role != "tool" {
			t.Fatalf("dangling tool call:\n%s", joined(req))
		}
	}
	if !strings.Contains(joined(req), toolRoundLimit) {
		t.Fatalf("limit note missing:\n%s", joined(req))
	}
}
