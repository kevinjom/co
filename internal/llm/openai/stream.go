package openai

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kevinjom/co/internal/llm"
)

// ChatStream sends one streaming chat completion.
// onChunk is called for each non-empty content or reasoning fragment, in order.
// A nil onChunk is ignored.
// When ctx ends mid-stream, the returned message holds the text received so far
// and its tool calls are dropped, because their arguments may be incomplete.
func (c *Client) ChatStream(
	ctx context.Context,
	model string,
	messages []llm.Message,
	tools []llm.Tool,
	onChunk func(llm.StreamKind, string),
) (llm.Message, error) {
	if err := ctx.Err(); err != nil {
		return llm.Message{}, err
	}
	if messages == nil {
		messages = []llm.Message{}
	}

	payload := chatRequest{
		Model:         model,
		Messages:      wireMessages(messages),
		Tools:         tools,
		Stream:        true,
		StreamOptions: &streamOptions{IncludeUsage: true},
	}
	if effort := c.reasoningEffort(); effort != "" {
		payload.ReasoningEffort = effort
	}
	msg, err := c.stream(ctx, payload, onChunk)
	// Ollama maps reasoning_effort onto thinking and rejects models that lack it,
	// such as qwen3-coder. Ask once more without the field.
	if err != nil && ctx.Err() == nil && payload.ReasoningEffort != "" && thinkingUnsupported(err) {
		payload.ReasoningEffort = ""
		msg, err = c.stream(ctx, payload, onChunk)
	}
	if err != nil && ctx.Err() != nil {
		msg.ToolCalls = nil
		if msg.Role == "" {
			msg.Role = "assistant"
		}
		return msg, ctx.Err()
	}
	return msg, err
}

func thinkingUnsupported(err error) bool {
	return strings.Contains(err.Error(), "does not support thinking")
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content   *string          `json:"content"`
			Reasoning *string          `json:"reasoning"`
			ToolCalls []streamToolCall `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *streamUsage `json:"usage"`
}

// streamUsage is the OpenAI usage object. Pointers keep a JSON null from
// failing the decode, and from looking like a reported zero.
type streamUsage struct {
	PromptTokens     *int `json:"prompt_tokens"`
	CompletionTokens *int `json:"completion_tokens"`
}

type streamToolCall struct {
	Index    *int   `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
	ExtraContent *llm.ExtraContent `json:"extra_content"`
}

type toolDraft struct {
	id        string
	typ       string
	name      string
	signature string
	args      strings.Builder
}

func (c *Client) stream(ctx context.Context, payload chatRequest, onChunk func(llm.StreamKind, string)) (llm.Message, error) {
	resp, err := c.send(ctx, "POST", chatCompletionsPath(c.baseURL), payload)
	if err != nil {
		return llm.Message{}, fmt.Errorf("chat: %w", err)
	}
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), maxResponseBytes)

	var content strings.Builder
	var drafts []toolDraft
	var usage *llm.Usage
	seen := 0
	sawChunk := false

	fail := func(err error) (llm.Message, error) {
		return llm.Message{Role: "assistant", Content: llm.Content{Raw: content.String()}, Usage: usage}, err
	}

	for scanner.Scan() {
		line := scanner.Text()
		seen += len(line) + 1
		if seen > maxResponseBytes {
			return fail(fmt.Errorf("chat: stream exceeds %d bytes", maxResponseBytes))
		}

		data, ok := sseData(line)
		if !ok {
			continue
		}
		if data == "[DONE]" {
			return finishStream(content.String(), drafts, usage)
		}

		sawChunk = true
		got, err := c.applyChunk(data, &content, &drafts, onChunk)
		if err != nil {
			return fail(fmt.Errorf("chat: %w", err))
		}
		if got != nil {
			usage = got
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return fail(ctx.Err())
		}
		return fail(fmt.Errorf("chat: reading stream: %w", err))
	}
	if !sawChunk {
		return llm.Message{}, fmt.Errorf("chat: empty stream")
	}
	return finishStream(content.String(), drafts, usage)
}

func sseData(line string) (string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, ":") || !strings.HasPrefix(line, "data:") {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(line, "data:")), true
}

func (c *Client) applyChunk(data string, content *strings.Builder, drafts *[]toolDraft, onChunk func(llm.StreamKind, string)) (*llm.Usage, error) {
	var chunk streamChunk
	if err := json.Unmarshal([]byte(data), &chunk); err != nil {
		return nil, fmt.Errorf("decoding stream: %w", err)
	}
	var usage *llm.Usage
	if chunk.Usage != nil {
		usage = &llm.Usage{}
		if chunk.Usage.PromptTokens != nil {
			usage.Input = *chunk.Usage.PromptTokens
		}
		if chunk.Usage.CompletionTokens != nil {
			usage.Output = *chunk.Usage.CompletionTokens
		}
	}
	if len(chunk.Choices) == 0 {
		return usage, nil
	}
	delta := chunk.Choices[0].Delta
	if delta.Content != nil && *delta.Content != "" {
		content.WriteString(*delta.Content)
		if onChunk != nil {
			onChunk(llm.StreamContent, *delta.Content)
		}
	}
	if c.compat.ReasoningDelta && delta.Reasoning != nil && *delta.Reasoning != "" && onChunk != nil {
		onChunk(llm.StreamReasoning, *delta.Reasoning)
	}
	appendToolCalls(drafts, delta.ToolCalls)
	return usage, nil
}

func appendToolCalls(drafts *[]toolDraft, calls []streamToolCall) {
	for _, call := range calls {
		idx := toolIndex(*drafts, call)
		for len(*drafts) <= idx {
			*drafts = append(*drafts, toolDraft{})
		}
		item := &(*drafts)[idx]
		if call.ID != "" {
			item.id = call.ID
		}
		if call.Type != "" {
			item.typ = call.Type
		}
		if signature := thoughtSignature(call.ExtraContent); signature != "" {
			item.signature = signature
		}
		item.name += call.Function.Name
		item.args.WriteString(call.Function.Arguments)
	}
}

// toolIndex uses the chunk index when present.
// When index is omitted, a new id or name starts another call, and a bare
// arguments fragment extends the last one.
func toolIndex(drafts []toolDraft, call streamToolCall) int {
	if call.Index != nil && *call.Index >= 0 {
		return *call.Index
	}
	if len(drafts) == 0 {
		return 0
	}
	last := drafts[len(drafts)-1]
	startsNew := call.ID != "" || call.Function.Name != ""
	occupied := last.id != "" || last.name != ""
	if startsNew && occupied {
		return len(drafts)
	}
	return len(drafts) - 1
}

func finishStream(content string, drafts []toolDraft, usage *llm.Usage) (llm.Message, error) {
	calls := make([]llm.ToolCall, 0, len(drafts))
	for _, draft := range drafts {
		args, err := decodeArguments(draft.args.String())
		if err != nil {
			return llm.Message{Role: "assistant", Content: llm.Content{Raw: content}, Usage: usage}, fmt.Errorf("chat: %w", err)
		}
		calls = append(calls, llm.ToolCall{
			ID:   draft.id,
			Type: draft.typ,
			Function: llm.FunctionCall{
				Name:      draft.name,
				Arguments: args,
			},
			ExtraContent: withThoughtSignature(draft.signature),
		})
	}
	text := content
	msg := apiMessage{Role: "assistant", Content: &text, ToolCalls: calls}.message()
	msg.Usage = usage
	return msg, nil
}

func decodeArguments(raw string) (llm.Arguments, error) {
	if strings.TrimSpace(raw) == "" {
		return llm.Arguments{}, nil
	}
	var args llm.Arguments
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return nil, fmt.Errorf("tool arguments: %w", err)
	}
	return args, nil
}
