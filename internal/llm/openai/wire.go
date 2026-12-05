package openai

import "github.com/kevinjom/co/internal/llm"

// wireMessage is the chat message on the request. Images become image_url parts
// with a data URL, which is the form OpenAI-compatible servers accept.
// A text-only body stays a plain string, because some servers reject an array.
type wireMessage struct {
	Role       string         `json:"role"`
	Content    any            `json:"content"`
	ToolCalls  []llm.ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

type wirePart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

// wireContent turns a stored body into the request form.
func wireContent(content llm.Content) any {
	if content.Plain() {
		return content.Raw
	}
	parts := make([]wirePart, 0, len(content.Parts))
	for _, part := range content.Parts {
		if part.Type == llm.PartImage && part.Image != nil {
			parts = append(parts, wirePart{
				Type:     "image_url",
				ImageURL: &imageURL{URL: part.Image.DataURL()},
			})
			continue
		}
		parts = append(parts, wirePart{Type: "text", Text: part.Text})
	}
	return parts
}

// wireMessages builds the request messages, dropping fields that stay local.
func wireMessages(messages []llm.Message) []wireMessage {
	out := make([]wireMessage, 0, len(messages))
	for _, msg := range messages {
		out = append(out, wireMessage{
			Role:       msg.Role,
			Content:    wireContent(msg.Content),
			ToolCalls:  msg.ToolCalls,
			ToolCallID: msg.ToolCallID,
		})
	}
	return out
}
