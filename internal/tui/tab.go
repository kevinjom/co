package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/kevinjom/co/internal/agent"
)

const newSessionTitle = "New session"

type sessionStatus int

const (
	statusNew sessionStatus = iota
	statusWorking
	statusDone
	statusInterrupted
	statusError
)

func statusMark(s sessionStatus) string {
	switch s {
	case statusNew:
		return "○"
	case statusWorking:
		return "•"
	case statusDone:
		return "●"
	case statusInterrupted:
		return "–"
	case statusError:
		return "✕"
	default:
		return " "
	}
}

// imageRefLabel names a pasted picture on screen.
func imageRefLabel(ref string) string {
	return "image " + ref
}

// tab is one open session and the turn the TUI is showing for it.
type tab struct {
	id            int
	session       *agent.Session
	blocks        []block
	busy          bool
	activity      string
	state         sessionStatus
	title         string
	turnID        int
	cancel        context.CancelFunc
	pipe          *turnPipe
	draft         string
	offset        int
	follow        bool
	titleWatch    bool
	titleCh       chan string
	answered      bool
	answerOpen    bool
	reasoningOpen bool
	ask           *pendingAsk
	// held is composer text to restore when a cancelled question's turn ends.
	held *string
	// queue holds this session's unsent chat lines, oldest first.
	// They join the conversation only when the current turn finishes.
	queue steerQueue
	// compactPrompt is the /compact-then prompt at the front of the queue.
	// Empty when this session is not compacting.
	compactPrompt string
	// draftGen advances when this session's composer text is discarded.
	draftGen int
	// pendingPaste counts clipboard reads that have not landed yet.
	pendingPaste int
	// sendAfterPaste sends the composer once those reads finish.
	sendAfterPaste bool
	// model is this session's provider/model-id, shown in the header.
	model string
}

func newTab(id int, session *agent.Session) tab {
	item := tab{
		id:      id,
		session: session,
		blocks:  historyBlocks(session),
		title:   newSessionTitle,
		state:   statusNew,
		follow:  true,
		queue:   steerQueue{},
	}
	if session != nil {
		if title := session.Title(); title != "" {
			item.title = title
		}
		if sessionHasUser(session) {
			item.state = statusDone
		}
	}
	return item
}

func sessionHasUser(session *agent.Session) bool {
	if session == nil {
		return false
	}
	for _, msg := range session.Messages() {
		if msg.Role == "user" {
			return true
		}
	}
	return false
}

func (m *model) tab() *tab {
	return &m.tabs[m.focus]
}

func (m *model) session() *agent.Session {
	if len(m.tabs) == 0 {
		return nil
	}
	return m.tab().session
}

func (m *model) tabByID(id int) *tab {
	for i := range m.tabs {
		if m.tabs[i].id == id {
			return &m.tabs[i]
		}
	}
	return nil
}

func (m *model) anyBusy() bool {
	for i := range m.tabs {
		if m.tabs[i].busy {
			return true
		}
	}
	return false
}

func (m *model) sessionCount() int {
	count := 0
	for i := range m.tabs {
		if m.tabs[i].session != nil {
			count++
		}
	}
	return count
}

func (m *model) stopTurn(item *tab) {
	if item == nil {
		return
	}
	m.dismissAsk(item)
	if item.cancel == nil {
		return
	}
	item.cancel()
	item.cancel = nil
}

func (m *model) switchTo(index int) {
	if index < 0 || index >= len(m.tabs) || index == m.focus {
		return
	}
	current := m.tab()
	current.draft = m.input.Value()
	current.offset = m.viewport.YOffset()
	current.follow = m.viewport.AtBottom()
	m.focus = index
	next := m.tab()
	m.rememberModel()
	m.input.SetValue(next.draft)
	if next.ask != nil {
		m.input.Placeholder = answerPlaceholder
	} else {
		m.input.Placeholder = chatPlaceholder
	}
	m.layout()
	m.paintFollow(next.follow)
	if !next.follow {
		m.viewport.SetYOffset(next.offset)
	}
}

func (m *model) watchTitle(item *tab) tea.Cmd {
	if item == nil || item.session == nil || item.titleWatch {
		return nil
	}
	item.titleWatch = true
	ch := make(chan string, 1)
	item.titleCh = ch
	id := item.id
	item.session.NotifyTitle(func(title string) {
		select {
		case ch <- title:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- title:
			default:
			}
		}
	})
	return waitTitle(id, ch)
}

func waitTitle(id int, ch <-chan string) tea.Cmd {
	return func() tea.Msg {
		title, ok := <-ch
		if !ok {
			return nil
		}
		return titleMsg{tabID: id, title: title}
	}
}

func (m *model) sessionChoices() []int {
	query := strings.ToLower(strings.TrimSpace(m.filter))
	out := []int{}
	for i := range m.tabs {
		if m.tabs[i].session == nil {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(m.tabs[i].title), query) {
			continue
		}
		out = append(out, i)
	}
	return out
}

func (m *model) focusedChoice() int {
	for i, index := range m.sessionChoices() {
		if index == m.focus {
			return i
		}
	}
	return 0
}

// rememberModel copies the focused session's model into the header.
// The director wins when it knows that session. Other sessions are left alone.
func (m *model) rememberModel() {
	item := m.tab()
	name := item.model
	if m.director != nil {
		if got := m.director.Model(item.session); got != "" {
			name = got
		}
	}
	if name == "" {
		return
	}
	item.model = name
	m.modelName = name
}

// shownModel is the model drawn for the session on screen.
func (m *model) shownModel() string {
	if len(m.tabs) > 0 {
		if name := m.tab().model; name != "" {
			return name
		}
	}
	return m.modelName
}

// modelLabel is the model name with the session's reasoning effort beside it.
func (m *model) modelLabel() string {
	name := m.shownModel()
	if m.session() == nil {
		return name
	}
	effort := m.session().ReasoningEffort()
	if name == "" {
		return effort
	}
	return name + "  " + effort
}

func (m *model) adoptSession(session *agent.Session) {
	if m.tab().session == nil {
		prevGen := m.tab().draftGen
		pending := m.tab().pendingPaste
		item := newTab(m.tab().id, session)
		item.blocks = append(m.tab().blocks, item.blocks...)
		item.draftGen = prevGen + 1
		item.pendingPaste = pending
		*m.tab() = item
		m.layout()
		m.paint()
		return
	}
	m.tabs = append(m.tabs, newTab(m.nextTab, session))
	m.nextTab++
	m.switchTo(len(m.tabs) - 1)
}
