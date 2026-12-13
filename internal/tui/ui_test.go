package tui

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kevinjom/co/internal/agent"
	"github.com/kevinjom/co/internal/llm"
	"github.com/kevinjom/co/internal/llm/openai"
	"github.com/kevinjom/co/internal/skill"
)

func newTestModel(t *testing.T) *model {
	t.Helper()
	dir := t.TempDir()
	session := agent.NewSession(openai.New("http://127.0.0.1:1"), "test-model", dir, nil)
	m := newModel(context.Background(), session, "test-model", dir, "")
	m.width = 80
	m.height = 24
	m.layout()
	m.paint()
	return m
}

func press(code rune, mod tea.KeyMod) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Mod: mod}
}

func TestViewFillsTheTerminal(t *testing.T) {
	m := newTestModel(t)
	view := m.View()
	if !view.AltScreen {
		t.Fatal("alt screen disabled")
	}
	if view.MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("mouse mode %d", view.MouseMode)
	}
	plain := ansi.Strip(view.Content)
	if !strings.Contains(plain, "co") || !strings.Contains(plain, "Ask about this directory") {
		t.Fatalf("view %q", plain)
	}
	if !strings.Contains(plain, "enter send") || !strings.Contains(plain, "drag copy") {
		t.Fatalf("help missing: %q", plain)
	}
	if !strings.Contains(plain, "what do you want to cook") {
		t.Fatalf("placeholder missing: %q", plain)
	}
	if strings.Count(plain, "╭") != 1 {
		t.Fatalf("prompt border: %q", plain)
	}
	if w := lipgloss.Width(view.Content); w > 80 {
		t.Fatalf("width %d", w)
	}
	if h := lipgloss.Height(view.Content); h != 24 {
		t.Fatalf("height %d\n%s", h, plain)
	}
}

func TestWelcomeShowsTheLogo(t *testing.T) {
	m := newTestModel(t)
	raw := m.renderTranscript()
	plain := ansi.Strip(raw)
	if !strings.Contains(plain, "█") || !strings.Contains(plain, "Ask about this directory") {
		t.Fatalf("welcome %q", plain)
	}
	if raw == plain {
		t.Fatal("logo has no color")
	}
	if h := lipgloss.Height(raw); h != m.viewport.Height() {
		t.Fatalf("welcome height %d viewport %d", h, m.viewport.Height())
	}
	ask := strings.Index(plain, "Ask about")
	mark := strings.Index(plain, "█")
	if ask < 0 || mark < 0 || mark > ask {
		t.Fatalf("mark should sit above the caption: %q", plain)
	}
}

func TestWelcomeDropsTheLogoWhenNarrow(t *testing.T) {
	m := newTestModel(t)
	m.width = 16
	m.layout()
	m.paint()
	plain := ansi.Strip(m.renderTranscript())
	if strings.ContainsAny(plain, "█▀▄") {
		t.Fatalf("logo should not fit: %q", plain)
	}
	collapsed := strings.Join(strings.Fields(plain), " ")
	if !strings.Contains(collapsed, "Ask about") || !strings.Contains(collapsed, "edit files") {
		t.Fatalf("caption missing: %q", plain)
	}
}

func TestWelcomeDropsTheLogoWhenShort(t *testing.T) {
	m := newTestModel(t)
	m.height = 10
	m.layout()
	m.paint()
	plain := ansi.Strip(m.renderTranscript())
	if strings.ContainsAny(plain, "█▀▄") {
		t.Fatalf("logo should not fit: %q", plain)
	}
	if !strings.Contains(plain, "Ask about") {
		t.Fatalf("caption missing: %q", plain)
	}
}

func TestLogoKeepsItsColors(t *testing.T) {
	m := newTestModel(t)
	before := logoLines(m.renderTranscript())
	if before == "" || before == ansi.Strip(before) {
		t.Fatalf("logo %q", before)
	}
	if err := m.applyTheme("rose", false); err != nil {
		t.Fatal(err)
	}
	m.paint()
	if after := logoLines(m.renderTranscript()); after != before {
		t.Fatalf("logo followed the theme\nbefore %q\nafter %q", before, after)
	}
}

func logoLines(raw string) string {
	var b strings.Builder
	for _, line := range strings.Split(raw, "\n") {
		if strings.ContainsAny(ansi.Strip(line), "█▀▄") {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func TestLogoMarkOpensOnTheRight(t *testing.T) {
	rows := rasterLogo(logoPixels)
	mid := rows[len(rows)/2]
	if mid[2] != logoBody || mid[len(mid)-3] == logoBody {
		t.Fatalf("middle row %v", mid)
	}
	if rows[10][10] != logoEmpty {
		t.Fatalf("center %v", rows[10][10])
	}
	ring := false
	for _, row := range rows {
		for _, ink := range row {
			if ink == logoRing {
				ring = true
			}
		}
	}
	if !ring {
		t.Fatal("ring missing")
	}
}

func TestForgetScrollback(t *testing.T) {
	var buf strings.Builder
	forgetScrollback(&buf, "iTerm.app")
	if !strings.Contains(buf.String(), "\x1b[3J") || !strings.Contains(buf.String(), "1337;ClearScrollback") {
		t.Fatalf("%q", buf.String())
	}
	buf.Reset()
	forgetScrollback(&buf, "Apple_Terminal")
	if strings.Contains(buf.String(), "1337") || !strings.Contains(buf.String(), "\x1b[3J") {
		t.Fatalf("%q", buf.String())
	}
}

func TestFocusRepaints(t *testing.T) {
	m := newTestModel(t)
	_, cmd := m.Update(tea.FocusMsg{})
	if cmd == nil {
		t.Fatal("expected a repaint")
	}
}

func TestSubmitShowsUserAndStaysBusy(t *testing.T) {
	m := newTestModel(t)
	m.input.SetValue("how many lines?")
	_, cmd := m.Update(press(tea.KeyEnter, 0))
	if cmd == nil {
		t.Fatal("expected a command")
	}
	if !m.tab().busy || m.tab().activity != "thinking" {
		t.Fatalf("busy=%v status=%q", m.tab().busy, m.tab().activity)
	}
	plain := ansi.Strip(m.renderTranscript())
	if !strings.Contains(plain, "❯ how many lines?") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestEmptyEnterDoesNothing(t *testing.T) {
	m := newTestModel(t)
	_, cmd := m.Update(press(tea.KeyEnter, 0))
	if cmd != nil || m.tab().busy || len(m.tab().blocks) != 0 {
		t.Fatalf("busy=%v blocks=%d cmd=%v", m.tab().busy, len(m.tab().blocks), cmd != nil)
	}
}

func TestExitQuits(t *testing.T) {
	m := newTestModel(t)
	m.input.SetValue("exit")
	_, cmd := m.Update(press(tea.KeyEnter, 0))
	if !m.quitting || cmd == nil || !m.explainResume {
		t.Fatal("expected quit that explains how to resume")
	}
	if m.View().Content != "" {
		t.Fatal("quit view should be empty")
	}
}

func TestCtrlCQuitsWhenIdle(t *testing.T) {
	m := newTestModel(t)
	_, cmd := m.Update(press('c', tea.ModCtrl))
	if !m.quitting || cmd == nil || m.explainResume {
		t.Fatal("expected quit without a resume hint")
	}
}

func TestCtrlCCancelsBusyTurn(t *testing.T) {
	m := newTestModel(t)
	canceled := false
	m.tab().busy = true
	m.tab().cancel = func() { canceled = true }
	_, cmd := m.Update(press('c', tea.ModCtrl))
	if !canceled || m.quitting || cmd != nil {
		t.Fatalf("canceled=%v quitting=%v", canceled, m.quitting)
	}
}

func TestTurnMessagesAppendInOrder(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	m.tab().pipe = newTurnPipe()
	_, cmd := m.Update(eventMsg{tabID: 1, id: 1, event: agent.ToolStart{ID: "call_1", Name: "list_dir", Detail: "path=."}})
	if cmd == nil {
		t.Fatal("expected to keep listening")
	}
	updated, _ := m.Update(eventMsg{tabID: 1, id: 1, event: agent.AnswerDelta{Text: "two files"}})
	updated, _ = updated.(*model).Update(turnDoneMsg{tabID: 1, id: 1, answer: "two files"})
	got := updated.(*model)
	if got.tab().busy {
		t.Fatal("still busy")
	}
	plain := ansi.Strip(got.renderTranscript())
	toolAt := strings.Index(plain, "List")
	answerAt := strings.Index(plain, "two files")
	if toolAt < 0 || answerAt < 0 || toolAt > answerAt || !strings.Contains(plain, "path=.") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestReasoningStreamsBeforeTheAnswer(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.ReasoningDelta{Text: "Think"}})
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.ReasoningDelta{Text: "ing"}})
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.AnswerDelta{Text: "Hi"}})
	if len(m.tab().blocks) != 2 || m.tab().blocks[0].kind != blockReasoning || m.tab().blocks[0].text != "Thinking" {
		t.Fatalf("reasoning %+v", m.tab().blocks)
	}
	if m.tab().blocks[1].kind != blockAssistant || m.tab().blocks[1].text != "Hi" {
		t.Fatalf("answer %+v", m.tab().blocks[1])
	}
	plain := ansi.Strip(m.renderTranscript())
	if !strings.Contains(plain, "Thinking") || !strings.Contains(plain, "Hi") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestReasoningOnlyAnswerIsNotDuplicated(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.ReasoningDelta{Text: "the answer"}})
	updated, _ := m.Update(turnDoneMsg{tabID: 1, id: 1, answer: "the answer"})
	got := updated.(*model)
	if len(got.tab().blocks) != 1 || got.tab().blocks[0].kind != blockReasoning || got.tab().blocks[0].text != "the answer" {
		t.Fatalf("blocks %+v", got.tab().blocks)
	}
}

func TestAnswerDeltasGrowOneBlock(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.AnswerDelta{Text: "hel"}})
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.AnswerDelta{Text: "lo"}})
	if len(m.tab().blocks) != 1 || m.tab().blocks[0].kind != blockAssistant || m.tab().blocks[0].text != "hello" {
		t.Fatalf("blocks %+v", m.tab().blocks)
	}
	if m.tab().activity != "answering" {
		t.Fatalf("status %q", m.tab().activity)
	}
}

func TestToolErrorMarksTheLine(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.ToolStart{ID: "call_1", Name: "read_file", Detail: "path=missing"}})
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.ToolDone{ID: "call_1", Output: "error: missing", Err: errors.New("missing")}})
	if len(m.tab().blocks) != 1 || !m.tab().blocks[0].failed || !m.tab().blocks[0].done {
		t.Fatalf("blocks %+v", m.tab().blocks)
	}
	plain := ansi.Strip(m.renderTranscript())
	if !strings.Contains(plain, "Read") || !strings.Contains(plain, "path=missing") || !strings.Contains(plain, "error: missing") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestToolResultAppearsWhenTheCallFinishes(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.ToolStart{ID: "call_1", Name: "read_file", Detail: "path=main.go"}})
	if strings.Contains(ansi.Strip(m.renderTranscript()), "package main") {
		t.Fatal("running tool showed a result")
	}
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.ToolDone{ID: "call_1", Output: "package main"}})
	plain := ansi.Strip(m.renderTranscript())
	if !strings.Contains(plain, "Read") || !strings.Contains(plain, "path=main.go") || !strings.Contains(plain, "package main") {
		t.Fatalf("transcript %q", plain)
	}
	if strings.Contains(plain, "…") {
		t.Fatalf("short result clipped: %q", plain)
	}
}

func TestToolResultClipsAndStaysLiteral(t *testing.T) {
	m := newTestModel(t)
	m.tab().blocks = []block{{
		kind:   blockTool,
		tool:   "read_file",
		detail: "path=main.go",
		result: "# Title\n\n**bold**\n\n```go\nfunc main() {}\n```\nline 8\nline 9",
		done:   true,
	}}
	plain := ansi.Strip(m.renderTranscript())
	for _, want := range []string{"# Title", "**bold**", "```go", "func main() {}", "line 8", "…"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q in %q", want, plain)
		}
	}
	if strings.Contains(plain, "line 9") {
		t.Fatalf("ninth line kept: %q", plain)
	}
}

func TestHistoryRestoresToolResult(t *testing.T) {
	session := agent.NewSession(openai.New("http://127.0.0.1:1"), "test-model", t.TempDir(), nil)
	session.Restore([]llm.Message{
		{Role: "user", Content: llm.Text("read it")},
		{
			Role: "assistant",
			ToolCalls: []llm.ToolCall{{
				ID: "c1",
				Function: llm.FunctionCall{
					Name:      "bash",
					Arguments: llm.Arguments{"command": "echo hi\necho there"},
				},
			}},
		},
		{Role: "tool", ToolCallID: "c1", Content: llm.Text("exit: 0\nhi\nthere")},
	})
	blocks := historyBlocks(session)
	var found block
	for _, item := range blocks {
		if item.kind == blockTool {
			found = item
			break
		}
	}
	if !found.done || found.detail != "echo hi echo there" || found.result != "exit: 0\nhi\nthere" {
		t.Fatalf("tool block %+v", found)
	}
}

func TestCtrlCKeepsPartialAnswer(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	canceled := false
	m.tab().cancel = func() { canceled = true }
	m.Update(eventMsg{tabID: 1, id: 1, event: agent.AnswerDelta{Text: "partial answer"}})
	_, cmd := m.Update(press('c', tea.ModCtrl))
	if !canceled || m.quitting || cmd != nil {
		t.Fatalf("canceled=%v quitting=%v cmd=%v", canceled, m.quitting, cmd != nil)
	}
	updated, cmd := m.Update(turnDoneMsg{tabID: 1, id: 1, answer: "partial answer", err: context.Canceled})
	got := updated.(*model)
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "partial answer") || !strings.Contains(plain, "interrupted") {
		t.Fatalf("transcript %q", plain)
	}
	if got.tab().busy || cmd == nil {
		t.Fatal("expected the turn to finish")
	}
}

func TestStaleTurnIsIgnored(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 2
	m.tab().busy = true
	updated, _ := m.Update(turnDoneMsg{tabID: 1, id: 1, answer: "stale"})
	got := updated.(*model)
	if !got.tab().busy || len(got.tab().blocks) != 0 {
		t.Fatalf("busy=%v blocks=%d", got.tab().busy, len(got.tab().blocks))
	}
}

func TestCanceledTurnNotesInterruption(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	updated, cmd := m.Update(turnDoneMsg{tabID: 1, id: 1, err: context.Canceled})
	got := updated.(*model)
	if got.tab().busy || got.quitting || cmd == nil {
		t.Fatalf("busy=%v quitting=%v", got.tab().busy, got.quitting)
	}
	if !strings.Contains(ansi.Strip(got.renderTranscript()), "interrupted") {
		t.Fatalf("transcript %q", ansi.Strip(got.renderTranscript()))
	}
}

func TestParentCancelQuits(t *testing.T) {
	m := newTestModel(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m.ctx = ctx
	m.tab().turnID = 1
	m.tab().busy = true
	_, cmd := m.Update(turnDoneMsg{tabID: 1, id: 1, err: context.Canceled})
	if !m.quitting || cmd == nil || m.exitErr == nil {
		t.Fatal("expected quit on parent cancel")
	}
}

func TestShortPathUsesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := shortPath(home); got != "~" {
		t.Fatalf("home %q", got)
	}
	if got := shortPath(home + "/src"); got != "~/src" {
		t.Fatalf("child %q", got)
	}
}

func TestAssistantMarkdownRenders(t *testing.T) {
	m := newTestModel(t)
	m.tab().blocks = []block{{
		kind: blockAssistant,
		text: "# Title\n\nRun `go test` and **bold**.\n\n```go\nfunc main() {}\n```",
	}}
	raw := m.renderTranscript()
	plain := ansi.Strip(raw)
	for _, gone := range []string{"# Title", "**bold**", "`go test`", "```"} {
		if strings.Contains(plain, gone) {
			t.Fatalf("raw markdown %q left in %q", gone, plain)
		}
	}
	for _, want := range []string{"Title", "go test", "bold", "func main() {}"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q in %q", want, plain)
		}
	}
	if raw == plain {
		t.Fatal("markdown rendered without color")
	}
	if w := lipgloss.Width(raw); w > 80 {
		t.Fatalf("width %d", w)
	}
}

func TestBashCommandWrapsInTheTranscript(t *testing.T) {
	m := newTestModel(t)
	command := strings.TrimSpace(strings.Repeat("echo ", 40))
	m.tab().blocks = []block{{
		kind:   blockTool,
		tool:   "bash",
		detail: command,
		done:   true,
	}}
	m.tab().busy = true
	m.tab().activity = "Bash " + command
	m.paint()

	plain := ansi.Strip(m.View().Content)
	var column []string
	for _, line := range strings.Split(plain, "\n") {
		if panel := strings.Index(line, "│"); panel >= 0 {
			line = line[:panel]
		}
		column = append(column, line)
	}
	collapsed := strings.Join(strings.Fields(strings.Join(column, " ")), " ")
	if !strings.Contains(collapsed, command) {
		t.Fatalf("missing command in %q", plain)
	}
	if !strings.Contains(plain, "Bash "+command[:len("echo echo")]) {
		t.Fatalf("status missing the command: %q", plain)
	}
	transcript := ansi.Strip(m.renderTranscript())
	if strings.Contains(transcript, "…") {
		t.Fatalf("command truncated: %q", transcript)
	}
	width := m.contentWidth()
	for _, line := range strings.Split(m.renderTranscript(), "\n") {
		if w := lipgloss.Width(line); w > width {
			t.Fatalf("line width %d", w)
		}
	}
}

func TestAskQuestionWrapsInTheTranscript(t *testing.T) {
	m := newTestModel(t)
	long := "Does the @ file picker now filter to images, or show everything? Right now listProjectFiles returns every regular file in the tree."
	m.tab().blocks = []block{
		{kind: blockTool, tool: "ask_user", detail: "Which database?", result: "sqlite", done: true},
		{kind: blockTool, tool: "ask_user", detail: long, result: "show everything", done: true},
	}
	m.paint()

	plain := ansi.Strip(m.renderTranscript())
	if strings.Contains(plain, "…") {
		t.Fatalf("question truncated: %q", plain)
	}
	if !strings.Contains(plain, "Ask  Which database?") {
		t.Fatalf("short question changed shape: %q", plain)
	}
	collapsed := strings.Join(strings.Fields(plain), " ")
	if !strings.Contains(collapsed, long) || !strings.Contains(collapsed, "show everything") {
		t.Fatalf("transcript %q", plain)
	}
	width := m.contentWidth()
	for _, line := range strings.Split(m.renderTranscript(), "\n") {
		if w := lipgloss.Width(line); w > width {
			t.Fatalf("line width %d", w)
		}
	}
	lines := strings.Split(plain, "\n")
	var questionLines int
	for _, line := range lines {
		if strings.Contains(line, "file picker") || strings.Contains(line, "listProjectFiles") || strings.Contains(line, "regular file") {
			questionLines++
		}
	}
	if questionLines < 2 {
		t.Fatalf("long question stayed on one line: %q", plain)
	}
}

func TestTranscriptKindsStayDistinct(t *testing.T) {
	m := newTestModel(t)
	m.tab().blocks = []block{
		{kind: blockUser, text: "how many lines?"},
		{kind: blockReasoning, text: "Count the files."},
		{kind: blockTool, tool: "list_dir", detail: "path=."},
		{kind: blockTool, tool: "read_file", detail: "path=missing", failed: true, done: true},
		{kind: blockError, text: "something failed"},
		{kind: blockNote, text: "interrupted"},
	}
	plain := ansi.Strip(m.renderTranscript())
	for _, want := range []string{"❯ how many lines?", "thinking", "Count the files.", "List", "path=.", "Read", "path=missing", "something failed", "interrupted"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q in %q", want, plain)
		}
	}
	raw := m.renderTranscript()
	if lipgloss.Width(raw) > 80 {
		t.Fatalf("width %d\n%s", lipgloss.Width(raw), plain)
	}
	if raw == ansi.Strip(raw) {
		t.Fatal("transcript has no color")
	}
}

func TestWrapKeepsExistingLines(t *testing.T) {
	got := wrapText("one\n\ntwo", 80)
	if got != "one\n\ntwo" {
		t.Fatalf("%q", got)
	}
}

type fakeDirector struct {
	models       []string
	providers    []string
	picked       string
	bySession    map[*agent.Session]string
	session      *agent.Session
	selected     *agent.Session
	opened       []*agent.Session
	cwd          string
	ready        bool
	openErr      error
	savedTheme   string
	saveThemeErr error
	skills       []skill.Skill
	imageDir     string
}

// ImageDir returns the configured picture folder, or empty when unset.
func (f *fakeDirector) ImageDir(*agent.Session) string { return f.imageDir }

func (f *fakeDirector) Models(context.Context) ([]string, error) { return f.models, nil }
func (f *fakeDirector) Select(_ context.Context, ref string, session *agent.Session) error {
	f.picked = ref
	f.selected = session
	if session == nil {
		return nil
	}
	if f.bySession == nil {
		f.bySession = map[*agent.Session]string{}
	}
	f.bySession[session] = ref
	return nil
}
func (f *fakeDirector) Open(_ context.Context, from *agent.Session) (*agent.Session, error) {
	if f.openErr != nil {
		return nil, f.openErr
	}
	dir := f.cwd
	if dir == "" {
		dir = "."
	}
	modelName := f.Model(from)
	if modelName == "" {
		modelName = f.picked
	}
	if modelName == "" {
		modelName = "test-model"
	}
	session := agent.NewSession(openai.New("http://127.0.0.1:1"), modelName, dir, nil)
	if f.bySession == nil {
		f.bySession = map[*agent.Session]string{}
	}
	f.bySession[session] = modelName
	f.opened = append(f.opened, session)
	return session, nil
}
func (f *fakeDirector) Providers() []string          { return f.providers }
func (f *fakeDirector) CanConnect(string) error      { return nil }
func (f *fakeDirector) Connect(string, string) error { return nil }
func (f *fakeDirector) SaveTheme(name string) error {
	if f.saveThemeErr != nil {
		return f.saveThemeErr
	}
	f.savedTheme = name
	return nil
}
func (f *fakeDirector) Skills() []skill.Skill { return f.skills }
func (f *fakeDirector) Model(session *agent.Session) string {
	if session != nil {
		if name, ok := f.bySession[session]; ok {
			return name
		}
		return ""
	}
	return f.picked
}
func (f *fakeDirector) Session() *agent.Session { return f.session }
func (f *fakeDirector) Ready() bool             { return f.ready }
func (f *fakeDirector) ExitNote() string        { return "" }

func TestModelsCommandDoesNotStartATurn(t *testing.T) {
	m := newTestModel(t)
	director := &fakeDirector{
		models:  []string{"ollama/a", "ollama/b"},
		session: m.tab().session,
		ready:   true,
	}
	m.director = director
	m.input.SetValue("/models")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if got.tab().busy || got.mode != modeModels || cmd == nil {
		t.Fatalf("busy=%v mode=%d cmd=%v", got.tab().busy, got.mode, cmd != nil)
	}
	loaded := cmd().(modelsLoadedMsg)
	updated, _ = got.Update(loaded)
	got = updated.(*model)
	plain := ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "ollama/a") || !strings.Contains(plain, "ollama/b") {
		t.Fatalf("picker %q", plain)
	}

	updated, cmd = got.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if cmd == nil || got.tab().busy {
		t.Fatalf("busy=%v cmd=%v", got.tab().busy, cmd != nil)
	}
	done := cmd().(selectDoneMsg)
	updated, _ = got.Update(done)
	got = updated.(*model)
	if director.picked != "ollama/a" || got.mode != modeChat || got.modelName != "ollama/a" {
		t.Fatalf("picked %q mode %d name %q", director.picked, got.mode, got.modelName)
	}
	if got.tab().busy || strings.Contains(ansi.Strip(got.renderTranscript()), "❯ /models") {
		t.Fatal("command was sent as a chat turn")
	}
}

func TestConnectOpensProviderPicker(t *testing.T) {
	m := newTestModel(t)
	director := &fakeDirector{
		providers: []string{"gemini", "openrouter"},
		session:   m.tab().session,
		ready:     true,
	}
	m.director = director
	m.input.SetValue("/connect")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if got.tab().busy || got.mode != modeProviders || cmd != nil {
		t.Fatalf("busy=%v mode=%d cmd=%v", got.tab().busy, got.mode, cmd != nil)
	}
	plain := ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "gemini") || !strings.Contains(plain, "openrouter") || !strings.Contains(plain, "choose a provider") {
		t.Fatalf("picker %q", plain)
	}
	if h := lipgloss.Height(got.View().Content); h != 24 {
		t.Fatalf("height %d\n%s", h, plain)
	}

	updated, _ = got.Update(tea.KeyPressMsg{Text: "open"})
	got = updated.(*model)
	plain = ansi.Strip(got.View().Content)
	if strings.Contains(plain, "gemini") || !strings.Contains(plain, "openrouter") {
		t.Fatalf("filter %q", plain)
	}

	updated, cmd = got.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if cmd != nil || got.mode != modeConnect || got.connectID != "openrouter" {
		t.Fatalf("mode %d id %q cmd=%v", got.mode, got.connectID, cmd != nil)
	}
	plain = ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "key for openrouter") {
		t.Fatalf("key prompt %q", plain)
	}
	if strings.Contains(ansi.Strip(got.renderTranscript()), "❯ /connect") {
		t.Fatal("command was sent as a chat turn")
	}
}

func TestConnectWithProviderSkipsPicker(t *testing.T) {
	m := newTestModel(t)
	m.director = &fakeDirector{
		providers: []string{"gemini", "openrouter"},
		session:   m.tab().session,
		ready:     true,
	}
	m.input.SetValue("/connect gemini")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd != nil || got.mode != modeConnect || got.connectID != "gemini" {
		t.Fatalf("mode %d id %q cmd=%v", got.mode, got.connectID, cmd != nil)
	}
	plain := ansi.Strip(got.View().Content)
	if strings.Contains(plain, "openrouter") || !strings.Contains(plain, "key for gemini") {
		t.Fatalf("view %q", plain)
	}
}

func TestConnectWithNoProviders(t *testing.T) {
	m := newTestModel(t)
	m.director = &fakeDirector{session: m.tab().session, ready: true}
	m.input.SetValue("/connect")
	updated, _ := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	plain := ansi.Strip(got.View().Content)
	if got.mode != modeProviders || !strings.Contains(plain, "no providers accept an API key") {
		t.Fatalf("mode %d view %q", got.mode, plain)
	}
}

func TestTabCompletesSlashCommands(t *testing.T) {
	m := newTestModel(t)
	m.input.SetValue("/")
	m.layout()
	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "> /models") || !strings.Contains(plain, "  /connect") || !strings.Contains(plain, "up/down move") {
		t.Fatalf("suggestions %q", plain)
	}
	if h := lipgloss.Height(m.View().Content); h != 24 {
		t.Fatalf("height %d\n%s", h, plain)
	}

	updated, _ := m.Update(press(tea.KeyDown, 0))
	got := updated.(*model)
	if got.input.Value() != "/" {
		t.Fatalf("filter %q", got.input.Value())
	}
	plain = ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "> /connect") || !strings.Contains(plain, "  /models") {
		t.Fatalf("moved %q", plain)
	}

	updated, _ = got.Update(press(tea.KeyTab, 0))
	got = updated.(*model)
	if got.input.Value() != "/connect" {
		t.Fatalf("value %q", got.input.Value())
	}
	if plain = ansi.Strip(got.View().Content); strings.Contains(plain, "> /connect") {
		t.Fatalf("list lingered: %q", plain)
	}

	got.input.Focus()
	updated, _ = got.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	got = updated.(*model)
	if got.input.Value() != "/connectx" {
		t.Fatalf("typed %q", got.input.Value())
	}
}

func TestSlashListGroupsSkills(t *testing.T) {
	m := newTestModel(t)
	m.director = &fakeDirector{
		skills: []skill.Skill{{
			Name:        "grilling",
			Description: "Grill a plan.",
		}},
	}
	m.input.SetValue("/")
	m.layout()
	plain := ansi.Strip(m.View().Content)
	for _, want := range []string{"commands", "> /models", "/skill", "skills", "/grilling"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q in %q", want, plain)
		}
	}
}

func TestStatsPrintsSessionCounts(t *testing.T) {
	m := newTestModel(t)
	m.tab().session.Restore([]llm.Message{
		{Role: "user", Content: llm.Text("hi")},
		{Role: "assistant", Content: llm.Text("hello"), Usage: &llm.Usage{Input: 11, Output: 4}},
	})
	m.input.SetValue("/stats")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd != nil || got.tab().busy {
		t.Fatal("stats started a turn")
	}
	plain := ansi.Strip(got.renderTranscript())
	for _, want := range []string{
		"user turns: 1",
		"assistant answers: 1",
		"tool calls: 0",
		"tokens: 11 in, 4 out",
		"context: 11 in",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q in %q", want, plain)
		}
	}
	if strings.Contains(plain, "❯ /stats") {
		t.Fatal("command was sent as a chat turn")
	}
}

func TestReasoningEffortCommand(t *testing.T) {
	m := newTestModel(t)
	if header := ansi.Strip(m.headerLine()); !strings.Contains(header, "test-model  high") {
		t.Fatalf("header %q", header)
	}

	m.input.SetValue("/reasoning-effort")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd != nil || got.mode != modeReasoning || got.tab().busy {
		t.Fatalf("mode %d busy %v", got.mode, got.tab().busy)
	}
	view := ansi.Strip(got.View().Content)
	for _, want := range []string{"choose a reasoning effort", "low", "medium", "> high", "test-model  high"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in %q", want, view)
		}
	}

	updated, _ = got.Update(press(tea.KeyUp, 0))
	updated, cmd = updated.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if cmd == nil || got.mode != modeChat || got.session().ReasoningEffort() != "medium" {
		t.Fatalf("level %q mode %d", got.session().ReasoningEffort(), got.mode)
	}
	plain := ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "reasoning effort medium") || !strings.Contains(plain, "test-model  medium") {
		t.Fatalf("view %q", plain)
	}

	got.input.SetValue("/reasoning-effort low")
	updated, _ = got.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	plain = ansi.Strip(got.View().Content)
	if got.session().ReasoningEffort() != "low" || !strings.Contains(plain, "test-model  low") {
		t.Fatalf("level %q view %q", got.session().ReasoningEffort(), plain)
	}
	if strings.Contains(ansi.Strip(got.renderTranscript()), "❯ /reasoning-effort") {
		t.Fatal("command was sent as a chat turn")
	}
}

func TestStatsNeedsASession(t *testing.T) {
	m := newTestModel(t)
	m.tab().session = nil
	m.input.SetValue("/stats")
	updated, _ := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "select a model with /models") {
		t.Fatalf("view %q", plain)
	}
}

func TestSkillCommandInsertsTheName(t *testing.T) {
	m := newTestModel(t)
	m.director = &fakeDirector{
		session: m.tab().session,
		ready:   true,
		skills: []skill.Skill{{
			Name:        "grilling",
			Description: "Grill a plan.",
		}},
	}
	m.input.SetValue("/g")
	updated, _ := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if got.tab().busy {
		t.Fatal("skill command started a turn")
	}
	if got.input.Value() != "/grilling " {
		t.Fatalf("value %q", got.input.Value())
	}
	if got.input.Column() != len([]rune(got.input.Value())) {
		t.Fatalf("column %d", got.input.Column())
	}
	plain := ansi.Strip(got.renderTranscript())
	if strings.Contains(plain, "skill grilling") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestTabCompletesUniqueCommand(t *testing.T) {
	m := newTestModel(t)
	m.input.SetValue("/c")
	m.layout()
	if plain := ansi.Strip(m.View().Content); !strings.Contains(plain, "/connect") {
		t.Fatalf("hint %q", plain)
	}
	updated, _ := m.Update(press(tea.KeyTab, 0))
	got := updated.(*model)
	if got.input.Value() != "/connect" {
		t.Fatalf("value %q", got.input.Value())
	}
	if plain := ansi.Strip(got.View().Content); strings.Contains(plain, "tab complete") {
		t.Fatalf("hint lingered: %q", plain)
	}

	m = newTestModel(t)
	m.input.SetValue("hello")
	updated, _ = m.Update(press(tea.KeyTab, 0))
	got = updated.(*model)
	if got.input.Value() != "hello" {
		t.Fatalf("plain text %q", got.input.Value())
	}
}

func TestUnknownCommandIsNotATurn(t *testing.T) {
	m := newTestModel(t)
	m.input.SetValue("/nope")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if got.tab().busy || cmd != nil {
		t.Fatalf("busy=%v cmd=%v", got.tab().busy, cmd != nil)
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "unknown command") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestStartupEscQuits(t *testing.T) {
	m := newTestModel(t)
	m.tab().session = nil
	m.mode = modeModels
	m.startup = true
	updated, cmd := m.Update(press(tea.KeyEsc, 0))
	got := updated.(*model)
	if !got.quitting || cmd == nil {
		t.Fatal("expected quit")
	}
}

func TestStartupSlashOpensConnect(t *testing.T) {
	m := newTestModel(t)
	m.tab().session = nil
	m.mode = modeModels
	m.startup = true
	m.modelsLoaded = true
	m.modelIDs = []string{"gemini/gemini-flash-latest", "openrouter/qwen/qwen3-coder"}
	m.director = &fakeDirector{providers: []string{"gemini", "openrouter"}}

	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "/ commands") || !strings.Contains(plain, "esc quit") {
		t.Fatalf("help %q", plain)
	}

	updated, _ := m.Update(tea.KeyPressMsg{Text: "/"})
	got := updated.(*model)
	if got.mode != modeChat || got.input.Value() != "/" {
		t.Fatalf("mode %d value %q", got.mode, got.input.Value())
	}
	plain = ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "> /models") || !strings.Contains(plain, "/connect") || !strings.Contains(plain, "esc back") {
		t.Fatalf("commands %q", plain)
	}

	updated, _ = got.Update(press(tea.KeyDown, 0))
	updated, _ = updated.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if got.mode != modeProviders {
		t.Fatalf("mode %d", got.mode)
	}
	plain = ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "gemini") || !strings.Contains(plain, "esc back") {
		t.Fatalf("providers %q", plain)
	}

	updated, cmd := got.Update(press(tea.KeyEsc, 0))
	got = updated.(*model)
	if got.quitting || got.mode != modeModels || cmd != nil {
		t.Fatalf("quitting %v mode %d cmd %v", got.quitting, got.mode, cmd != nil)
	}
	plain = ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "gemini/gemini-flash-latest") {
		t.Fatalf("models %q", plain)
	}
}

func TestStartupConnectReturnsToModels(t *testing.T) {
	m := newTestModel(t)
	m.tab().session = nil
	m.mode = modeModels
	m.startup = true
	m.modelsLoaded = true
	m.modelIDs = []string{"gemini/gemini-flash-latest"}
	m.director = &fakeDirector{providers: []string{"gemini"}}
	m.filter = "/connect gemini"

	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd != nil || got.mode != modeConnect || got.connectID != "gemini" {
		t.Fatalf("mode %d id %q cmd %v", got.mode, got.connectID, cmd != nil)
	}

	updated, cmd = got.Update(press(tea.KeyEsc, 0))
	got = updated.(*model)
	if got.quitting || got.mode != modeModels || got.secret != "" || cmd != nil {
		t.Fatalf("quitting %v mode %d secret %q cmd %v", got.quitting, got.mode, got.secret, cmd != nil)
	}

	got.filter = "/connect gemini"
	updated, cmd = got.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if got.mode != modeConnect || cmd != nil {
		t.Fatalf("mode %d cmd %v", got.mode, cmd != nil)
	}
	updated, _ = got.Update(tea.KeyPressMsg{Text: "sk-test"})
	updated, cmd = updated.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if cmd == nil {
		t.Fatal("expected connect")
	}
	updated, cmd = got.Update(cmd().(connectDoneMsg))
	got = updated.(*model)
	if got.quitting || got.mode != modeModels || cmd != nil {
		t.Fatalf("quitting %v mode %d cmd %v", got.quitting, got.mode, cmd != nil)
	}
	plain := ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "saved key for gemini") || !strings.Contains(plain, "gemini/gemini-flash-latest") {
		t.Fatalf("view %q", plain)
	}
	if strings.Contains(plain, "sk-test") {
		t.Fatal("saved key is visible")
	}
}

func TestStartupUnknownCommandStaysInThePicker(t *testing.T) {
	m := newTestModel(t)
	m.tab().session = nil
	m.mode = modeModels
	m.modelsLoaded = true
	m.modelIDs = []string{"gemini/gemini-flash-latest"}
	m.filter = "/nope"
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if got.quitting || got.mode != modeModels || cmd != nil {
		t.Fatalf("quitting %v mode %d cmd %v", got.quitting, got.mode, cmd != nil)
	}
	plain := ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "unknown command") || strings.Contains(plain, "> gemini/gemini-flash-latest") {
		t.Fatalf("view %q", plain)
	}
}

func TestSlashFiltersModelsWhenASessionExists(t *testing.T) {
	m := newTestModel(t)
	m.mode = modeModels
	m.modelsLoaded = true
	m.modelIDs = []string{"gemini/gemini-flash-latest"}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "/"})
	got := updated.(*model)
	if got.mode != modeModels || got.filter != "/" || got.input.Value() != "" {
		t.Fatalf("mode %d filter %q input %q", got.mode, got.filter, got.input.Value())
	}
}

func TestModelsLoadLeavesConnectAlone(t *testing.T) {
	m := newTestModel(t)
	m.tab().session = nil
	m.mode = modeConnect
	m.connectID = "gemini"
	m.secret = "sk"
	m.pickerErr = "api key is empty"
	updated, cmd := m.Update(modelsLoadedMsg{ids: []string{"gemini/gemini-flash-latest"}})
	got := updated.(*model)
	if cmd != nil || got.mode != modeConnect || got.secret != "sk" || got.pickerErr != "api key is empty" {
		t.Fatalf("mode %d secret %q err %q cmd %v", got.mode, got.secret, got.pickerErr, cmd != nil)
	}
	if !got.modelsLoaded || len(got.modelIDs) != 1 {
		t.Fatalf("loaded %v ids %v", got.modelsLoaded, got.modelIDs)
	}
}

func TestPasteFillsConnectKey(t *testing.T) {
	m := newTestModel(t)
	m.director = &fakeDirector{session: m.tab().session, ready: true}
	m.mode = modeConnect
	m.connectID = "gemini"
	updated, _ := m.Update(tea.PasteMsg{Content: "sk-test-key\n"})
	got := updated.(*model)
	if got.secret != "sk-test-key" {
		t.Fatalf("secret %q", got.secret)
	}
	plain := ansi.Strip(got.View().Content)
	if strings.Contains(plain, "sk-test-key") {
		t.Fatal("pasted key is visible")
	}
	if !strings.Contains(plain, strings.Repeat("•", len("sk-test-key"))) {
		t.Fatalf("hidden key missing: %q", plain)
	}
}

func TestResumeRendersPriorTurns(t *testing.T) {
	dir := t.TempDir()
	session := agent.NewSession(openai.New("http://127.0.0.1:1"), "test-model", dir, nil)
	session.Restore([]llm.Message{
		{Role: "user", Content: llm.Text("how many lines?")},
		{Role: "assistant", ToolCalls: []llm.ToolCall{{
			ID:   "call-1",
			Type: "function",
			Function: llm.FunctionCall{
				Name:      "list_dir",
				Arguments: llm.Arguments{"path": "."},
			},
		}}},
		{Role: "tool", Content: llm.Text("a.go"), ToolCallID: "call-1"},
		{Role: "assistant", Content: llm.Text("There are 3 lines.")},
	})
	m := newModel(context.Background(), session, "test-model", dir, "")
	m.width = 80
	m.height = 24
	m.layout()
	m.paint()
	plain := ansi.Strip(m.renderTranscript())
	for _, want := range []string{"❯ how many lines?", "List", "path=.", "There are 3 lines."} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q in %q", want, plain)
		}
	}
	if strings.Contains(plain, "Ask about this directory") {
		t.Fatal("welcome replaced the resumed transcript")
	}
}

func TestWheelScrollsALineAtATime(t *testing.T) {
	m := newTestModel(t)
	lines := make([]string, 80)
	for i := range lines {
		lines[i] = "row"
	}
	m.tab().blocks = []block{{kind: blockNote, text: strings.Join(lines, "\n")}}
	m.layout()
	m.paint()
	if !m.viewport.AtBottom() || m.viewport.YOffset() == 0 {
		t.Fatalf("offset %d bottom %v", m.viewport.YOffset(), m.viewport.AtBottom())
	}
	bottom := m.viewport.YOffset()
	updated, _ := m.Update(tea.MouseWheelMsg{Y: 2, Button: tea.MouseWheelUp})
	got := updated.(*model)
	if got.viewport.YOffset() != bottom-1 || got.viewport.AtBottom() {
		t.Fatalf("offset %d bottom %v", got.viewport.YOffset(), got.viewport.AtBottom())
	}
	plain := ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "pgdn to follow") || !strings.Contains(plain, "┃") {
		t.Fatalf("view %q", plain)
	}
	if lipgloss.Width(got.View().Content) > 80 {
		t.Fatalf("width %d", lipgloss.Width(got.View().Content))
	}

	y := lipgloss.Height(got.headerLine()) + got.viewport.Height()
	offset := got.viewport.YOffset()
	updated, _ = got.Update(tea.MouseWheelMsg{Y: y, Button: tea.MouseWheelUp})
	got = updated.(*model)
	if got.viewport.YOffset() != offset {
		t.Fatalf("wheel over the composer moved the transcript to %d", got.viewport.YOffset())
	}

	updated, _ = got.Update(tea.MouseWheelMsg{Y: 2, Button: tea.MouseWheelDown})
	got = updated.(*model)
	if !got.viewport.AtBottom() {
		t.Fatal("wheel down should pin to the bottom again")
	}
}

func TestDragCopiesTheFrame(t *testing.T) {
	m := newTestModel(t)
	m.tab().blocks = []block{{kind: blockNote, text: "hello"}}
	m.layout()
	m.paint()
	plain := ansi.Strip(m.View().Content)
	x, y, ok := findCell(plain, "hello")
	if !ok {
		t.Fatalf("view %q", plain)
	}

	updated, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	got := updated.(*model)
	if cmd != nil || got.copied {
		t.Fatal("a click is not a selection")
	}
	updated, _ = got.Update(tea.MouseMotionMsg{X: x + 4, Y: y, Button: tea.MouseLeft})
	got = updated.(*model)
	raw := got.View().Content
	if !strings.Contains(ansi.Strip(raw), "hello") || !strings.Contains(raw, "\x1b[7") {
		t.Fatalf("highlight %q", ansi.Strip(raw))
	}
	if h := lipgloss.Height(raw); h != 24 {
		t.Fatalf("height %d", h)
	}

	updated, cmd = got.Update(tea.MouseReleaseMsg{X: x + 4, Y: y, Button: tea.MouseLeft})
	got = updated.(*model)
	if cmd == nil || !got.copied {
		t.Fatal("expected the selection on the clipboard")
	}
	text, ok := got.selectionText()
	if !ok || text != "hello" {
		t.Fatalf("copied %q", text)
	}
	if !strings.Contains(ansi.Strip(got.View().Content), "copied") {
		t.Fatal("status did not confirm the copy")
	}

	updated, _ = got.Update(tea.MouseWheelMsg{Y: 2, Button: tea.MouseWheelUp})
	got = updated.(*model)
	if got.copied || strings.Contains(got.View().Content, "\x1b[7") {
		t.Fatal("scrolling left the selection up")
	}
}

func TestCtrlCCopiesInsteadOfQuitting(t *testing.T) {
	m := newTestModel(t)
	m.sel = textSelection{phase: selectKept, ax: 0, ay: 0, bx: 1, by: 0}
	updated, cmd := m.Update(press('c', tea.ModCtrl))
	got := updated.(*model)
	if got.quitting || cmd == nil || got.sel.phase != selectNone {
		t.Fatalf("quitting %v phase %d cmd %v", got.quitting, got.sel.phase, cmd != nil)
	}
	updated, cmd = got.Update(press('c', tea.ModCtrl))
	got = updated.(*model)
	if !got.quitting || cmd == nil {
		t.Fatal("expected the next ctrl+c to quit")
	}
}

func TestSelectedStringKeepsLineBreaks(t *testing.T) {
	sel := textSelection{phase: selectKept, ax: 1, ay: 0, bx: 2, by: 1}
	got, ok := selectedString("hello\nworld", 10, 2, sel)
	if !ok || got != "ello\nwor" {
		t.Fatalf("%q %v", got, ok)
	}
	if _, ok := selectedString("hello\nworld", 10, 2, textSelection{phase: selectKept}); ok {
		t.Fatal("a click copied a cell")
	}
	wide := textSelection{phase: selectKept, ax: 0, ay: 0, bx: 1, by: 0}
	got, ok = selectedString("你a", 4, 1, wide)
	if !ok || got != "你" {
		t.Fatalf("wide %q %v", got, ok)
	}
}

func findCell(plain, needle string) (x, y int, ok bool) {
	for y, line := range strings.Split(plain, "\n") {
		i := strings.Index(line, needle)
		if i < 0 {
			continue
		}
		return ansi.StringWidthWc(line[:i]), y, true
	}
	return 0, 0, false
}

func TestWheelMovesThePicker(t *testing.T) {
	m := newTestModel(t)
	m.director = &fakeDirector{providers: []string{"gemini", "openrouter"}, session: m.tab().session, ready: true}
	m.input.SetValue("/connect")
	updated, _ := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	updated, _ = got.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	got = updated.(*model)
	plain := ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "> openrouter") || strings.Contains(plain, "> gemini") {
		t.Fatalf("picker %q", plain)
	}
}

func TestEscClosesPicker(t *testing.T) {
	m := newTestModel(t)
	m.mode = modeModels
	updated, cmd := m.Update(press(tea.KeyEsc, 0))
	got := updated.(*model)
	if got.quitting || got.mode != modeChat || cmd == nil {
		t.Fatalf("quitting=%v mode=%d", got.quitting, got.mode)
	}
}

func TestNewSessionFocusesIt(t *testing.T) {
	m := newTestModel(t)
	m.tab().blocks = []block{{kind: blockUser, text: "first"}}
	m.director = &fakeDirector{ready: true, cwd: m.cwd, session: m.tab().session}
	m.input.SetValue("/new")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd == nil {
		t.Fatal("expected a new session")
	}
	updated, _ = got.Update(cmd().(openedMsg))
	got = updated.(*model)
	if len(got.tabs) != 2 || got.focus != 1 || got.tab().session == got.tabs[0].session {
		t.Fatalf("tabs %d focus %d", len(got.tabs), got.focus)
	}
	if got.tabs[0].blocks[0].text != "first" {
		t.Fatal("lost the first transcript")
	}
	plain := ansi.Strip(got.renderTranscript())
	if strings.Contains(plain, "first") || !strings.Contains(plain, "Ask about this directory") {
		t.Fatalf("transcript %q", plain)
	}
	view := ansi.Strip(got.View().Content)
	if !strings.Contains(view, "New session") || !strings.Contains(view, "○") {
		t.Fatalf("panel %q", view)
	}
}

func TestBackgroundTurnLeavesTheVisibleTranscript(t *testing.T) {
	m := newTestModel(t)
	m.tab().blocks = []block{{kind: blockUser, text: "visible"}}
	other := agent.NewSession(openai.New("http://127.0.0.1:1"), "test-model", m.cwd, nil)
	m.tabs = append(m.tabs, newTab(2, other))
	back := &m.tabs[1]
	back.busy = true
	back.state = statusWorking
	back.turnID = 1
	before := ansi.Strip(m.renderTranscript())
	m.Update(eventMsg{tabID: 2, id: 1, event: agent.AnswerDelta{Text: "hidden"}})
	if ansi.Strip(m.renderTranscript()) != before {
		t.Fatal("visible transcript changed")
	}
	if m.tabs[1].state != statusWorking || len(m.tabs[1].blocks) != 1 || m.tabs[1].blocks[0].text != "hidden" {
		t.Fatalf("background %+v", m.tabs[1].blocks)
	}
	m.input.SetValue("next")
	_, cmd := m.Update(press(tea.KeyEnter, 0))
	if cmd == nil || !m.tab().busy || !m.tabs[1].busy {
		t.Fatalf("focused busy %v background busy %v", m.tab().busy, m.tabs[1].busy)
	}
}

func TestSessionsCommandSwitchesTranscript(t *testing.T) {
	m := newTestModel(t)
	m.tab().blocks = []block{{kind: blockUser, text: "alpha"}}
	m.tab().draft = "keep me"
	other := agent.NewSession(openai.New("http://127.0.0.1:1"), "test-model", m.cwd, nil)
	m.tabs = append(m.tabs, newTab(2, other))
	m.tabs[1].blocks = []block{{kind: blockUser, text: "beta"}}
	m.focus = 1
	m.paint()
	m.input.SetValue("/sessions")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if got.mode != modeSessions || cmd != nil {
		t.Fatalf("mode %d cmd %v", got.mode, cmd != nil)
	}
	updated, _ = got.Update(press(tea.KeyUp, 0))
	updated, _ = updated.(*model).Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if got.focus != 0 || got.mode != modeChat {
		t.Fatalf("focus %d mode %d", got.focus, got.mode)
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "alpha") || strings.Contains(plain, "beta") {
		t.Fatalf("transcript %q", plain)
	}
	if got.input.Value() != "keep me" {
		t.Fatalf("draft %q", got.input.Value())
	}
	if got.tabs[1].busy {
		t.Fatal("switching canceled the other session")
	}
}

func TestSwitchingSessionsShowsThatSessionModel(t *testing.T) {
	m := newTestModel(t)
	m.tab().model = "ollama/alpha"
	m.modelName = "ollama/alpha"
	other := agent.NewSession(openai.New("http://127.0.0.1:1"), "beta", m.cwd, nil)
	m.tabs = append(m.tabs, newTab(2, other))
	m.tabs[1].model = "ollama/beta"
	m.switchTo(1)
	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "ollama/beta") || strings.Contains(plain, "ollama/alpha") {
		t.Fatalf("view %q", plain)
	}
	m.switchTo(0)
	plain = ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "ollama/alpha") || strings.Contains(plain, "ollama/beta") {
		t.Fatalf("view %q", plain)
	}
}

func TestSelectKeepsTheOtherSessionModel(t *testing.T) {
	m := newTestModel(t)
	m.tab().model = "ollama/alpha"
	m.modelName = "ollama/alpha"
	other := agent.NewSession(openai.New("http://127.0.0.1:1"), "beta", m.cwd, nil)
	m.tabs = append(m.tabs, newTab(2, other))
	m.tabs[1].model = "ollama/beta"
	m.switchTo(1)
	m.director = &fakeDirector{ready: true, cwd: m.cwd}
	m.input.SetValue("/models ollama/gamma")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd == nil {
		t.Fatal("expected select")
	}
	updated, _ = got.Update(cmd().(selectDoneMsg))
	got = updated.(*model)
	if got.focus != 1 || got.tab().model != "ollama/gamma" || got.tabs[0].model != "ollama/alpha" {
		t.Fatalf("focus %d focused %q other %q", got.focus, got.tab().model, got.tabs[0].model)
	}
	got.switchTo(0)
	plain := ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "ollama/alpha") || strings.Contains(plain, "ollama/gamma") {
		t.Fatalf("view %q", plain)
	}
}

func TestNewSessionUsesTheFocusedModel(t *testing.T) {
	m := newTestModel(t)
	m.tab().model = "ollama/alpha"
	m.modelName = "ollama/alpha"
	other := agent.NewSession(openai.New("http://127.0.0.1:1"), "beta", m.cwd, nil)
	m.tabs = append(m.tabs, newTab(2, other))
	m.tabs[1].model = "ollama/beta"
	m.switchTo(1)
	m.director = &fakeDirector{
		ready: true,
		cwd:   m.cwd,
		bySession: map[*agent.Session]string{
			m.tabs[0].session: "ollama/alpha",
			other:             "ollama/beta",
		},
	}
	m.input.SetValue("/new")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd == nil {
		t.Fatal("expected a new session")
	}
	updated, _ = got.Update(cmd().(openedMsg))
	got = updated.(*model)
	if got.focus != 2 || got.tab().model != "ollama/beta" {
		t.Fatalf("focus %d model %q", got.focus, got.tab().model)
	}
	if got.tabs[0].model != "ollama/alpha" {
		t.Fatalf("first model %q", got.tabs[0].model)
	}
	plain := ansi.Strip(got.View().Content)
	if !strings.Contains(plain, "ollama/beta") || strings.Contains(plain, "ollama/alpha") {
		t.Fatalf("view %q", plain)
	}
}

func TestNarrowTerminalHidesTheSessionPanel(t *testing.T) {
	m := newTestModel(t)
	m.width = 40
	m.layout()
	m.paint()
	plain := ansi.Strip(m.View().Content)
	if strings.Contains(plain, "New session") {
		t.Fatalf("panel shown: %q", plain)
	}
}

func TestSessionTitleUpdatesThePanel(t *testing.T) {
	m := newTestModel(t)
	m.tab().session.Restore([]llm.Message{{Role: "user", Content: llm.Text("how many lines are in this file?")}})
	cmd := m.watchTitle(m.tab())
	if cmd == nil {
		t.Fatal("expected a title watch")
	}
	m.tab().session.SetTitle("Count the lines")
	renamed, ok := cmd().(titleMsg)
	if !ok || renamed.title != "Count the lines" {
		t.Fatalf("msg %#v", cmd)
	}
	updated, next := m.Update(renamed)
	got := updated.(*model)
	plain := ansi.Strip(got.sessionPanel())
	if got.tab().title != "Count the lines" || !strings.Contains(plain, "Count the lines") || strings.Contains(plain, "how many lines") {
		t.Fatalf("panel %q", plain)
	}
	if strings.Contains(plain, "done") || strings.Contains(plain, "new") {
		t.Fatalf("status word in %q", plain)
	}
	if next == nil {
		t.Fatal("stopped watching the title")
	}
}

func TestWorkingStatusAnimates(t *testing.T) {
	m := newTestModel(t)
	m.tab().busy = true
	m.tab().state = statusWorking
	m.tab().title = "Count the lines"
	plain := ansi.Strip(m.sessionPanel())
	first := ansi.Strip(m.spin.View())
	if strings.Contains(plain, "working") || first == "" || !strings.Contains(plain, first) {
		t.Fatalf("icon %q panel %q", first, plain)
	}
	updated, cmd := m.Update(m.spin.Tick())
	got := updated.(*model)
	second := ansi.Strip(got.spin.View())
	if second == "" || second == first || !strings.Contains(ansi.Strip(got.sessionPanel()), second) || cmd == nil {
		t.Fatalf("frame %q -> %q cmd %v", first, second, cmd != nil)
	}
}

func TestInputStaysOpenWhileBusy(t *testing.T) {
	m := newTestModel(t)
	m.input.Focus()
	m.input.SetValue("hello")
	m.Update(press(tea.KeyEnter, 0))
	if !m.tab().busy || !m.input.Focused() {
		t.Fatalf("busy %v focused %v", m.tab().busy, m.input.Focused())
	}
	updated, _ := m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	got := updated.(*model)
	if got.input.Value() != "a" || got.tab().turnID != 1 {
		t.Fatalf("value %q turn %d", got.input.Value(), got.tab().turnID)
	}
}

func TestEnterWhileBusyQueuesTheLine(t *testing.T) {
	m := newTestModel(t)
	m.tab().busy = true
	m.tab().turnID = 4
	m.input.SetValue("look here")
	_, cmd := m.Update(press(tea.KeyEnter, 0))
	if cmd != nil || !m.tab().busy || m.tab().turnID != 4 || m.input.Value() != "" {
		t.Fatalf("busy %v turn %d value %q cmd %v", m.tab().busy, m.tab().turnID, m.input.Value(), cmd != nil)
	}
	if len(m.tab().queue) != 1 || m.tab().queue[0] != "look here" {
		t.Fatalf("queue %#v", m.tab().queue)
	}
	if strings.Contains(ansi.Strip(m.renderTranscript()), "look here") {
		t.Fatal("queued line entered the transcript")
	}
	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "· look here") || !strings.Contains(plain, "enter queue") {
		t.Fatalf("view %q", plain)
	}
	if h := lipgloss.Height(m.View().Content); h != 24 {
		t.Fatalf("height %d", h)
	}

	m.input.SetValue("and the tests")
	m.Update(press(tea.KeyEnter, 0))
	plain = ansi.Strip(m.View().Content)
	first := strings.Index(plain, "· look here")
	second := strings.Index(plain, "· and the tests")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("queue order %q", plain)
	}
}

func TestFinishedTurnNotesHowLongItCooked(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	updated, _ := m.Update(turnDoneMsg{tabID: 1, id: 1, answer: "done", elapsed: 1500 * time.Millisecond})
	got := updated.(*model)
	plain := ansi.Strip(got.renderTranscript())
	done := strings.Index(plain, "done")
	cooked := strings.Index(plain, "cooked for 1.5s")
	if done < 0 || cooked < 0 || done > cooked {
		t.Fatalf("transcript %q", plain)
	}
}

func TestCookedFor(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{d: 400 * time.Microsecond, want: "cooked for 1ms"},
		{d: 840 * time.Millisecond, want: "cooked for 840ms"},
		{d: time.Second, want: "cooked for 1s"},
		{d: 1500 * time.Millisecond, want: "cooked for 1.5s"},
		{d: 90 * time.Second, want: "cooked for 1m30s"},
		{d: 2 * time.Minute, want: "cooked for 2m"},
	}
	for _, tc := range cases {
		if got := cookedFor(tc.d); got != tc.want {
			t.Fatalf("cookedFor(%s) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestFinishedTurnSendsTheQueue(t *testing.T) {
	m := newTestModel(t)
	m.tab().turnID = 1
	m.tab().busy = true
	m.tab().queue = steerQueue{"one", "two"}
	updated, cmd := m.Update(turnDoneMsg{tabID: 1, id: 1, answer: "done"})
	got := updated.(*model)
	if cmd == nil || !got.tab().busy || len(got.tab().queue) != 1 || got.tab().queue[0] != "two" || got.tab().turnID != 2 {
		t.Fatalf("busy %v turn %d queue %#v cmd %v", got.tab().busy, got.tab().turnID, got.tab().queue, cmd != nil)
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "one") || strings.Contains(plain, "two") {
		t.Fatalf("transcript %q", plain)
	}
	view := ansi.Strip(got.View().Content)
	if strings.Contains(view, "· one") || !strings.Contains(view, "· two") {
		t.Fatalf("view %q", view)
	}
}

func TestCommandWhileBusyIsNotQueued(t *testing.T) {
	m := newTestModel(t)
	m.tab().busy = true
	m.tab().turnID = 2
	m.director = &fakeDirector{models: []string{"ollama/a"}, session: m.tab().session, ready: true}
	m.input.SetValue("/models")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd == nil || got.mode != modeModels || len(got.tab().queue) != 0 || !got.tab().busy {
		t.Fatalf("mode %d busy %v queue %#v cmd %v", got.mode, got.tab().busy, got.tab().queue, cmd != nil)
	}
}

func TestCtrlCClearsTheBoxBeforeStopping(t *testing.T) {
	m := newTestModel(t)
	canceled := false
	m.tab().busy = true
	m.tab().cancel = func() { canceled = true }
	m.tab().queue = steerQueue{"stay"}
	m.input.SetValue("draft")
	m.Update(press('c', tea.ModCtrl))
	if canceled || m.input.Value() != "" || len(m.tab().queue) != 1 || m.quitting {
		t.Fatalf("canceled %v value %q queue %#v", canceled, m.input.Value(), m.tab().queue)
	}
	m.Update(press('c', tea.ModCtrl))
	if !canceled || len(m.tab().queue) != 0 || m.quitting {
		t.Fatalf("canceled %v queue %#v quitting %v", canceled, m.tab().queue, m.quitting)
	}
}

func TestEscRecallsTheNewestQueuedLine(t *testing.T) {
	m := newTestModel(t)
	m.tab().busy = true
	m.tab().queue = steerQueue{"first", "second"}
	m.input.SetValue("typing")
	m.Update(press(tea.KeyEsc, 0))
	if m.input.Value() != "typing" || len(m.tab().queue) != 2 {
		t.Fatalf("value %q queue %#v", m.input.Value(), m.tab().queue)
	}
	m.input.SetValue("")
	m.Update(press(tea.KeyEsc, 0))
	if m.input.Value() != "second" || len(m.tab().queue) != 1 || m.tab().queue[0] != "first" {
		t.Fatalf("value %q queue %#v", m.input.Value(), m.tab().queue)
	}
	plain := ansi.Strip(m.View().Content)
	if strings.Contains(plain, "· second") || !strings.Contains(plain, "· first") {
		t.Fatalf("view %q", plain)
	}
}

type holdChat struct {
	release chan struct{}
}

func (h *holdChat) ChatStream(ctx context.Context, _ string, _ []llm.Message, tools []llm.Tool, _ func(llm.StreamKind, string)) (llm.Message, error) {
	if len(tools) == 0 {
		return llm.Message{Role: "assistant", Content: llm.Text("title")}, nil
	}
	select {
	case <-ctx.Done():
		return llm.Message{}, ctx.Err()
	case <-h.release:
		return llm.Message{Role: "assistant", Content: llm.Text("ok")}, nil
	}
}

func newStartupModel(t *testing.T, queries []string) *model {
	t.Helper()
	dir := t.TempDir()
	hold := &holdChat{release: make(chan struct{})}
	session := agent.NewSession(hold, "test-model", dir, nil)
	m := newModel(context.Background(), session, "test-model", dir, "")
	m.width = 80
	m.height = 24
	m.startupQueries = queries
	m.layout()
	m.paint()
	t.Cleanup(func() {
		if m.tab().cancel != nil {
			m.tab().cancel()
		}
		close(hold.release)
	})
	m.Init()
	return m
}

func TestStartupQueuesLaterQueries(t *testing.T) {
	m := newStartupModel(t, []string{"fix the parser", "add a test", "run the tests"})
	if !m.tab().busy || m.tab().turnID != 1 {
		t.Fatalf("busy %v turn %d", m.tab().busy, m.tab().turnID)
	}
	if len(m.tab().queue) != 2 || m.tab().queue[0] != "add a test" || m.tab().queue[1] != "run the tests" {
		t.Fatalf("queue %#v", m.tab().queue)
	}
	plain := ansi.Strip(m.View().Content)
	user := strings.Index(plain, "fix the parser")
	add := strings.Index(plain, "· add a test")
	run := strings.Index(plain, "· run the tests")
	if user < 0 || add < user || run < add || strings.Contains(plain, "· fix the parser") {
		t.Fatalf("view %q", plain)
	}
}

func TestStartupFollowUpSendsQueuedQueries(t *testing.T) {
	m := newStartupModel(t, []string{"fix the parser", "add a test", "run the tests"})
	updated, cmd := m.Update(turnDoneMsg{tabID: 1, id: 1, answer: "done"})
	got := updated.(*model)
	if cmd == nil || !got.tab().busy || got.tab().turnID != 2 || len(got.tab().queue) != 1 || got.tab().queue[0] != "run the tests" {
		t.Fatalf("busy %v turn %d queue %#v cmd %v", got.tab().busy, got.tab().turnID, got.tab().queue, cmd != nil)
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "add a test") || strings.Contains(plain, "run the tests") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestStartupAppendsALineTypedWhileBusy(t *testing.T) {
	m := newStartupModel(t, []string{"fix the parser", "add a test", "run the tests"})
	m.input.SetValue("also this")
	m.Update(press(tea.KeyEnter, 0))
	queue := m.tab().queue
	if len(queue) != 3 || queue[0] != "add a test" || queue[1] != "run the tests" || queue[2] != "also this" {
		t.Fatalf("queue %#v", queue)
	}
	m.input.SetValue("and that")
	m.Update(press(tea.KeyEnter, 0))
	queue = m.tab().queue
	if len(queue) != 4 || queue[2] != "also this" || queue[3] != "and that" {
		t.Fatalf("queue %#v", queue)
	}
	updated, _ := m.Update(turnDoneMsg{tabID: 1, id: 1, answer: "done"})
	got := updated.(*model)
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "add a test") || strings.Contains(plain, "also this") || strings.Contains(plain, "run the tests") {
		t.Fatalf("transcript %q", plain)
	}
	if len(got.tab().queue) != 3 || got.tab().queue[0] != "run the tests" {
		t.Fatalf("queue %#v", got.tab().queue)
	}
	updated, _ = got.Update(turnDoneMsg{tabID: 1, id: 2, answer: "done"})
	got = updated.(*model)
	plain = ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "run the tests") || strings.Contains(plain, "also this") {
		t.Fatalf("transcript %q", plain)
	}
	if len(got.tab().queue) != 2 || got.tab().queue[0] != "also this" || got.tab().queue[1] != "and that" {
		t.Fatalf("queue %#v", got.tab().queue)
	}
	updated, _ = got.Update(turnDoneMsg{tabID: 1, id: 3, answer: "done"})
	got = updated.(*model)
	plain = ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "also this") || strings.Contains(plain, "and that") || len(got.tab().queue) != 1 || got.tab().queue[0] != "and that" {
		t.Fatalf("transcript %q queue %#v", plain, got.tab().queue)
	}
}

func TestStartupEscRecallsTheNewestQuery(t *testing.T) {
	m := newStartupModel(t, []string{"fix the parser", "add a test", "run the tests"})
	m.Update(press(tea.KeyEsc, 0))
	if m.input.Value() != "run the tests" || len(m.tab().queue) != 1 || m.tab().queue[0] != "add a test" {
		t.Fatalf("value %q queue %#v", m.input.Value(), m.tab().queue)
	}
	plain := ansi.Strip(m.View().Content)
	if strings.Contains(plain, "· run the tests") || !strings.Contains(plain, "· add a test") {
		t.Fatalf("view %q", plain)
	}
}

func TestStartupCtrlCDropsTheQueue(t *testing.T) {
	m := newStartupModel(t, []string{"fix the parser", "add a test", "run the tests"})
	m.Update(press('c', tea.ModCtrl))
	if len(m.tab().queue) != 0 {
		t.Fatalf("queue %#v", m.tab().queue)
	}
	updated, _ := m.Update(turnDoneMsg{tabID: 1, id: 1, err: context.Canceled})
	got := updated.(*model)
	if got.tab().busy || got.tab().turnID != 1 || len(got.tab().queue) != 0 {
		t.Fatalf("busy %v turn %d queue %#v", got.tab().busy, got.tab().turnID, got.tab().queue)
	}
	plain := ansi.Strip(got.renderTranscript())
	if strings.Contains(plain, "add a test") || strings.Contains(plain, "run the tests") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestStartupFailedTurnStillDrains(t *testing.T) {
	m := newStartupModel(t, []string{"fix the parser", "add a test"})
	updated, cmd := m.Update(turnDoneMsg{tabID: 1, id: 1, err: errors.New("model failed")})
	got := updated.(*model)
	if cmd == nil || !got.tab().busy || got.tab().turnID != 2 || len(got.tab().queue) != 0 {
		t.Fatalf("busy %v turn %d queue %#v cmd %v", got.tab().busy, got.tab().turnID, got.tab().queue, cmd != nil)
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "model failed") || !strings.Contains(plain, "add a test") {
		t.Fatalf("transcript %q", plain)
	}
}

func TestQueueBelongsToTheSession(t *testing.T) {
	m := newTestModel(t)
	m.tab().busy = true
	m.tab().queue = steerQueue{"only mine"}
	other := agent.NewSession(openai.New("http://127.0.0.1:1"), "test-model", m.cwd, nil)
	m.tabs = append(m.tabs, newTab(2, other))
	m.switchTo(1)
	if strings.Contains(ansi.Strip(m.View().Content), "only mine") {
		t.Fatal("other session shows the queue")
	}
	m.input.SetValue("hello")
	_, cmd := m.Update(press(tea.KeyEnter, 0))
	if cmd == nil || len(m.tabs[0].queue) != 1 || m.tabs[0].queue[0] != "only mine" {
		t.Fatalf("queue %#v cmd %v", m.tabs[0].queue, cmd != nil)
	}
	m.switchTo(0)
	if !strings.Contains(ansi.Strip(m.View().Content), "· only mine") {
		t.Fatal("queue lost")
	}
}

func TestCoalesceKeepsToolBoundaries(t *testing.T) {
	pending := coalesceTurn(nil, eventMsg{id: 1, event: agent.AnswerDelta{Text: "a"}})
	pending = coalesceTurn(pending, eventMsg{id: 1, event: agent.AnswerDelta{Text: "b"}})
	pending = coalesceTurn(pending, eventMsg{id: 1, event: agent.ToolStart{ID: "1", Name: "list_dir"}})
	pending = coalesceTurn(pending, eventMsg{id: 1, event: agent.AnswerDelta{Text: "c"}})
	if len(pending) != 3 {
		t.Fatalf("len %d", len(pending))
	}
	got, ok := pending[0].(eventMsg)
	if !ok {
		t.Fatalf("first %T", pending[0])
	}
	delta, ok := got.event.(agent.AnswerDelta)
	if !ok || delta.Text != "ab" {
		t.Fatalf("delta %#v", got.event)
	}
}

func TestFocusedStreamPaintsBeforeTheTurnEnds(t *testing.T) {
	m := newTestModel(t)
	gate := &gateChat{entered: make(chan struct{}), release: make(chan struct{})}
	var once sync.Once
	release := func() { once.Do(func() { close(gate.release) }) }
	defer release()
	m.tab().session = agent.NewSession(gate, "test-model", m.cwd, nil)
	cmd := m.startTurn(m.tab(), []string{"q"})
	select {
	case <-gate.entered:
	case <-time.After(time.Second):
		t.Fatal("stream did not start")
	}
	updated, cmd := m.Update(awaitMsg(t, cmd))
	got := updated.(*model)
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "hel") || strings.Contains(plain, "hello") || !got.tab().busy || got.tab().activity != "answering" {
		t.Fatalf("busy %v activity %q transcript %q", got.tab().busy, got.tab().activity, plain)
	}
	release()
	updated, _ = got.Update(awaitMsg(t, cmd))
	got = updated.(*model)
	plain = ansi.Strip(got.renderTranscript())
	if got.tab().busy || got.tab().state != statusDone || !strings.Contains(plain, "hello") {
		t.Fatalf("busy %v state %v transcript %q", got.tab().busy, got.tab().state, plain)
	}
	answers := 0
	for _, block := range got.tab().blocks {
		if block.kind == blockAssistant {
			answers++
			if block.text != "hello" {
				t.Fatalf("answer %q", block.text)
			}
		}
	}
	if answers != 1 {
		t.Fatalf("assistant blocks %d", answers)
	}
}

func TestBackgroundStreamIsNotHeld(t *testing.T) {
	const chunks = 1000
	flood := &floodChat{n: chunks, done: make(chan struct{})}
	m := newTestModel(t)
	m.tab().blocks = []block{{kind: blockUser, text: "visible"}}
	m.tabs = append(m.tabs, newTab(2, agent.NewSession(flood, "test-model", m.cwd, nil)))
	cmd := m.startTurn(&m.tabs[1], []string{"hi"})
	select {
	case <-flood.done:
	case <-time.After(time.Second):
		t.Fatal("background stream blocked on the UI")
	}
	if strings.Contains(ansi.Strip(m.renderTranscript()), "xxx") {
		t.Fatal("visible transcript changed while the other session streamed")
	}

	got := m
	deadline := time.Now().Add(time.Second)
	for got.tabs[1].state != statusDone {
		if time.Now().After(deadline) {
			t.Fatalf("state %v", got.tabs[1].state)
		}
		updated, next := got.Update(awaitMsg(t, cmd))
		got = updated.(*model)
		cmd = next
	}
	if got.focus != 0 {
		t.Fatalf("focus %d", got.focus)
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "visible") || strings.Contains(plain, "xxx") {
		t.Fatalf("transcript %q", plain)
	}
	answers := 0
	for _, block := range got.tabs[1].blocks {
		if block.kind != blockAssistant {
			continue
		}
		answers++
		if block.text != strings.Repeat("x", chunks) {
			t.Fatalf("answer length %d", len(block.text))
		}
	}
	if answers != 1 {
		t.Fatalf("assistant blocks %d", answers)
	}
	panel := ansi.Strip(got.sessionPanel())
	if !strings.Contains(panel, "●") || !strings.Contains(panel, "○") {
		t.Fatalf("panel %q", panel)
	}
}

func awaitMsg(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("nil cmd")
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return msg
	}
	ch := make(chan tea.Msg, len(batch))
	for _, item := range batch {
		go func() {
			if item == nil {
				ch <- nil
				return
			}
			ch <- item()
		}()
	}
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	pending := len(batch)
	for pending > 0 {
		select {
		case got := <-ch:
			pending--
			if _, tick := got.(spinner.TickMsg); tick || got == nil {
				continue
			}
			if _, wake := got.(pipeMsg); wake {
				return got
			}
		case <-timer.C:
			t.Fatal("timed out waiting for the turn")
		}
	}
	t.Fatal("turn produced no event")
	return nil
}

type floodChat struct {
	n    int
	done chan struct{}
}

func (f *floodChat) ChatStream(
	_ context.Context,
	_ string,
	_ []llm.Message,
	_ []llm.Tool,
	onChunk func(llm.StreamKind, string),
) (llm.Message, error) {
	var b strings.Builder
	for range f.n {
		if onChunk != nil {
			onChunk(llm.StreamContent, "x")
		}
		b.WriteString("x")
	}
	close(f.done)
	return llm.Message{Role: "assistant", Content: llm.Text(b.String())}, nil
}

type gateChat struct {
	entered chan struct{}
	release chan struct{}
}

func (g *gateChat) ChatStream(
	_ context.Context,
	_ string,
	_ []llm.Message,
	_ []llm.Tool,
	onChunk func(llm.StreamKind, string),
) (llm.Message, error) {
	if onChunk != nil {
		onChunk(llm.StreamContent, "hel")
	}
	close(g.entered)
	<-g.release
	if onChunk != nil {
		onChunk(llm.StreamContent, "lo")
	}
	return llm.Message{Role: "assistant", Content: llm.Text("hello")}, nil
}

func TestThemeSwitch(t *testing.T) {
	m := newTestModel(t)
	director := &fakeDirector{saveThemeErr: errors.New("disk full")}
	m.director = director
	if m.theme.name != "teal" || m.theme.accentHex != "#5EEAD4" {
		t.Fatalf("default name %q accent %q", m.theme.name, m.theme.accentHex)
	}

	m.input.SetValue("/theme nope")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	got := updated.(*model)
	if cmd != nil || got.theme.name != "teal" {
		t.Fatalf("name %q cmd %v", got.theme.name, cmd != nil)
	}
	if !strings.Contains(ansi.Strip(got.renderTranscript()), "invalid theme") {
		t.Fatal("missing invalid theme")
	}

	got.input.SetValue("/theme sky")
	updated, cmd = got.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if cmd == nil || got.theme.name != "sky" || got.theme.accentHex != "#7DD3FC" || director.savedTheme != "" {
		t.Fatalf("name %q accent %q saved %q", got.theme.name, got.theme.accentHex, director.savedTheme)
	}
	plain := ansi.Strip(got.renderTranscript())
	if !strings.Contains(plain, "theme sky") || !strings.Contains(plain, "disk full") {
		t.Fatalf("transcript %q", plain)
	}

	director.saveThemeErr = nil
	got.input.SetValue("/theme")
	updated, cmd = got.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if cmd != nil || got.mode != modeThemes {
		t.Fatalf("mode %d cmd %v", got.mode, cmd != nil)
	}
	view := ansi.Strip(got.View().Content)
	if !strings.Contains(view, "rose") || !strings.Contains(view, "choose a theme") {
		t.Fatalf("picker %q", view)
	}

	updated, _ = got.Update(press(tea.KeyUp, 0))
	updated, cmd = updated.Update(press(tea.KeyEnter, 0))
	got = updated.(*model)
	if cmd == nil || got.mode != modeChat || got.theme.name != "rose" || got.theme.accentHex != "#FB7185" {
		t.Fatalf("name %q accent %q mode %d", got.theme.name, got.theme.accentHex, got.mode)
	}
	if director.savedTheme != "rose" {
		t.Fatalf("saved %q", director.savedTheme)
	}

	updated, _ = got.Update(tea.BackgroundColorMsg{Color: color.RGBA{R: 255, G: 255, B: 255, A: 255}})
	got = updated.(*model)
	if got.theme.name != "rose" || got.theme.dark || got.theme.accentHex != "#BE123C" {
		t.Fatalf("light name %q dark %v accent %q", got.theme.name, got.theme.dark, got.theme.accentHex)
	}
}
