package openai

import (
	"path/filepath"
	"strings"

	"github.com/kevinjom/co/internal/llm"
)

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
	paths := imagePaths(content)
	parts := make([]wirePart, 0, len(content.Parts))
	for _, part := range content.Parts {
		if part.Type == llm.PartImage && part.Image != nil {
			parts = append(parts, wirePart{
				Type:     "image_url",
				ImageURL: &imageURL{URL: part.Image.DataURL()},
			})
			continue
		}
		parts = append(parts, wirePart{Type: "text", Text: locateImages(part.Text, paths)})
	}
	return parts
}

// imagePaths maps a pasted file name to the path where that file was saved.
// A name with no directory is left out, so the text stays as the user wrote it.
func imagePaths(content llm.Content) map[string]string {
	paths := map[string]string{}
	for _, part := range content.Parts {
		if part.Type != llm.PartImage || part.Image == nil {
			continue
		}
		full := part.Image.FileName
		base := filepath.Base(full)
		if base == "" || base == "." || base == full || !filepath.IsAbs(full) {
			continue
		}
		paths[base] = full
	}
	return paths
}

// locateImages replaces a pasted picture's bare name with the path of the file.
// The composer keeps the short name. The model is told where the file is, so
// it does not search the project for it.
func locateImages(text string, paths map[string]string) string {
	if len(paths) == 0 || text == "" {
		return text
	}
	var b strings.Builder
	i := 0
	for i < len(text) {
		start := i
		for i < len(text) && !isWireSpace(text[i]) {
			i++
		}
		b.WriteString(expandImageField(text[start:i], paths))
		for i < len(text) && isWireSpace(text[i]) {
			b.WriteByte(text[i])
			i++
		}
	}
	return b.String()
}

func isWireSpace(b byte) bool {
	return b == ' ' || b == '\n' || b == '\t' || b == '\r'
}

func expandImageField(field string, paths map[string]string) string {
	core := strings.Trim(field, ".,;:!?()[]{}\"'`<>")
	full, ok := paths[core]
	if !ok || core == "" {
		return field
	}
	at := strings.Index(field, core)
	if at < 0 {
		return field
	}
	return field[:at] + full + field[at+len(core):]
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
