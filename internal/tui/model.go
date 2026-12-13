package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"github.com/kevinjom/co/internal/agent"
	"github.com/kevinjom/co/internal/command"
	"github.com/kevinjom/co/internal/tools"
)

const paintGap = time.Second / 30

// maxImages caps the pictures in one message.
const maxImages = 4

type blockKind int

const (
	blockUser blockKind = iota
	blockTool
	blockAssistant
	blockError
	blockNote
	blockReasoning
	blockSummary
	blockImage
)

type block struct {
	kind   blockKind
	text   string
	tool   string
	detail string
	result string
	toolID string
	failed bool
	done   bool
}

type eventMsg struct {
	tabID int
	id    int
	event agent.Event
}

type paintMsg struct{}

// imageAttachedMsg carries the picture read from the clipboard.
// tabID and gen name the composer the paste started in. The name is dropped
// when that composer has since been cleared or replaced.
type imageAttachedMsg struct {
	tabID int
	gen   int
	mime  string
	data  []byte
	ref   string
	err   error
}

type compactDoneMsg struct {
	tabID   int
	id      int
	summary string
	err     error
	elapsed time.Duration
}

type turnDoneMsg struct {
	tabID   int
	id      int
	answer  string
	err     error
	elapsed time.Duration
}

type openedMsg struct {
	session *agent.Session
	err     error
}

type titleMsg struct {
	tabID int
	title string
}

type inputMode int

const (
	modeChat inputMode = iota
	modeModels
	modeProviders
	modeConnect
	modeSessions
	modeThemes
	modeSkills
	modeReasoning
)

// model is the interactive session. The program takes the whole terminal.
// The transcript scrolls inside that frame, a line at a time, and stays
// pinned to the bottom until the user scrolls up.
type model struct {
	tabs    []tab
	focus   int
	nextTab int

	director  Director
	ctx       context.Context
	modelName string
	cwd       string
	mode      inputMode
	startup   bool
	// startupQueries is a multi-query --with-file. The first line starts a
	// turn and the rest are placed on the queue. Empty on a normal launch.
	startupQueries []string
	pending        bool

	filter        string
	cursor        int
	modelIDs      []string
	providerIDs   []string
	modelsLoaded  bool
	pickerErr     string
	connectID     string
	secret        string
	completeIndex int

	// @ mention picker. fileDismiss hides one token until that token changes.
	files        []string
	filesLoading bool
	filesReady   bool
	filesErr     string
	fileCursor   int
	fileQuery    string
	rankKey      string
	ranked       bool
	fileHits     []fileHit
	fileDismiss  string

	theme    theme
	input    textarea.Model
	viewport viewport.Model
	spin     spinner.Model
	md       markdownCache

	width  int
	height int

	// sel is a drag selection. Cell-motion mouse mode keeps wheel scrolling,
	// and it also takes the drag away from the terminal, so the program
	// copies the selected cells itself.
	sel    textSelection
	copied bool

	dirty        bool
	paintWaiting bool
	lastPaint    time.Time

	quitting      bool
	explainResume bool
	exitErr       error
}

func newModel(ctx context.Context, session *agent.Session, modelName, cwd, themeName string) *model {
	if ctx == nil {
		ctx = context.Background()
	}
	th, err := newTheme(themeName, true)
	if err != nil {
		panic(err)
	}
	item := newTab(1, session)
	item.model = modelName
	m := &model{
		tabs:      []tab{item},
		nextTab:   2,
		ctx:       ctx,
		modelName: modelName,
		cwd:       cwd,
		theme:     th,
		input:     newInput(th),
		viewport:  viewport.New(),
		spin:      spinner.New(spinner.WithSpinner(spinner.Dot)),
		width:     80,
		height:    24,
	}
	m.viewport.SoftWrap = true
	// Wheel events are handled on the model so each tick moves one line,
	// matching a terminal scrollback rather than the viewport's 3-line step.
	m.viewport.MouseWheelEnabled = false
	m.spin.Style = lipgloss.NewStyle().Foreground(th.accentColor)
	m.layout()
	m.paint()
	if len(m.tab().blocks) > 0 {
		m.viewport.GotoBottom()
	}
	return m
}

func historyBlocks(session *agent.Session) []block {
	if session == nil {
		return nil
	}
	var blocks []block
	for _, msg := range session.Messages() {
		switch msg.Role {
		case "user":
			blocks = append(blocks, block{kind: blockUser, text: msg.Content.Text()})
		case "assistant":
			if strings.TrimSpace(msg.Content.Text()) != "" {
				blocks = append(blocks, block{kind: blockAssistant, text: msg.Content.Text()})
			}
			for _, call := range msg.ToolCalls {
				blocks = append(blocks, block{
					kind:   blockTool,
					tool:   call.Function.Name,
					detail: tools.Detail(call.Function.Name, map[string]any(call.Function.Arguments)),
					toolID: call.ID,
				})
			}
		case agent.SummaryRole:
			blocks = append(blocks, block{kind: blockSummary, text: msg.Content.Text()})
		case "tool":
			if msg.ToolCallID == "" {
				continue
			}
			for i := range blocks {
				if blocks[i].kind == blockTool && !blocks[i].done && blocks[i].toolID == msg.ToolCallID {
					blocks[i].done = true
					blocks[i].result = msg.Content.Text()
					break
				}
			}
		}
	}
	return blocks
}

func newInput(th theme) textarea.Model {
	ta := textarea.New()
	ta.Prompt = ""
	ta.Placeholder = chatPlaceholder
	ta.ShowLineNumbers = false
	ta.CharLimit = 64 * 1024
	ta.MaxHeight = 6
	ta.MinHeight = 2
	ta.DynamicHeight = true
	km := textarea.DefaultKeyMap()
	km.InsertNewline = key.NewBinding(key.WithKeys("ctrl+j", "alt+enter", "shift+enter"))
	ta.KeyMap = km
	styleInput(&ta, th)
	ta.SetHeight(2)
	return ta
}

func (m *model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestBackgroundColor, m.loadFiles()}
	if m.mode == modeModels {
		cmds = append(cmds, m.fetchModels())
	} else {
		cmds = append(cmds, m.input.Focus())
	}
	if cmd := m.startStartup(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	for i := range m.tabs {
		if cmd := m.watchTitle(&m.tabs[i]); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

// startStartup runs the first --with-file query and shows the rest on the queue.
// One query, or no session, leaves the launch alone.
func (m *model) startStartup() tea.Cmd {
	if len(m.startupQueries) < 2 || m.session() == nil || m.mode != modeChat {
		return nil
	}
	lines := append([]string{}, m.startupQueries...)
	m.startupQueries = nil
	item := m.tab()
	for _, line := range lines[1:] {
		item.queue.Enqueue(line)
	}
	return m.startTurn(item, []string{lines[0]})
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.FocusMsg:
		// A terminal search can scroll an older buffer into view and leave
		// the frame painted over it. Focusing again redraws from the origin.
		return m, func() tea.Msg { return tea.ClearScreen() }

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.layout()
		m.paint()
		return m, nil

	case tea.BackgroundColorMsg:
		if msg.IsDark() == m.theme.dark {
			return m, nil
		}
		if err := m.applyTheme(m.theme.name, msg.IsDark()); err != nil {
			return m, nil
		}
		m.layout()
		m.paint()
		return m, nil

	case tea.KeyPressMsg:
		return m.onKey(msg)

	case tea.MouseWheelMsg:
		return m.onWheel(msg)

	case tea.MouseClickMsg:
		return m.onClick(tea.Mouse(msg))

	case tea.MouseMotionMsg:
		return m.onDrag(tea.Mouse(msg))

	case tea.MouseReleaseMsg:
		return m.onRelease(tea.Mouse(msg))

	case tea.PasteMsg:
		return m.onPaste(msg.Content)

	case modelsLoadedMsg:
		return m.onModels(msg)

	case filesLoadedMsg:
		return m.onFiles(msg)

	case selectDoneMsg:
		return m.onSelected(msg)

	case connectDoneMsg:
		return m.onConnected(msg)

	case openedMsg:
		return m.onOpened(msg)

	case titleMsg:
		return m, m.onTitle(msg)

	case spinner.TickMsg:
		if !m.anyBusy() {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case eventMsg:
		return m, m.onEvents(msg)

	case pipeMsg:
		return m, m.onPipe(msg)

	case paintMsg:
		m.paintWaiting = false
		if m.dirty {
			m.paint()
		}
		return m, nil

	case imageAttachedMsg:
		return m.onImage(msg)

	case turnDoneMsg:
		return m.finishTurn(msg)

	case compactDoneMsg:
		return m.finishCompact(msg)
	}

	if m.mode != modeChat {
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.layout()
	return m, cmd
}

func (m *model) onKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Cmd+C has no terminal selection to copy while mouse reporting is on.
	// A drag already copied; ctrl+c copies again and leaves the session up.
	if msg.String() == "ctrl+c" {
		if text, ok := m.selectionText(); ok {
			m.clearSelection()
			return m, copyClipboard(text)
		}
	}
	m.clearSelection()
	if m.pending {
		if msg.String() == "ctrl+c" {
			return m.quit()
		}
		return m, nil
	}
	switch m.mode {
	case modeModels, modeProviders, modeSessions, modeThemes, modeSkills, modeReasoning:
		return m.onPickerKey(msg)
	case modeConnect:
		return m.onConnectKey(msg)
	case modeChat:
		return m.onChatKey(msg)
	default:
		panic(fmt.Sprintf("unhandled input mode %d", m.mode))
	}
}

func (m *model) onChatKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		// A draft in the box is cleared first. The turn stops only when the box is empty.
		if m.tab().busy && strings.TrimSpace(m.input.Value()) != "" {
			m.clearComposer()
			m.stopComplete()
			m.layout()
			return m, nil
		}
		if m.tab().busy {
			m.tab().queue.Clear()
			m.startupQueries = nil
			m.stopTurn(m.tab())
			m.layout()
			return m, nil
		}
		return m.quit()
	case "ctrl+d":
		if m.tab().busy || strings.TrimSpace(m.input.Value()) != "" {
			return m, nil
		}
		return m.quit()
	case "esc":
		if m.dismissFiles() {
			return m, nil
		}
		if m.tab().ask != nil {
			return m, nil
		}
		if m.session() == nil {
			m.clearComposer()
			m.stopComplete()
			return m, m.returnToModels()
		}
		m.recallQueue()
		return m, nil
	case "pgup":
		m.viewport.PageUp()
		return m, nil
	case "pgdown":
		m.viewport.PageDown()
		return m, nil
	case "up":
		if m.moveFile(-1) {
			return m, nil
		}
		if m.moveCommand(-1) {
			return m, nil
		}
		if m.moveAsk(-1) {
			return m, nil
		}
	case "down":
		if m.moveFile(1) {
			return m, nil
		}
		if m.moveCommand(1) {
			return m, nil
		}
		if m.moveAsk(1) {
			return m, nil
		}
	case "enter", "ctrl+m":
		if m.insertFile() {
			return m, nil
		}
		if m.insertSkill() {
			return m, nil
		}
		if m.submitAsk() {
			return m, nil
		}
		m.acceptCommand()
		return m, m.submit()
	case "space":
		if m.toggleAsk() {
			return m, nil
		}
	case "tab":
		if m.insertFile() {
			return m, nil
		}
		if m.insertSkill() {
			return m, nil
		}
		return m.completeCommand()
	}

	// The composer binds ctrl+v to a text paste. The picture replaces it, so a
	// terminal's own bracketed paste keeps the key for pasting text.
	if msg.String() == "ctrl+v" {
		return m.pasteImage()
	}

	m.stopComplete()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.layout()
	return m, tea.Batch(cmd, m.trackFiles())
}

// pasteImage reads a picture from the clipboard and writes it to the session
// folder under ~/.co, never to the project directory.
func (m *model) pasteImage() (tea.Model, tea.Cmd) {
	if m.tab().busy {
		m.addBlock(block{kind: blockNote, text: "wait for the turn to finish"})
		return m, nil
	}
	if m.director == nil {
		m.addBlock(block{kind: blockError, text: "images are unavailable"})
		return m, nil
	}
	dir := m.director.ImageDir(m.session())
	if dir == "" {
		m.addBlock(block{kind: blockNote, text: "images need session history, which is off"})
		return m, nil
	}
	item := m.tab()
	if item.pendingPaste+len(imageRefsIn(dir, m.cwd, m.input.Value())) >= maxImages {
		m.addBlock(block{kind: blockNote, text: "at most " + strconv.Itoa(maxImages) + " images per message"})
		return m, nil
	}
	item.pendingPaste++
	tabID := item.id
	gen := item.draftGen
	return m, func() tea.Msg {
		msg := imageAttachedMsg{tabID: tabID, gen: gen}
		mime, data, err := clipboardImage()
		if err != nil {
			msg.err = err
			return msg
		}
		ref, err := saveImage(dir, data)
		if err != nil {
			msg.err = err
			return msg
		}
		msg.mime = mime
		msg.data = data
		msg.ref = ref
		return msg
	}
}

// clearComposer discards the focused session's draft.
// A picture still being read is dropped instead of landing in the next draft.
func (m *model) clearComposer() {
	item := m.tab()
	item.draftGen++
	item.sendAfterPaste = false
	item.draft = ""
	m.input.Reset()
}

// onImage drops the saved picture name into the composer that asked for it.
func (m *model) onImage(msg imageAttachedMsg) (tea.Model, tea.Cmd) {
	item := m.tabByID(msg.tabID)
	if item == nil {
		return m, nil
	}
	if item.pendingPaste > 0 {
		item.pendingPaste--
	}
	if msg.err != nil {
		item.blocks = append(item.blocks, block{kind: blockNote, text: msg.err.Error()})
		if item.id == m.tab().id {
			m.layout()
		}
		return m, m.finishPaste(item)
	}
	if msg.gen != item.draftGen {
		return m, m.finishPaste(item)
	}
	if item.id == m.tab().id {
		value := insertImageRef(m.input.Value(), msg.ref)
		setCaret(&m.input, value, caretAfterRef(value, msg.ref))
		m.layout()
		m.paint()
	} else {
		item.draft = insertImageRef(item.draft, msg.ref)
	}
	return m, m.finishPaste(item)
}

// finishPaste sends a turn that was waiting on the clipboard.
func (m *model) finishPaste(item *tab) tea.Cmd {
	if item == nil || !item.sendAfterPaste || item.pendingPaste > 0 {
		return nil
	}
	item.sendAfterPaste = false
	if item.id != m.tab().id {
		return m.sendDraft(item)
	}
	return m.submit()
}

func (m *model) moveCommand(delta int) bool {
	done := m.completion(m.input.Value())
	if done.Value == "" {
		return false
	}
	next := done.Index + delta
	if next < 0 || next >= len(done.Matches) {
		return true
	}
	m.completeIndex = next
	m.layout()
	return true
}

func (m *model) completeCommand() (tea.Model, tea.Cmd) {
	if !m.acceptCommand() {
		return m, nil
	}
	m.layout()
	return m, nil
}

func (m *model) insertSkillArmed() bool {
	if m.mode != modeChat {
		return false
	}
	return m.skillCompletion() != ""
}

// insertSkill writes /name and a trailing space, the same way @ inserts a path.
// The line stays in the box so the user can type the rest of the turn.
func (m *model) insertSkill() bool {
	name := m.skillCompletion()
	if name == "" {
		return false
	}
	next := name + " "
	setCaret(&m.input, next, len([]rune(next)))
	m.completeIndex = 0
	m.layout()
	return true
}

func (m *model) skillCompletion() string {
	value := m.input.Value()
	atEnd := m.input.Line() == 0 && !strings.Contains(value, "\n") && m.input.Column() == len([]rune(value))
	if !atEnd {
		return ""
	}
	done := m.completion(value)
	if done.Value == "" || !done.IsSkill(done.Value) {
		return ""
	}
	return done.Value
}

func (m *model) acceptCommand() bool {
	value := m.input.Value()
	atEnd := m.input.Line() == 0 && !strings.Contains(value, "\n") && m.input.Column() == len([]rune(value))
	if !atEnd {
		return false
	}
	done := m.completion(value)
	if done.Value == "" {
		return false
	}
	m.input.SetValue(done.Value)
	m.completeIndex = 0
	return true
}

func (m *model) stopComplete() {
	m.completeIndex = 0
}

func (m *model) skillNames() []string {
	if m.director == nil {
		return []string{}
	}
	list := m.director.Skills()
	names := make([]string, 0, len(list))
	for _, sk := range list {
		names = append(names, sk.Name)
	}
	return names
}

func (m *model) completion(stem string) command.Completion {
	return command.Complete(stem, m.completeIndex, m.skillNames())
}

func (m *model) commandOverlay() string {
	if m.mode != modeChat {
		return ""
	}
	done := m.completion(m.input.Value())
	if done.Value == "" {
		return ""
	}
	return strings.Join(m.commandLines(done), "\n")
}

func (m *model) commandLines(done command.Completion) []string {
	width := m.usableWidth()
	start, view := pickerWindowSlice(done.Matches, done.Index)
	end := start + len(view)
	lines := []string{}
	flat := 0
	for _, group := range done.Groups {
		shown := false
		for _, name := range group.Matches {
			if flat >= start && flat < end {
				if !shown {
					lines = append(lines, m.theme.dim.Render(ansi.Truncate(group.Heading, width, "…")))
					shown = true
				}
				prefix := "  "
				style := m.theme.dim
				if flat == done.Index {
					prefix = "> "
					style = m.theme.accent
				}
				lines = append(lines, style.Render(ansi.Truncate(prefix+name, width, "…")))
			}
			flat++
		}
	}
	return lines
}

func (m *model) submit() tea.Cmd {
	m.stopComplete()
	text := strings.TrimSpace(m.input.Value())
	if text == "" {
		return nil
	}
	parsed := command.Parse(text, m.skillNames())
	switch parsed.Kind {
	case command.KindQuit:
		m.explainResume = true
		_, cmd := m.quit()
		return cmd
	case command.KindModels:
		m.clearComposer()
		if parsed.Arg == "" {
			return m.openPicker()
		}
		return m.selectModel(parsed.Arg, false)
	case command.KindConnect:
		m.clearComposer()
		if parsed.Arg == "" {
			return m.openProviders()
		}
		return m.beginConnect(parsed.Arg)
	case command.KindNew:
		m.clearComposer()
		return m.openSession()
	case command.KindSessions:
		m.clearComposer()
		return m.openSessions()
	case command.KindTheme:
		m.clearComposer()
		if parsed.Arg == "" {
			return m.openThemes()
		}
		return m.useTheme(parsed.Arg)
	case command.KindSkill:
		m.clearComposer()
		if parsed.Arg == "" {
			return m.openSkills()
		}
		return m.insertSkillName(parsed.Arg)
	case command.KindStats:
		m.clearComposer()
		if m.session() == nil {
			m.addBlock(block{kind: blockError, text: "select a model with /models"})
			return nil
		}
		m.addBlock(block{kind: blockNote, text: m.session().Stats().Text()})
		return nil
	case command.KindCompact:
		m.clearComposer()
		if m.session() == nil {
			m.addBlock(block{kind: blockError, text: "select a model with /models"})
			return nil
		}
		if m.tab().busy {
			m.addBlock(block{kind: blockError, text: "wait for the turn to finish"})
			return nil
		}
		return m.startCompact(m.tab(), parsed.Arg)
	case command.KindReasoningEffort:
		m.clearComposer()
		if m.session() == nil {
			m.addBlock(block{kind: blockError, text: "select a model with /models"})
			return nil
		}
		if parsed.Arg == "" {
			return m.openReasoning()
		}
		return m.useReasoning(parsed.Arg)
	case command.KindError:
		m.clearComposer()
		m.addBlock(block{kind: blockError, text: parsed.Err.Error()})
		return nil
	case command.KindChat:
	default:
		panic(fmt.Sprintf("unhandled command kind %d", parsed.Kind))
	}

	if m.session() == nil {
		m.clearComposer()
		m.addBlock(block{kind: blockError, text: "select a model with /models"})
		return nil
	}

	if m.tab().pendingPaste > 0 {
		m.tab().sendAfterPaste = true
		return nil
	}

	if m.tab().busy {
		m.tab().queue.Enqueue(text)
		m.clearComposer()
		m.layout()
		return nil
	}

	m.clearComposer()
	return m.startTurn(m.tab(), []string{text})
}

// sendDraft starts the chat line stored on a session that is not on screen.
func (m *model) sendDraft(item *tab) tea.Cmd {
	if item == nil {
		return nil
	}
	text := strings.TrimSpace(item.draft)
	item.draft = ""
	item.draftGen++
	if text == "" || item.session == nil {
		return nil
	}
	if item.busy {
		item.queue.Enqueue(text)
		return nil
	}
	return m.startTurn(item, []string{text})
}

// startTurn runs one turn. A picture reference in the line becomes an image
// part on that message, the same as an @ mention of a picture file.
func (m *model) startTurn(item *tab, lines []string) tea.Cmd {
	if item == nil || item.session == nil || len(lines) == 0 {
		return nil
	}
	spinning := m.anyBusy()
	item.busy = true
	item.state = statusWorking
	item.activity = "thinking"
	item.answered = false
	item.answerOpen = false
	item.reasoningOpen = false
	session := item.session
	dir := ""
	if m.director != nil {
		dir = m.director.ImageDir(session)
	}
	root := m.cwd
	for _, line := range lines {
		item.blocks = append(item.blocks, block{kind: blockUser, text: line})
	}
	for _, ref := range imageRefsIn(dir, root, strings.Join(lines, "\n")) {
		item.blocks = append(item.blocks, block{kind: blockImage, text: imageRefLabel(ref)})
	}
	if item.id == m.tab().id {
		m.layout()
		m.paint()
	}

	item.turnID++
	turn := item.turnID
	tabID := item.id
	ctx, cancel := context.WithCancel(m.ctx)
	item.cancel = cancel

	sent := append([]string{}, lines...)
	pipe := newTurnPipe()
	item.pipe = pipe
	session.SetAsker(m.asker(item, turn, pipe))
	go func() {
		started := time.Now()
		images := loadImages(dir, root, sent)
		answer, err := session.ReplyContent(ctx, sent, images, func(ev agent.Event) {
			pipe.push(eventMsg{tabID: tabID, id: turn, event: ev})
		})
		pipe.push(turnDoneMsg{
			tabID:   tabID,
			id:      turn,
			answer:  answer,
			err:     err,
			elapsed: time.Since(started),
		})
	}()
	if spinning {
		return waitPipe(pipe)
	}
	return tea.Batch(waitPipe(pipe), m.spin.Tick)
}

// startCompact summarizes the session for prompt, which waits in the queue.
// The earlier turns stay put.
func (m *model) startCompact(item *tab, prompt string) tea.Cmd {
	if item == nil || item.session == nil {
		return nil
	}
	spinning := m.anyBusy()
	item.busy = true
	item.state = statusWorking
	item.activity = "compacting"
	item.queue.Enqueue(prompt)
	item.compactPrompt = prompt
	if item.id == m.tab().id {
		m.layout()
		m.paint()
	}

	item.turnID++
	turn := item.turnID
	tabID := item.id
	ctx, cancel := context.WithCancel(m.ctx)
	item.cancel = cancel
	pipe := newTurnPipe()
	item.pipe = pipe
	session := item.session
	go func() {
		started := time.Now()
		summary, err := session.Compact(ctx, prompt)
		pipe.push(compactDoneMsg{
			tabID:   tabID,
			id:      turn,
			summary: summary,
			err:     err,
			elapsed: time.Since(started),
		})
	}()
	if spinning {
		return waitPipe(pipe)
	}
	return tea.Batch(waitPipe(pipe), m.spin.Tick)
}

// drainQueue starts the next queued line as its own turn.
func (m *model) drainQueue(item *tab) tea.Cmd {
	if item == nil || item.busy || item.session == nil {
		return nil
	}
	line, ok := item.queue.Dequeue()
	if !ok {
		return nil
	}
	return m.startTurn(item, []string{line})
}

// recallQueue pulls the newest unsent line back into the box.
func (m *model) recallQueue() {
	item := m.tab()
	if strings.TrimSpace(m.input.Value()) != "" {
		return
	}
	last, ok := item.queue.Recall()
	if !ok {
		return
	}
	m.input.SetValue(last)
	m.layout()
}

func (m *model) openSession() tea.Cmd {
	if m.director == nil || !m.director.Ready() || m.session() == nil {
		m.addBlock(block{kind: blockError, text: "select a model with /models"})
		return nil
	}
	director := m.director
	ctx := m.ctx
	from := m.session()
	return func() tea.Msg {
		session, err := director.Open(ctx, from)
		return openedMsg{session: session, err: err}
	}
}

func (m *model) openSessions() tea.Cmd {
	if m.sessionCount() == 0 {
		m.addBlock(block{kind: blockError, text: "select a model with /models"})
		return nil
	}
	m.mode = modeSessions
	m.filter = ""
	m.cursor = m.focusedChoice()
	m.pickerErr = ""
	m.layout()
	m.paint()
	return nil
}

func (m *model) onOpened(msg openedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.addBlock(block{kind: blockError, text: msg.err.Error()})
		return m, m.input.Focus()
	}
	m.adoptSession(msg.session)
	m.rememberModel()
	return m, tea.Batch(m.input.Focus(), m.watchTitle(m.tab()))
}

func (m *model) onTitle(msg titleMsg) tea.Cmd {
	item := m.tabByID(msg.tabID)
	if item == nil || item.titleCh == nil {
		return nil
	}
	if msg.title != "" && msg.title != item.title {
		item.title = msg.title
	}
	return waitTitle(item.id, item.titleCh)
}

func (m *model) finishTurn(msg turnDoneMsg) (tea.Model, tea.Cmd) {
	item := m.tabByID(msg.tabID)
	if item == nil {
		return m, nil
	}
	if msg.id != item.turnID {
		return m, m.listen(item)
	}
	m.stopTurn(item)
	if m.ctx.Err() != nil {
		m.exitErr = m.ctx.Err()
		m.quitting = true
		return m, tea.Quit
	}

	item.busy = false
	item.activity = ""
	m.restoreHeld(item)
	item.answerOpen = false
	showedReasoning := item.reasoningOpen
	item.reasoningOpen = false
	switch {
	case msg.err == nil:
		item.state = statusDone
		if !item.answered && !showedReasoning && strings.TrimSpace(msg.answer) != "" {
			item.blocks = append(item.blocks, block{kind: blockAssistant, text: msg.answer})
		}
	case errors.Is(msg.err, context.Canceled), errors.Is(msg.err, context.DeadlineExceeded):
		item.state = statusInterrupted
		item.blocks = append(item.blocks, block{kind: blockNote, text: "interrupted"})
	default:
		item.state = statusError
		item.blocks = append(item.blocks, block{kind: blockError, text: msg.err.Error()})
	}
	if msg.elapsed > 0 {
		item.blocks = append(item.blocks, block{kind: blockNote, text: cookedFor(msg.elapsed)})
	}
	item.answered = false
	cmd := m.drainQueue(item)
	if item.id == m.tab().id {
		m.layout()
		m.paint()
	}
	if cmd != nil {
		return m, cmd
	}
	if item.id != m.tab().id {
		return m, nil
	}
	return m, m.input.Focus()
}

func (m *model) finishCompact(msg compactDoneMsg) (tea.Model, tea.Cmd) {
	item := m.tabByID(msg.tabID)
	if item == nil {
		return m, nil
	}
	if msg.id != item.turnID {
		return m, m.listen(item)
	}
	m.stopTurn(item)
	prompt := item.compactPrompt
	item.compactPrompt = ""
	if m.ctx.Err() != nil {
		m.exitErr = m.ctx.Err()
		m.quitting = true
		return m, tea.Quit
	}

	item.busy = false
	item.activity = ""
	switch {
	case msg.err == nil:
		item.state = statusDone
		item.blocks = append(item.blocks, block{kind: blockSummary, text: msg.summary})
		if msg.elapsed > 0 {
			item.blocks = append(item.blocks, block{kind: blockNote, text: cookedFor(msg.elapsed)})
		}
	case errors.Is(msg.err, context.Canceled), errors.Is(msg.err, context.DeadlineExceeded):
		item.state = statusInterrupted
		item.blocks = append(item.blocks, block{kind: blockNote, text: "interrupted"})
	default:
		item.state = statusError
		item.blocks = append(item.blocks, block{kind: blockError, text: msg.err.Error()})
		if front, ok := item.queue.Front(); ok && prompt != "" && front == prompt {
			item.queue.Dequeue()
			m.restoreCompactCommand(item, prompt)
		}
	}
	cmd := m.drainQueue(item)
	if item.id == m.tab().id {
		m.layout()
		m.paint()
	}
	if cmd != nil {
		return m, cmd
	}
	if item.id != m.tab().id {
		return m, nil
	}
	return m, m.input.Focus()
}

// restoreCompactCommand puts the failed command back in this session's box
// when that box is empty.
func (m *model) restoreCompactCommand(item *tab, prompt string) {
	command := "/compact-then " + prompt
	if item.id == m.tab().id {
		if strings.TrimSpace(m.input.Value()) != "" {
			return
		}
		m.input.SetValue(command)
		return
	}
	if strings.TrimSpace(item.draft) != "" {
		return
	}
	item.draft = command
}

func (m *model) onEvents(msg eventMsg) tea.Cmd {
	item := m.tabByID(msg.tabID)
	if item == nil {
		return nil
	}
	m.applyEvent(item, msg)
	return m.listen(item)
}

func (m *model) onPipe(msg pipeMsg) tea.Cmd {
	item := m.tabByPipe(msg.pipe)
	if item == nil {
		return nil
	}
	for _, next := range msg.pipe.drain() {
		switch next := next.(type) {
		case eventMsg:
			m.applyEvent(item, next)
		case askMsg:
			m.openAsk(item, next)
		case turnDoneMsg:
			_, cmd := m.finishTurn(next)
			return cmd
		case compactDoneMsg:
			_, cmd := m.finishCompact(next)
			return cmd
		default:
			panic(fmt.Sprintf("unhandled turn message %T", next))
		}
	}
	return m.listen(item)
}

func (m *model) tabByPipe(pipe *turnPipe) *tab {
	if pipe == nil {
		return nil
	}
	for i := range m.tabs {
		if m.tabs[i].pipe == pipe {
			return &m.tabs[i]
		}
	}
	return nil
}

// listen waits for the next event on a turn that is still running.
// A background turn stays subscribed, so its stream is applied without focus.
func (m *model) listen(item *tab) tea.Cmd {
	if item == nil || !item.busy || item.pipe == nil {
		return nil
	}
	if item.id == m.tab().id {
		return tea.Batch(m.schedulePaint(), waitPipe(item.pipe))
	}
	return waitPipe(item.pipe)
}

func (m *model) applyEvent(item *tab, msg eventMsg) {
	if msg.id != item.turnID {
		return
	}
	switch ev := msg.event.(type) {
	case agent.ReasoningDelta:
		m.appendReasoning(item, ev.Text)
	case agent.AnswerDelta:
		m.appendAnswer(item, ev.Text)
	case agent.ToolStart:
		item.answerOpen = false
		item.reasoningOpen = false
		activity := strings.TrimSpace(toolLabel(ev.Name) + " " + ev.Detail)
		if ev.Name == "ask_user" {
			activity = toolLabel(ev.Name)
		}
		item.activity = activity
		item.blocks = append(item.blocks, block{
			kind:   blockTool,
			tool:   ev.Name,
			detail: ev.Detail,
			toolID: ev.ID,
		})
	case agent.ToolDone:
		m.markTool(item, ev)
	default:
		panic(fmt.Sprintf("unhandled agent event %T", msg.event))
	}
	if item.id == m.tab().id {
		m.dirty = true
	}
}

func (m *model) appendAnswer(item *tab, text string) {
	item.activity = "answering"
	item.answered = true
	item.reasoningOpen = false
	last := len(item.blocks) - 1
	if item.answerOpen && last >= 0 && item.blocks[last].kind == blockAssistant {
		item.blocks[last].text += text
		return
	}
	item.answerOpen = true
	item.blocks = append(item.blocks, block{kind: blockAssistant, text: text})
}

func (m *model) appendReasoning(item *tab, text string) {
	item.activity = "thinking"
	last := len(item.blocks) - 1
	if item.reasoningOpen && last >= 0 && item.blocks[last].kind == blockReasoning {
		item.blocks[last].text += text
		return
	}
	item.reasoningOpen = true
	item.blocks = append(item.blocks, block{kind: blockReasoning, text: text})
}

func (m *model) markTool(item *tab, ev agent.ToolDone) {
	for i := range item.blocks {
		if item.blocks[i].kind == blockTool && item.blocks[i].toolID == ev.ID {
			item.blocks[i].done = true
			item.blocks[i].failed = ev.Err != nil
			item.blocks[i].result = ev.Output
			return
		}
	}
}

func (m *model) schedulePaint() tea.Cmd {
	if !m.dirty {
		return nil
	}
	if m.lastPaint.IsZero() || time.Since(m.lastPaint) >= paintGap {
		m.paint()
		return nil
	}
	if m.paintWaiting {
		return nil
	}
	m.paintWaiting = true
	wait := paintGap - time.Since(m.lastPaint)
	return tea.Tick(wait, func(time.Time) tea.Msg { return paintMsg{} })
}

func (m *model) quit() (tea.Model, tea.Cmd) {
	for i := range m.tabs {
		m.stopTurn(&m.tabs[i])
	}
	m.quitting = true
	return m, tea.Quit
}

func (m *model) addBlock(b block) {
	item := m.tab()
	item.blocks = append(item.blocks, b)
	m.paint()
}

func (m *model) onWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	m.clearSelection()
	switch m.mode {
	case modeModels, modeProviders, modeSessions, modeThemes, modeSkills, modeReasoning:
		m.wheelPicker(msg.Button)
		return m, nil
	case modeConnect:
		return m, nil
	case modeChat:
		return m.wheelChat(msg)
	default:
		panic(fmt.Sprintf("unhandled input mode %d", m.mode))
	}
}

func (m *model) wheelPicker(button tea.MouseButton) {
	switch wheelLines(button) {
	case -1:
		if m.cursor > 0 {
			m.cursor--
		}
	case 1:
		if m.cursor+1 < m.choiceCount() {
			m.cursor++
		}
	}
}

func (m *model) wheelChat(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	lines := wheelLines(msg.Button)
	if lines == 0 {
		return m, nil
	}
	if m.pointerOverInput(msg.Y) {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.layout()
		return m, cmd
	}
	if lines < 0 {
		m.viewport.ScrollUp(-lines)
	} else {
		m.viewport.ScrollDown(lines)
	}
	return m, nil
}

func wheelLines(button tea.MouseButton) int {
	switch button {
	case tea.MouseWheelUp:
		return -1
	case tea.MouseWheelDown:
		return 1
	default:
		return 0
	}
}

// pointerOverInput reports whether y is on the composer rather than the transcript.
func (m *model) pointerOverInput(y int) bool {
	top := lipgloss.Height(m.headerLine()) + m.viewport.Height() + m.aboveInputHeight()
	return y >= top
}

func (m *model) paint() {
	m.paintFollow(m.viewport.AtBottom())
}

func (m *model) paintFollow(follow bool) {
	// The cells under a selection moved. Drop it rather than highlight
	// whatever landed on those coordinates.
	m.clearSelection()
	m.dirty = false
	m.lastPaint = time.Now()
	col := m.transcriptColumnWidth()
	m.viewport.SetWidth(col)
	m.viewport.SetContent(m.renderTranscript())
	if m.transcriptOverflows() && col > 1 {
		m.viewport.SetWidth(col - 1)
		m.viewport.SetContent(m.renderTranscript())
	}
	if follow {
		m.viewport.GotoBottom()
	}
}

func (m *model) layout() {
	width := m.usableWidth()
	height := m.height
	if height <= 0 {
		height = 24
	}
	inner := width - inputChrome(false, m.theme).GetHorizontalFrameSize()
	if inner < 1 {
		inner = 1
	}
	m.input.SetWidth(inner)
	inputH := lipgloss.Height(m.inputView())
	const chrome = 4 // header, rule, status, help
	vpH := height - chrome - inputH - m.aboveInputHeight()
	if vpH < 1 {
		vpH = 1
	}
	follow := m.viewport.AtBottom()
	m.viewport.SetHeight(vpH)
	m.viewport.SetWidth(m.transcriptWidth())
	if follow {
		m.viewport.GotoBottom()
	}
}

func (m *model) transcriptOverflows() bool {
	return m.viewport.Height() > 0 && m.viewport.TotalLineCount() > m.viewport.Height()
}

func (m *model) transcriptColumnWidth() int {
	width := m.usableWidth()
	if m.showPanel() {
		width -= panelWidth
	}
	if width < 1 {
		return 1
	}
	return width
}

func (m *model) transcriptWidth() int {
	width := m.transcriptColumnWidth()
	if m.transcriptOverflows() && width > 1 {
		return width - 1
	}
	return width
}

func (m *model) usableWidth() int {
	if m.width > 0 {
		return m.width
	}
	return 80
}

func (m *model) viewHeight() int {
	if m.height > 0 {
		return m.height
	}
	return 24
}

func (m *model) contentWidth() int {
	if w := m.viewport.Width(); w > 0 {
		return w
	}
	return m.usableWidth()
}

func (m *model) View() tea.View {
	if m.quitting {
		v := tea.NewView("")
		v.ProgramStatus = &tea.ProgramStatus{State: tea.ProgramStateDone, App: "co"}
		return v
	}

	body := highlightSelection(m.frame(), m.usableWidth(), m.viewHeight(), m.sel)
	v := tea.NewView(body)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.ReportFocus = true
	v.WindowTitle = "co"
	v.ProgramStatus = m.programStatus()
	return v
}

func (m *model) frame() string {
	parts := []string{m.headerLine(), m.transcriptView()}
	if extra := m.overlayView(); extra != "" {
		parts = append(parts, extra)
	}
	if ask := m.askView(); ask != "" {
		parts = append(parts, ask)
	}
	if queue := m.queueView(); queue != "" {
		parts = append(parts, queue)
	}
	parts = append(parts, m.inputView(), m.statusLine(), m.helpLine())
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m *model) programStatus() *tea.ProgramStatus {
	if m.anyBusy() {
		message := "working"
		if m.tab().busy {
			message = m.tab().activity
			if message == "" {
				message = "thinking"
			}
		}
		return &tea.ProgramStatus{
			State:   tea.ProgramStateWorking,
			App:     "co",
			Title:   "co",
			Message: message,
		}
	}
	return &tea.ProgramStatus{
		State:   tea.ProgramStateBlocked,
		Kind:    tea.ProgramStatusKindQuestion,
		App:     "co",
		Title:   "co",
		Message: "waiting for a prompt",
	}
}

// turnPipe is one turn's queue into the UI.
// push does not block, so a session off screen keeps reading the model
// instead of waiting for this loop to draw the focused transcript.
type turnPipe struct {
	mu      sync.Mutex
	pending []tea.Msg
	wake    chan struct{}
}

func newTurnPipe() *turnPipe {
	return &turnPipe{
		pending: []tea.Msg{},
		wake:    make(chan struct{}, 1),
	}
}

type pipeMsg struct {
	pipe *turnPipe
}

func (p *turnPipe) push(msg tea.Msg) {
	p.mu.Lock()
	p.pending = coalesceTurn(p.pending, msg)
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *turnPipe) drain() []tea.Msg {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.pending
	p.pending = []tea.Msg{}
	return out
}

func coalesceTurn(pending []tea.Msg, msg tea.Msg) []tea.Msg {
	next, ok := msg.(eventMsg)
	if !ok || len(pending) == 0 {
		return append(pending, msg)
	}
	last, ok := pending[len(pending)-1].(eventMsg)
	if !ok || last.tabID != next.tabID || last.id != next.id {
		return append(pending, msg)
	}
	switch ev := next.event.(type) {
	case agent.AnswerDelta:
		prev, ok := last.event.(agent.AnswerDelta)
		if !ok {
			return append(pending, msg)
		}
		prev.Text += ev.Text
		last.event = prev
	case agent.ReasoningDelta:
		prev, ok := last.event.(agent.ReasoningDelta)
		if !ok {
			return append(pending, msg)
		}
		prev.Text += ev.Text
		last.event = prev
	default:
		return append(pending, msg)
	}
	pending[len(pending)-1] = last
	return pending
}

func waitPipe(p *turnPipe) tea.Cmd {
	return func() tea.Msg {
		<-p.wake
		return pipeMsg{pipe: p}
	}
}

// Run starts the interactive UI on the alternate screen.
// When no model is selected yet, the model picker is open.
// "/" lists commands, so /connect can run before a model is chosen, and esc quits.
func Run(ctx context.Context, app Director, cwd string, clearScrollback bool, themeName string, startup []string) error {
	modelName := ""
	var session *agent.Session
	if app != nil && app.Ready() {
		session = app.Session()
		modelName = app.Model(session)
	}
	m := newModel(ctx, session, modelName, cwd, themeName)
	m.director = app
	m.startupQueries = startup
	if app == nil || !app.Ready() {
		m.mode = modeModels
		m.startup = true
		m.layout()
	}
	if clearScrollback && term.IsTerminal(os.Stdout.Fd()) {
		forgetScrollback(os.Stdout, os.Getenv("TERM_PROGRAM"))
	}
	final, err := tea.NewProgram(
		m,
		tea.WithContext(ctx),
		tea.WithoutSignalHandler(),
	).Run()
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	ui, ok := final.(*model)
	if ok {
		ui.announceExit()
	}
	if ok && ui.exitErr != nil {
		return ui.exitErr
	}
	return nil
}

// forgetScrollback drops the terminal scrollback before the alternate screen
// is entered. iTerm's Find searches that buffer and, on a hit from before this
// process, scrolls it into view underneath the fullscreen frame.
func forgetScrollback(w io.Writer, termProgram string) {
	_, _ = io.WriteString(w, ansi.EraseEntireDisplay)
	if termProgram == "iTerm.app" {
		_, _ = io.WriteString(w, "\x1b]1337;ClearScrollback\a")
	}
}

func (m *model) announceExit() {
	if !m.explainResume || m.director == nil {
		return
	}
	note := m.director.ExitNote()
	if note == "" {
		return
	}
	fmt.Fprintln(os.Stderr, note)
}
