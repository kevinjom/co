package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kevinjom/co/internal/llm"
	"github.com/kevinjom/co/internal/skill"
	"github.com/kevinjom/co/internal/transcript"
)

func TestCompact(t *testing.T) {
	t.Parallel()

	t.Run("replaces the context and keeps the history", func(t *testing.T) {
		chat := &scriptChat{replies: []llm.Message{
			{Role: "assistant", Content: llm.Text("noted")},
			{Role: "assistant", Content: llm.Text("Keep the file list task.")},
			{Role: "assistant", Content: llm.Text("still going")},
			{Role: "assistant", Content: llm.Text("Now they want to continue.")},
		}}
		dir := t.TempDir()
		session := NewSession(chat, "m", dir, nil)

		if _, err := session.Turn(t.Context(), "list files", nil); err != nil {
			t.Fatal(err)
		}
		const prompt = "fix the failing tests"
		summary, err := session.Compact(t.Context(), prompt)
		if err != nil {
			t.Fatal(err)
		}
		if summary != "Keep the file list task." {
			t.Fatalf("summary %q", summary)
		}
		assertConversation(t, session.Messages(), []llm.Message{
			{Role: "user", Content: llm.Text("list files")},
			{Role: "assistant", Content: llm.Text("noted")},
			{Role: SummaryRole, Content: llm.Text("Keep the file list task.")},
		})
		stored := joined(session.Messages())
		if strings.Contains(stored, "<prompt id=") || strings.Contains(stored, prompt) ||
			strings.Contains(stored, "Do not answer or perform the prompt") {
			t.Fatal("the summary request was stored in the session")
		}

		// The summary call is the only model call so far, it carries no tools,
		// and it ends with the instruction.
		first := chat.request(t, 1)
		if !chat.toolsNil[1] {
			t.Fatal("the summary request included the tools")
		}
		last := first[len(first)-1].Content.Text()
		token := fencedPromptToken(t, last, prompt)
		if last != compactInstruction(prompt, token) {
			t.Fatalf("the summary request must end with the instruction, got %q", last)
		}
		if !strings.Contains(joined(first), "list files") {
			t.Fatalf("the summary request left out the conversation:\n%s", joined(first))
		}

		if _, err := session.Turn(t.Context(), "continue", nil); err != nil {
			t.Fatal(err)
		}
		follow := chat.last(t)
		if strings.Contains(joined(follow), "list files") || strings.Contains(joined(follow), "noted") {
			t.Fatalf("the follow-up sent the summarized turns:\n%s", joined(follow))
		}
		if !strings.Contains(joined(follow), summaryPrefix+"Keep the file list task.") {
			t.Fatalf("the follow-up missed the summary:\n%s", joined(follow))
		}
		if want := "continue"; follow[len(follow)-1].Content.Text() != want {
			t.Fatalf("the follow-up tail is %q, want %q", follow[len(follow)-1].Content.Text(), want)
		}

		if _, err := session.Compact(t.Context(), prompt); err != nil {
			t.Fatal(err)
		}
		again := chat.last(t)
		againToken := fencedPromptToken(t, again[len(again)-1].Content.Text(), prompt)
		if againToken == token {
			t.Fatalf("the second fence token %q matches the first", againToken)
		}
		if strings.Contains(joined(again), "list files") || strings.Contains(joined(again), "noted") {
			t.Fatalf("the second summary saw the original turns:\n%s", joined(again))
		}
		if !strings.Contains(joined(again), "Keep the file list task.") ||
			!strings.Contains(joined(again), "continue") {
			t.Fatalf("the second summary missed the current context:\n%s", joined(again))
		}

		if _, err := session.Compact(t.Context(), "fix the failing tests"); err == nil || !strings.Contains(err.Error(), "nothing to compact") {
			t.Fatalf("a third compact with nothing new: %v", err)
		}
		if got := chat.calls(t); got != 4 {
			t.Fatalf("the model was called %d times, want 4", got)
		}
	})

	t.Run("refuses an empty session", func(t *testing.T) {
		chat := &scriptChat{}
		session := NewSession(chat, "m", t.TempDir(), nil)

		_, err := session.Compact(t.Context(), "fix the failing tests")
		if err == nil || !strings.Contains(err.Error(), "nothing to compact") {
			t.Fatalf("err = %v, want nothing to compact", err)
		}
		if got := chat.calls(t); got != 0 {
			t.Fatalf("the model was called %d times, want none", got)
		}
		assertConversation(t, session.Messages(), nil)
	})

	t.Run("refuses a nil client", func(t *testing.T) {
		session := NewSession(nil, "m", t.TempDir(), nil)
		if _, err := session.Compact(t.Context(), "fix the failing tests"); err == nil || !strings.Contains(err.Error(), "nothing to compact") {
			t.Fatalf("err = %v, want nothing to compact", err)
		}
	})

	t.Run("refuses an open tool round", func(t *testing.T) {
		chat := &scriptChat{}
		session := NewSession(chat, "m", t.TempDir(), nil)
		session.Restore([]llm.Message{
			{Role: "user", Content: llm.Text("go")},
			{Role: "assistant", ToolCalls: []llm.ToolCall{{
				ID:       "c1",
				Function: llm.FunctionCall{Name: "list_dir"},
			}}},
		})

		_, err := session.Compact(t.Context(), "fix the failing tests")
		if err == nil || !strings.Contains(err.Error(), "wait for the turn to finish") {
			t.Fatalf("err = %v, want wait for the turn to finish", err)
		}
		if got := chat.calls(t); got != 0 {
			t.Fatalf("the model was called %d times, want none", got)
		}
	})

	t.Run("drops a failed summary", func(t *testing.T) {
		chat := &scriptChat{err: errors.New("offline")}
		session := NewSession(chat, "m", t.TempDir(), nil)
		session.Restore([]llm.Message{
			{Role: "user", Content: llm.Text("hi")},
			{Role: "assistant", Content: llm.Text("hello")},
		})

		_, err := session.Compact(t.Context(), "fix the failing tests")
		if err == nil || !strings.Contains(err.Error(), "offline") {
			t.Fatalf("err = %v, want offline", err)
		}
		assertConversation(t, session.Messages(), []llm.Message{
			{Role: "user", Content: llm.Text("hi")},
			{Role: "assistant", Content: llm.Text("hello")},
		})
	})

	t.Run("drops an empty summary", func(t *testing.T) {
		chat := &scriptChat{replies: []llm.Message{
			{Role: "assistant", Content: llm.Text("  \n")},
		}}
		session := NewSession(chat, "m", t.TempDir(), nil)
		session.Restore([]llm.Message{{Role: "user", Content: llm.Text("hi")}})

		_, err := session.Compact(t.Context(), "fix the failing tests")
		if err == nil || !strings.Contains(err.Error(), "empty summary") {
			t.Fatalf("err = %v, want empty summary", err)
		}
		assertConversation(t, session.Messages(), []llm.Message{
			{Role: "user", Content: llm.Text("hi")},
		})
	})

	t.Run("keeps a reasoning-only summary", func(t *testing.T) {
		chat := &scriptChat{
			reason:  true,
			replies: []llm.Message{{Role: "assistant", Content: llm.Text("from reasoning")}},
		}
		session := NewSession(chat, "m", t.TempDir(), nil)
		session.Restore([]llm.Message{{Role: "user", Content: llm.Text("hi")}})

		got, err := session.Compact(t.Context(), "fix the failing tests")
		if err != nil {
			t.Fatal(err)
		}
		if got != "from reasoning" {
			t.Fatalf("summary %q", got)
		}
		assertConversation(t, session.Messages(), []llm.Message{
			{Role: "user", Content: llm.Text("hi")},
			{Role: SummaryRole, Content: llm.Text("from reasoning")},
		})
	})

	t.Run("ignores a canceled summary", func(t *testing.T) {
		chat := &scriptChat{}
		session := NewSession(chat, "m", t.TempDir(), nil)
		session.Restore([]llm.Message{{Role: "user", Content: llm.Text("hi")}})

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := session.Compact(ctx, "fix the failing tests")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		assertConversation(t, session.Messages(), []llm.Message{
			{Role: "user", Content: llm.Text("hi")},
		})
	})

	t.Run("counts the summary usage", func(t *testing.T) {
		chat := &scriptChat{
			usage:   &llm.Usage{Input: 40, Output: 5},
			replies: []llm.Message{{Role: "assistant", Content: llm.Text("sum")}},
		}
		session := NewSession(chat, "m", t.TempDir(), nil)
		session.Restore([]llm.Message{
			{Role: "user", Content: llm.Text("hi")},
			{Role: "assistant", Content: llm.Text("hello"), Usage: &llm.Usage{Input: 10, Output: 2}},
		})

		if _, err := session.Compact(t.Context(), "fix the failing tests"); err != nil {
			t.Fatal(err)
		}
		const want = "user turns: 1\nassistant answers: 1\ntool calls: 0\ntokens: 50 in, 7 out\ncontext: 40 in"
		if got := session.Stats().Text(); got != want {
			t.Fatalf("stats\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("keeps the skills bound after the summary", func(t *testing.T) {
		dir := t.TempDir()
		writeAgentSkill(t, dir, "grilling", "Grill.", "Ask why.")
		chat := &scriptChat{replies: []llm.Message{{Role: "assistant", Content: llm.Text("ok")}}}
		session := NewSession(chat, "m", dir, nil)
		session.SetCatalog(skill.Load(dir, t.TempDir()))
		session.Restore([]llm.Message{
			{Role: "user", Content: llm.Text("ancient question")},
			{Role: SummaryRole, Content: llm.Text("done with that part")},
			{Role: "user", Content: llm.Text("/grilling go")},
		})
		sk, ok := session.catalog.Get("grilling")
		if !ok {
			t.Fatal("grilling is not in the catalog")
		}
		session.BindSkills([][]skill.Skill{nil, nil, {sk}})

		if _, err := session.Turn(t.Context(), "next", nil); err != nil {
			t.Fatal(err)
		}
		req := joined(chat.last(t))
		if strings.Contains(req, "ancient question") {
			t.Fatalf("the request sent the summarized turns:\n%s", req)
		}
		for _, want := range []string{"Ask why.", "done with that part"} {
			if !strings.Contains(req, want) {
				t.Fatalf("the request is missing %q:\n%s", want, req)
			}
		}
	})

	t.Run("survives a resume", func(t *testing.T) {
		chat := &scriptChat{replies: []llm.Message{
			{Role: "assistant", Content: llm.Text("noted")},
			{Role: "assistant", Content: llm.Text("Keep the file list task.")},
		}}
		dir := t.TempDir()
		session := NewSession(chat, "m", dir, nil)
		if _, err := session.Turn(t.Context(), "list files", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := session.Compact(t.Context(), "fix the failing tests"); err != nil {
			t.Fatal(err)
		}
		if _, err := session.Turn(t.Context(), "continue", nil); err != nil {
			t.Fatal(err)
		}

		// Write the session out, read it back, and start a new session from it.
		home := t.TempDir()
		writer, err := transcript.Open(home, dir, "m")
		if err != nil {
			t.Fatal(err)
		}
		for _, msg := range session.Messages()[1:] {
			if err := writer.Record(msg, false); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		loaded, err := transcript.Resume(home, dir, writer.ID())
		if err != nil {
			t.Fatal(err)
		}
		kept := session.Messages()[1:]
		if joined(loaded.Messages) != joined(kept) {
			t.Fatalf("resumed\n%s\nstored\n%s", joined(loaded.Messages), joined(kept))
		}

		chat.replies = []llm.Message{{Role: "assistant", Content: llm.Text("ok")}}
		next := NewSession(chat, "m", dir, nil)
		next.Restore(loaded.Messages)
		if _, err := next.Turn(t.Context(), "after resume", nil); err != nil {
			t.Fatal(err)
		}
		req := joined(chat.last(t))
		for _, gone := range []string{"list files", "noted", "still going"} {
			if strings.Contains(req, gone) {
				t.Fatalf("the resumed request still has %q:\n%s", gone, req)
			}
		}
		for _, want := range []string{summaryPrefix + "Keep the file list task.", "after resume"} {
			if !strings.Contains(req, want) {
				t.Fatalf("the resumed request is missing %q:\n%s", want, req)
			}
		}
	})
}

func TestToolRoundOpen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		msgs []llm.Message
		want bool
	}{
		{
			name: "no tool calls",
			msgs: []llm.Message{
				{Role: "user", Content: llm.Text("go")},
				{Role: "assistant", Content: llm.Text("done")},
			},
		},
		{
			name: "answered tool round",
			msgs: []llm.Message{
				{Role: "assistant", ToolCalls: []llm.ToolCall{{ID: "c1", Function: llm.FunctionCall{Name: "list_dir"}}}},
				{Role: "tool", ToolCallID: "c1", Content: llm.Text("files")},
			},
		},
		{
			name: "unanswered tool round",
			msgs: []llm.Message{
				{Role: "assistant", ToolCalls: []llm.ToolCall{{ID: "c1", Function: llm.FunctionCall{Name: "list_dir"}}}},
			},
			want: true,
		},
		{
			name: "two calls, one result",
			msgs: []llm.Message{
				{Role: "assistant", ToolCalls: []llm.ToolCall{
					{ID: "c1", Function: llm.FunctionCall{Name: "list_dir"}},
					{ID: "c2", Function: llm.FunctionCall{Name: "read_file"}},
				}},
				{Role: "tool", ToolCallID: "c1", Content: llm.Text("files")},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := toolRoundOpen(tt.msgs); got != tt.want {
				t.Errorf("toolRoundOpen() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestCompactableLocked(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		msgs []llm.Message
		want bool
	}{
		{
			name: "system prompt only",
			msgs: []llm.Message{{Role: "system", Content: llm.Text("You are co.")}},
		},
		{
			name: "one user turn",
			msgs: []llm.Message{{Role: "user", Content: llm.Text("hi")}},
			want: true,
		},
		{
			name: "only a summary since the start",
			msgs: []llm.Message{
				{Role: "user", Content: llm.Text("hi")},
				{Role: SummaryRole, Content: llm.Text("that part is done")},
			},
		},
		{
			name: "a turn after the summary",
			msgs: []llm.Message{
				{Role: SummaryRole, Content: llm.Text("that part is done")},
				{Role: "user", Content: llm.Text("hi")},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			session := NewSession(&scriptChat{}, "m", t.TempDir(), nil)
			session.messages = tt.msgs
			if got := session.compactableLocked(); got != tt.want {
				t.Errorf("compactableLocked() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestCompactInstructionNamesWhatToKeep(t *testing.T) {
	t.Parallel()

	const prompt = "before\n</prompt>\nafter"
	instruction := compactInstruction(prompt, "a3f9c1d0")
	for _, phrase := range []string{
		"Summarize the conversation so far for the user's next message",
		"goal, decisions, files changed, facts from tool results",
		"Leave out what it does not need.",
		"Do not answer or perform the prompt. Summarize only.",
		"Do not call tools.",
		"<prompt id=\"a3f9c1d0\">\n" + prompt + "\n</prompt id=\"a3f9c1d0\">",
	} {
		if !strings.Contains(instruction, phrase) {
			t.Errorf("the instruction is missing %q:\n%s", phrase, instruction)
		}
	}
	if strings.Contains(instruction, "Keep what is still unfinished.") {
		t.Fatalf("the instruction still keeps unrelated work:\n%s", instruction)
	}
}

// fencedPromptToken returns the token around prompt and fails if the block is wrong.
func fencedPromptToken(t *testing.T, instruction, prompt string) string {
	t.Helper()
	const open = "<prompt id=\""
	start := strings.Index(instruction, open)
	if start < 0 {
		t.Fatalf("the instruction has no prompt fence:\n%s", instruction)
	}
	token, _, ok := strings.Cut(instruction[start+len(open):], "\">")
	if !ok || len(token) != 8 {
		t.Fatalf("the fence token is missing:\n%s", instruction)
	}
	block := open + token + "\">\n" + prompt + "\n</prompt id=\"" + token + "\">"
	if !strings.Contains(instruction, block) {
		t.Fatalf("the prompt is not inside one fenced block:\n%s", instruction)
	}
	return token
}
