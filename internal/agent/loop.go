// Package agent runs one tool loop against a chat model.
package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/kevinjom/co/internal/config"
	"github.com/kevinjom/co/internal/llm"
	"github.com/kevinjom/co/internal/skill"
	"github.com/kevinjom/co/internal/tools"
)

// Recorder stores completed messages. A nil recorder leaves history off.
// RecordSkillUse stores a skill named by the message most recently recorded.
type Recorder interface {
	Record(msg llm.Message, interrupted bool) error
	RecordSkillUse(name, dir, body string) error
}

// Session is one in-memory conversation.
type Session struct {
	client        llm.Chatter
	model         string
	cwd           string
	tools         *tools.Set
	defs          []llm.Tool
	messages      []llm.Message
	recorder      Recorder
	maxToolRounds int
	catalog       *skill.Catalog
	attached      [][]skill.Skill
	lsp           bool
	mcp           bool
	agentsmd      string
	titleWG       sync.WaitGroup
	titleMu       sync.Mutex
	msgMu         sync.Mutex
	title         string
	onTitle       func(string)
	effort        string
}

// NewSession starts a conversation rooted at cwd.
// A nil recorder does not write history.
func NewSession(client llm.Chatter, model, cwd string, recorder Recorder) *Session {
	set := tools.New(cwd)
	agentsmd := loadAgentsmd(cwd)
	session := &Session{
		client:        client,
		model:         model,
		cwd:           cwd,
		tools:         set,
		defs:          toolDefinitions(set),
		recorder:      recorder,
		maxToolRounds: config.DefaultMaxToolRounds,
		attached:      [][]skill.Skill{nil},
		agentsmd:      agentsmd,
		effort:        llm.DefaultReasoningEffort,
		messages: []llm.Message{
			{
				Role:    "system",
				Content: llm.Text(systemPrompt(cwd, false, nil, set.Search(), false, agentsmd)),
			},
		},
	}
	session.pushEffort()
	return session
}

// EnableLSP adds the read-only language-server tools and tells the model to prefer them.
// A nil service is ignored. The server is not started here.
func (s *Session) EnableLSP(lang tools.Language) {
	if lang == nil {
		return
	}
	s.tools.EnableLSP(lang)
	s.defs = toolDefinitions(s.tools)
	s.lsp = true
	s.refreshPrompt()
}

// EnableMCP adds mcp_search and mcp_call and tells the model to use them.
// A nil catalog is ignored. No server is contacted here.
func (s *Session) EnableMCP(cat tools.MCP) {
	if cat == nil {
		return
	}
	s.tools.EnableMCP(cat)
	s.defs = toolDefinitions(s.tools)
	s.mcp = true
	s.refreshPrompt()
}

// SetMaxToolRounds sets how many model calls in a turn may include tools.
// A value below 1 is ignored.
func (s *Session) SetMaxToolRounds(n int) {
	if n < 1 {
		return
	}
	s.maxToolRounds = n
}

// SetAsker installs the function ask_user calls for later turns.
// A nil asker makes that tool report that a terminal is required.
func (s *Session) SetAsker(ask tools.Asker) {
	if s == nil || s.tools == nil {
		return
	}
	s.tools.SetAsker(ask)
}

// SetModel points later turns at a different endpoint and wire model id.
// The message list is left as it is.
// The session's reasoning effort is applied to the new client.
func (s *Session) SetModel(client llm.Chatter, model string) {
	s.client = client
	s.model = model
	s.pushEffort()
}

// ReasoningEffort is the level later requests send when the provider accepts one.
func (s *Session) ReasoningEffort() string {
	if s == nil {
		return llm.DefaultReasoningEffort
	}
	s.msgMu.Lock()
	defer s.msgMu.Unlock()
	if s.effort == "" {
		return llm.DefaultReasoningEffort
	}
	return s.effort
}

// SetReasoningEffort chooses the level for later requests in this session.
// An empty level is ignored. The next launch starts at the default again.
func (s *Session) SetReasoningEffort(level string) {
	if s == nil {
		return
	}
	level = strings.TrimSpace(level)
	if level == "" {
		return
	}
	s.msgMu.Lock()
	s.effort = level
	s.msgMu.Unlock()
	s.pushEffort()
}

// effortSetter is a chat client that can change its reasoning_effort level.
type effortSetter interface {
	SetReasoningEffort(level string)
}

func (s *Session) pushEffort() {
	if s == nil || s.client == nil {
		return
	}
	setter, ok := s.client.(effortSetter)
	if !ok {
		return
	}
	setter.SetReasoningEffort(s.ReasoningEffort())
}

// Model is the wire model id for later turns.
func (s *Session) Model() string {
	return s.model
}

// DropRecorder turns history off for the rest of the process.
func (s *Session) DropRecorder() {
	s.dropRecorder()
}

// Restore appends messages from an earlier run after the system prompt.
// Those messages are not written again.
func (s *Session) Restore(messages []llm.Message) {
	s.msgMu.Lock()
	defer s.msgMu.Unlock()
	s.messages = append(s.messages, messages...)
	for range messages {
		s.attached = append(s.attached, nil)
	}
}

// BindSkills attaches skills to messages restored onto a fresh session.
// skills[i] belongs to restored message i. The stored message text is unchanged.
func (s *Session) BindSkills(skills [][]skill.Skill) {
	if s == nil || len(skills) == 0 {
		return
	}
	s.msgMu.Lock()
	defer s.msgMu.Unlock()
	if len(s.attached) != len(skills)+1 {
		return
	}
	for i, group := range skills {
		s.attached[i+1] = group
	}
}

// Messages returns a copy of the conversation, including the system prompt.
func (s *Session) Messages() []llm.Message {
	s.msgMu.Lock()
	defer s.msgMu.Unlock()
	out := make([]llm.Message, len(s.messages))
	copy(out, s.messages)
	return out
}

// Turn appends the user line and runs tools until the model answers.
// On a model error the user line stays in the session.
// When the turn is canceled after some text has arrived, that partial answer is kept too.
func (s *Session) Turn(ctx context.Context, userText string, observe Observer) (string, error) {
	return s.Reply(ctx, []string{userText}, observe)
}

// TurnContent appends one user message built from parts, then runs the tool loop.
func (s *Session) TurnContent(ctx context.Context, content llm.Content, observe Observer) (string, error) {
	return s.reply(ctx, []llm.Content{content}, observe)
}

// Reply appends each line as its own user message, then runs one tool loop.
// The model answers the lines once. An empty list does not call the model.
// On a model error the lines stay in the session.
func (s *Session) Reply(ctx context.Context, lines []string, observe Observer) (string, error) {
	return s.reply(ctx, textContents(lines), observe)
}

// ReplyContent builds the bodies from the lines and images, then sends them.
// The images join the first line, so a text-only turn stays plain.
func (s *Session) ReplyContent(
	ctx context.Context,
	lines []string,
	images []llm.Image,
	observe Observer,
) (string, error) {
	contents := textContents(lines)
	for _, img := range images {
		if len(contents) > 0 {
			contents[0] = contents[0].WithImage(img)
		}
	}
	return s.reply(ctx, contents, observe)
}

// textContents wraps each line in its own text body.
func textContents(lines []string) []llm.Content {
	contents := make([]llm.Content, len(lines))
	for i, line := range lines {
		contents[i] = llm.Text(line)
	}
	return contents
}

func (s *Session) reply(ctx context.Context, contents []llm.Content, observe Observer) (string, error) {
	if len(contents) == 0 {
		return "", nil
	}
	first := !s.hasUserMessage()
	for _, content := range contents {
		text := content.Text()
		s.keep(llm.Message{Role: "user", Content: content}, false, s.skillsOn(text))
	}
	if first {
		s.storeFallbackTitle(contents[0].Text())
		s.refineTitle(contents[0].Text())
	}
	return s.converse(ctx, observe)
}

func (s *Session) converse(ctx context.Context, observe Observer) (string, error) {
	for range s.maxToolRounds {
		msg, err := s.complete(ctx, s.defs, observe)
		if err != nil {
			return s.keepPartial(msg, err)
		}
		s.remember(msg, false)
		if len(msg.ToolCalls) == 0 {
			return msg.Content.Text(), nil
		}
		s.runTools(ctx, msg.ToolCalls, observe)
	}

	msg, err := s.complete(ctx, nil, observe)
	if err != nil {
		return s.keepPartial(msg, err)
	}
	// A tool call here was not run. Storing it would leave the next request
	// with an assistant tool call and no tool result, which the API rejects.
	msg = finishWithoutTools(msg)
	s.remember(msg, false)
	return msg.Content.Text(), nil
}

const toolRoundLimit = "Tool round limit reached."

// finishWithoutTools drops tool calls from the round that was sent with no tools.
func finishWithoutTools(msg llm.Message) llm.Message {
	if len(msg.ToolCalls) == 0 {
		return msg
	}
	msg.ToolCalls = nil
	if strings.TrimSpace(msg.Content.Text()) == "" {
		msg.Content = llm.Text(toolRoundLimit)
	}
	return msg
}

func (s *Session) complete(ctx context.Context, defs []llm.Tool, observe Observer) (llm.Message, error) {
	var reasoning strings.Builder
	msg, err := s.client.ChatStream(ctx, s.model, s.wireMessages(), defs, func(kind llm.StreamKind, text string) {
		switch kind {
		case llm.StreamContent:
			emit(observe, AnswerDelta{Text: text})
		case llm.StreamReasoning:
			reasoning.WriteString(text)
			emit(observe, ReasoningDelta{Text: text})
		default:
			panic(fmt.Sprintf("unhandled stream kind %d", kind))
		}
	})
	msg.Content = answerText(msg, reasoning.String())
	return msg, err
}

// answerText keeps a reasoning-only reply. A tool call stays content-free.
func answerText(msg llm.Message, reasoning string) llm.Content {
	text := msg.Content.Text()
	if strings.TrimSpace(text) != "" || len(msg.ToolCalls) > 0 {
		return msg.Content
	}
	return llm.Text(reasoning)
}

// hasBody reports whether the body carries text or an image.
func hasBody(content llm.Content) bool {
	if content.Plain() {
		return content.Raw != ""
	}
	return len(content.Parts) > 0
}

// keepPartial stores a canceled answer so the next turn can see what the user already saw.
// Any other error leaves the session unchanged apart from the user line.
func (s *Session) keepPartial(msg llm.Message, err error) (string, error) {
	stopped := errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
	if !stopped || !hasBody(msg.Content) {
		return "", err
	}
	msg.ToolCalls = nil
	if msg.Role == "" {
		msg.Role = "assistant"
	}
	s.remember(msg, true)
	return msg.Content.Text(), err
}

// remember keeps a finished message in the session and, when history is on, in the transcript.
// A write failure disables history for the rest of the process. The turn itself still succeeds.
func (s *Session) remember(msg llm.Message, interrupted bool) {
	s.keep(msg, interrupted, nil)
}

// keep stores msg and any skills that line named.
// The skill text is not part of msg. wireMessages appends it when calling the model.
func (s *Session) keep(msg llm.Message, interrupted bool, skills []skill.Skill) {
	s.msgMu.Lock()
	s.messages = append(s.messages, msg)
	s.attached = append(s.attached, skills)
	recorder := s.recorder
	s.msgMu.Unlock()
	if recorder == nil {
		return
	}
	if err := recorder.Record(msg, interrupted); err != nil {
		slog.Warn("session history disabled", "err", err)
		s.dropRecorder()
		return
	}
	for _, sk := range skills {
		if err := recorder.RecordSkillUse(sk.Name, sk.Dir, sk.Body); err != nil {
			slog.Warn("session history disabled", "err", err)
			s.dropRecorder()
			return
		}
	}
}

func (s *Session) dropRecorder() {
	s.msgMu.Lock()
	s.recorder = nil
	s.msgMu.Unlock()
}

// wireMessages is the chat request. A stored user line that named a skill
// is copied with that skill's text appended, so later turns send the same bytes.
// After a summary, the request is the system prompt, that summary, and the
// messages stored after it. Earlier turns stay in the session and are left out.
func (s *Session) wireMessages() []llm.Message {
	s.msgMu.Lock()
	defer s.msgMu.Unlock()
	return s.wireLocked()
}

// wireLocked builds the chat request. s.msgMu is held by the caller.
func (s *Session) wireLocked() []llm.Message {
	cut := -1
	for i := len(s.messages) - 1; i >= 0; i-- {
		if s.messages[i].Role == SummaryRole {
			cut = i
			break
		}
	}
	if cut < 0 {
		out := make([]llm.Message, len(s.messages))
		copy(out, s.messages)
		for i := range out {
			if i >= len(s.attached) {
				break
			}
			out[i].Content = withSkills(out[i].Content, s.attached[i])
		}
		return out
	}
	out := []llm.Message{}
	if len(s.messages) > 0 && s.messages[0].Role == "system" && cut != 0 {
		out = append(out, s.messages[0])
	}
	out = append(out, llm.Message{
		Role:    "user",
		Content: llm.Text(summaryPrefix + s.messages[cut].Content.Text()),
	})
	for i := cut + 1; i < len(s.messages); i++ {
		msg := s.messages[i]
		if i < len(s.attached) {
			msg.Content = withSkills(msg.Content, s.attached[i])
		}
		out = append(out, msg)
	}
	return out
}

func (s *Session) runTools(ctx context.Context, calls []llm.ToolCall, observe Observer) {
	for _, call := range calls {
		emit(observe, ToolStart{
			ID:     call.ID,
			Name:   call.Function.Name,
			Detail: tools.Detail(call.Function.Name, map[string]any(call.Function.Arguments)),
		})
		result, toolErr := s.tools.Run(ctx, call.Function.Name, map[string]any(call.Function.Arguments))
		emit(observe, ToolDone{ID: call.ID, Output: result, Err: toolErr})
		s.remember(llm.Message{
			Role:       "tool",
			Content:    llm.Text(result),
			ToolCallID: call.ID,
		}, false)
	}
}

func (s *Session) hasUserMessage() bool {
	s.msgMu.Lock()
	defer s.msgMu.Unlock()
	for _, msg := range s.messages {
		if msg.Role == "user" {
			return true
		}
	}
	return false
}

func toolDefinitions(set *tools.Set) []llm.Tool {
	schemas := set.Schemas()
	defs := make([]llm.Tool, 0, len(schemas))
	for _, schema := range schemas {
		defs = append(defs, llm.Tool{
			Type: "function",
			Function: llm.ToolSpec{
				Name:        schema.Name,
				Description: schema.Description,
				Parameters:  schema.Parameters,
			},
		})
	}
	return defs
}
