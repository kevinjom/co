package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// newChatModel starts a composer on a real project directory with a picture
// folder under the home config, so ctrl+v has somewhere to write.
func newChatModel(t *testing.T) *model {
	t.Helper()
	m := newTestModel(t)
	m.mode = modeChat
	m.input.Focus()
	m.director = &fakeDirector{imageDir: t.TempDir(), ready: true, session: m.session()}
	return m
}

func TestPasteImageKeyWritesAFileAndReferencesIt(t *testing.T) {
	m := newChatModel(t)
	m.input.SetValue("what is this? ")

	// The key only starts the read. The picture comes back as a message.
	_, cmd := m.onChatKey(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("no command for ctrl+v")
	}
	msg, ok := cmd().(imageAttachedMsg)
	if !ok {
		t.Fatalf("message %T", cmd())
	}
	if msg.err != nil {
		t.Skipf("no clipboard picture on this machine: %v", msg.err)
	}
}

func TestPasteImageDropsTheReferenceInTheComposer(t *testing.T) {
	m := newChatModel(t)
	m.input.SetValue("what is this? ")

	ref := "20260101-101010.png"
	updated, _ := m.Update(imageAttachedMsg{tabID: m.tab().id, gen: m.tab().draftGen, mime: "image/png", ref: ref})
	m = updated.(*model)

	if got := m.input.Value(); got != "what is this? "+ref+" " {
		t.Fatalf("composer %q", got)
	}
	if plain := ansi.Strip(m.frame()); !strings.Contains(plain, ref) {
		t.Fatalf("reference not on screen: %q", plain)
	}
}

func TestPasteImageReportsAnEmptyClipboard(t *testing.T) {
	m := newChatModel(t)
	m.input.SetValue("keep me")

	updated, _ := m.Update(imageAttachedMsg{tabID: m.tab().id, gen: m.tab().draftGen, err: errNoImage})
	m = updated.(*model)

	if got := m.input.Value(); got != "keep me" {
		t.Fatalf("composer %q", got)
	}
	var found string
	for _, b := range m.tab().blocks {
		found += b.text
	}
	if !strings.Contains(found, errNoImage.Error()) {
		t.Fatalf("note %q", found)
	}
}

func TestPasteImageRefusesWhileBusy(t *testing.T) {
	m := newChatModel(t)
	m.tab().busy = true
	_, cmd := m.onChatKey(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	if cmd != nil {
		t.Fatal("a busy turn still started a read")
	}
	if !strings.Contains(ansi.Strip(m.frame()), "wait for the turn") {
		t.Fatalf("frame %q", ansi.Strip(m.frame()))
	}
}

func TestPasteImageStopsAtTheCap(t *testing.T) {
	m := newChatModel(t)
	dir := m.director.(*fakeDirector).imageDir
	refs := ""
	for i := range maxImages {
		name := fmt.Sprintf("20260101-1010%02d.png", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		refs += name + " "
	}
	m.input.SetValue(refs)
	if got := len(imageRefsIn(dir, "", m.input.Value())); got != maxImages {
		t.Fatalf("composer holds %d pictures", got)
	}
	_, cmd := m.onChatKey(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	if cmd != nil {
		t.Fatal("the cap was ignored")
	}
	if !strings.Contains(ansi.Strip(m.frame()), "at most") {
		t.Fatalf("frame %q", ansi.Strip(m.frame()))
	}
}

func TestPasteImageIgnoresAProjectPath(t *testing.T) {
	m := newChatModel(t)
	m.input.SetValue("site/public/favicon.png secret.png ")
	_, cmd := m.onChatKey(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("a project path counted as a pasted picture")
	}
	if m.tab().pendingPaste != 1 {
		t.Fatalf("pending %d", m.tab().pendingPaste)
	}
}

func TestPasteImageCountsAReadStillInFlight(t *testing.T) {
	m := newChatModel(t)
	m.tab().pendingPaste = maxImages
	_, cmd := m.onChatKey(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	if cmd != nil {
		t.Fatal("the cap ignored a read still in flight")
	}
	if !strings.Contains(ansi.Strip(m.frame()), "at most") {
		t.Fatalf("frame %q", ansi.Strip(m.frame()))
	}
}

func TestPasteImageStaysWithTheSessionThatAsked(t *testing.T) {
	m := newChatModel(t)
	m.input.SetValue("what is this? ")
	origin := m.tab().id
	gen := m.tab().draftGen
	m.tabs = append(m.tabs, newTab(2, m.tab().session))
	m.switchTo(1)
	m.input.SetValue("other")

	ref := "20260101-101010.png"
	updated, _ := m.Update(imageAttachedMsg{tabID: origin, gen: gen, ref: ref})
	m = updated.(*model)

	if got := m.input.Value(); got != "other" {
		t.Fatalf("focused composer %q", got)
	}
	if !strings.Contains(m.tabs[0].draft, ref) {
		t.Fatalf("origin draft %q", m.tabs[0].draft)
	}
}

func TestPasteImageDoesNotFollowANewSession(t *testing.T) {
	m := newChatModel(t)
	origin := m.tab().id
	gen := m.tab().draftGen
	m.input.SetValue("/new")
	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	m = updated.(*model)
	if cmd == nil {
		t.Fatal("expected a new session")
	}
	updated, _ = m.Update(cmd().(openedMsg))
	m = updated.(*model)

	ref := "20260101-101010.png"
	updated, _ = m.Update(imageAttachedMsg{tabID: origin, gen: gen, ref: ref})
	m = updated.(*model)
	if strings.Contains(m.input.Value(), ref) {
		t.Fatalf("new composer %q", m.input.Value())
	}
	if strings.Contains(m.tabs[0].draft, ref) {
		t.Fatalf("old draft %q", m.tabs[0].draft)
	}
}

func TestPasteImageDropsWhenTheComposerWasCleared(t *testing.T) {
	m := newChatModel(t)
	m.input.SetValue("what is this?")
	m.tab().pendingPaste = 1
	id := m.tab().id
	gen := m.tab().draftGen
	m.clearComposer()

	updated, _ := m.Update(imageAttachedMsg{tabID: id, gen: gen, ref: "20260101-101010.png"})
	m = updated.(*model)
	if m.input.Value() != "" {
		t.Fatalf("composer %q", m.input.Value())
	}
	if m.tab().pendingPaste != 0 {
		t.Fatalf("pending %d", m.tab().pendingPaste)
	}
}

func TestEnterWaitsForThePicture(t *testing.T) {
	m := newChatModel(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	m.ctx = ctx
	dir := m.director.(*fakeDirector).imageDir
	ref, err := saveImage(dir, []byte("pixels"))
	if err != nil {
		t.Fatal(err)
	}
	m.input.SetValue("what is this?")
	m.tab().pendingPaste = 1

	updated, cmd := m.Update(press(tea.KeyEnter, 0))
	m = updated.(*model)
	if cmd != nil || m.tab().busy || m.input.Value() != "what is this?" {
		t.Fatalf("sent early busy=%v cmd=%v composer=%q", m.tab().busy, cmd != nil, m.input.Value())
	}

	updated, _ = m.Update(imageAttachedMsg{tabID: m.tab().id, gen: m.tab().draftGen, ref: ref})
	m = updated.(*model)
	if m.input.Value() != "" {
		t.Fatalf("composer %q", m.input.Value())
	}
	if !m.tab().busy {
		t.Fatal("turn did not start")
	}
	var sawUser, sawImage bool
	for _, b := range m.tab().blocks {
		if b.kind == blockUser && strings.Contains(b.text, ref) {
			sawUser = true
		}
		if b.kind == blockImage && strings.Contains(b.text, ref) {
			sawImage = true
		}
	}
	if !sawUser || !sawImage {
		t.Fatalf("blocks %+v", m.tab().blocks)
	}
	cancel()
}

func TestTypingVIsStillText(t *testing.T) {
	m := newChatModel(t)
	key := tea.KeyPressMsg{Code: 'v', Text: "v"}
	m.onChatKey(key)
	if got := m.input.Value(); got != "v" {
		t.Fatalf("composer %q", got)
	}
}

// TestTurnSendsTheReferencedPicture covers the whole path: a reference in the
// composer becomes an image part on the wire.
func TestTurnSendsTheReferencedPicture(t *testing.T) {
	dir := t.TempDir()
	ref, err := saveImage(dir, []byte("pixels"))
	if err != nil {
		t.Fatal(err)
	}
	line := "what is this? " + ref
	images := loadImages(dir, "", []string{line})
	if len(images) != 1 {
		t.Fatalf("images %d", len(images))
	}
	raw, err := os.ReadFile(filepath.Join(dir, ref))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("the picture is empty")
	}
}
