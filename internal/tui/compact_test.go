package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kevinjom/co/internal/agent"
	"github.com/kevinjom/co/internal/llm"
)

func TestCompactKeepsEarlierTurns(t *testing.T) {
	chat := &summaryChat{text: "The user asked how many files. The assistant said three."}
	dir := t.TempDir()
	session := agent.NewSession(chat, "test-model", dir, nil)
	session.Restore([]llm.Message{
		{Role: "user", Content: llm.Text("how many files?")},
		{Role: "assistant", Content: llm.Text("Three.")},
	})
	m := newModel(context.Background(), session, "test-model", dir, "")
	m.width = 80
	m.height = 24
	m.layout()
	m.paint()
	const prompt = "fix the failing tests"
	m.input.SetValue("/compact-then " + prompt)
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if !got.tab().busy || len(got.tab().queue) != 1 || got.tab().queue[0] != prompt {
		t.Fatalf("busy %v queue %#v", got.tab().busy, got.tab().queue)
	}
	if view := ansi.Strip(got.View().Content); !strings.Contains(view, "· "+prompt) {
		t.Fatalf("queue view %q", view)
	}
	got.tab().queue = append(got.tab().queue, "also this")
	updated, cmd = got.Update(awaitMsg(t, cmd))
	got = updated.(*model)
	if cmd == nil || !got.tab().busy || len(got.tab().queue) != 1 || got.tab().queue[0] != "also this" {
		t.Fatalf("busy %v queue %#v cmd %v", got.tab().busy, got.tab().queue, cmd != nil)
	}
	plain := ansi.Strip(got.renderTranscript())
	userAt := strings.Index(plain, "how many files?")
	summaryAt := strings.Index(plain, "summary")
	promptAt := strings.Index(plain, prompt)
	if userAt < 0 || summaryAt < userAt || promptAt < summaryAt || strings.Contains(plain, "also this") || !strings.Contains(plain, "Three.") || !strings.Contains(plain[summaryAt:], "said") {
		t.Fatalf("transcript %q", plain)
	}
	if strings.Contains(plain, "/compact-then") {
		t.Fatal("command was sent as a chat turn")
	}
	updated, cmd = got.Update(awaitMsg(t, cmd))
	got = updated.(*model)
	if cmd == nil || !got.tab().busy || len(got.tab().queue) != 0 {
		t.Fatalf("busy %v queue %#v cmd %v", got.tab().busy, got.tab().queue, cmd != nil)
	}
	plain = ansi.Strip(got.renderTranscript())
	if strings.Index(plain, "also this") < strings.Index(plain, prompt) {
		t.Fatalf("transcript %q", plain)
	}
	updated, _ = got.Update(awaitMsg(t, cmd))
	got = updated.(*model)
	if got.tab().busy {
		t.Fatal("turn still running")
	}
	if chat.calls != 3 {
		t.Fatalf("calls %d", chat.calls)
	}
	if len(chat.withTools) != 3 || chat.withTools[0] || !chat.withTools[1] || !chat.withTools[2] {
		t.Fatalf("tools on each call %v", chat.withTools)
	}
}

func TestCompactNeedsAConversation(t *testing.T) {
	dir := t.TempDir()
	session := agent.NewSession(&summaryChat{text: "ok"}, "test-model", dir, nil)
	m := newModel(context.Background(), session, "test-model", dir, "")
	m.width = 80
	m.height = 24
	m.layout()
	m.paint()
	m.input.SetValue("/compact-then again")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	got.tab().queue = append(got.tab().queue, "still send me")
	updated, cmd = got.Update(awaitMsg(t, cmd))
	got = updated.(*model)
	if got.input.Value() != "/compact-then again" {
		t.Fatalf("box %q", got.input.Value())
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "nothing to compact") || !strings.Contains(plain, "still send me") || strings.Contains(plain, "again") {
		t.Fatalf("transcript %q", plain)
	}
	if cmd == nil {
		t.Fatal("queued line was not sent")
	}
	updated, _ = got.Update(awaitMsg(t, cmd))
	got = updated.(*model)
	if got.tab().busy || got.tab().compactPrompt != "" {
		t.Fatal("still compacting")
	}
	for _, msg := range got.session().Messages() {
		if msg.Content.Text() == "again" {
			t.Fatal("the prompt was sent")
		}
	}
}

func TestFailedCompactKeepsADraft(t *testing.T) {
	dir := t.TempDir()
	session := agent.NewSession(&summaryChat{text: "ok"}, "test-model", dir, nil)
	m := newModel(context.Background(), session, "test-model", dir, "")
	m.width = 80
	m.height = 24
	m.layout()
	m.paint()
	m.input.SetValue("/compact-then again")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	got.input.SetValue("typing")
	updated, _ = got.Update(awaitMsg(t, cmd))
	got = updated.(*model)
	if got.input.Value() != "typing" || got.tab().busy || len(got.tab().queue) != 0 {
		t.Fatalf("box %q busy %v queue %#v", got.input.Value(), got.tab().busy, got.tab().queue)
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "nothing to compact") || strings.Contains(plain, "again") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestCompactWaitsForTheTurn(t *testing.T) {
	m := newTestModel(t)
	m.tab().busy = true
	m.input.SetValue("/compact-then fix the failing tests")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd != nil || !got.tab().busy {
		t.Fatal("compact started during a turn")
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "wait for the turn to finish") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestCanceledCompactKeepsTheTranscript(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	m.tab().compactPrompt = "fix the failing tests"
	m.tab().blocks = []block{{kind: blockUser, text: "keep"}}
	updated, _ := m.Update(compactDoneMsg{tabID: 1, id: 1, err: context.Canceled})
	got := updated.(*model)
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "keep") || !strings.Contains(plain, "interrupted") || strings.Contains(plain, "summary") || strings.Contains(plain, "fix the failing tests") {
		t.Fatalf("transcript %q", plain)
	}
	if got.tab().busy || got.tab().compactPrompt != "" || len(got.tab().queue) != 0 || got.input.Value() != "" {
		t.Fatalf("busy %v prompt %q queue %#v box %q", got.tab().busy, got.tab().compactPrompt, got.tab().queue, got.input.Value())
	}
}

func TestOldCompactIsUnknown(t *testing.T) {
	m := newTestModel(t)
	// The caret is not at the end, so Enter does not complete the unique prefix.
	setCaret(&m.input, "/compact", 0)
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd != nil || got.tab().busy {
		t.Fatal("old command started compaction")
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "unknown command") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestResumeRendersTheSummary(t *testing.T) {
	dir := t.TempDir()
	session := agent.NewSession(&summaryChat{}, "test-model", dir, nil)
	session.Restore([]llm.Message{
		{Role: "user", Content: llm.Text("how many files?")},
		{Role: "assistant", Content: llm.Text("Three.")},
		{Role: agent.SummaryRole, Content: llm.Text("The user asked how many files.")},
	})
	m := newModel(context.Background(), session, "test-model", dir, "")
	m.width = 80
	m.height = 24
	m.layout()
	m.paint()
	plain := ansi.Strip(m.renderTranscript())
	userAt := strings.Index(plain, "how many files?")
	summaryAt := strings.Index(plain, "summary")
	bodyAt := strings.Index(plain, "The user asked how many files.")
	if userAt < 0 || summaryAt < 0 || bodyAt < 0 || userAt > summaryAt || summaryAt > bodyAt || !strings.Contains(plain, "Three.") {
		t.Fatalf("transcript %q", plain)
	}
}

type summaryChat struct {
	text      string
	calls     int
	withTools []bool
}

func (c *summaryChat) ChatStream(
	_ context.Context,
	_ string,
	_ []llm.Message,
	tools []llm.Tool,
	_ func(llm.StreamKind, string),
) (llm.Message, error) {
	c.calls++
	c.withTools = append(c.withTools, len(tools) > 0)
	return llm.Message{Role: "assistant", Content: llm.Text(c.text)}, nil
}
