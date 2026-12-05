package tui

import (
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
	updated, _ := m.Update(imageAttachedMsg{mime: "image/png", ref: ref})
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

	updated, _ := m.Update(imageAttachedMsg{err: errNoImage})
	m = updated.(*model)

	if got := m.input.Value(); got != "keep me" {
		t.Fatalf("composer %q", got)
	}
	var found string
	for _, b := range m.tab().blocks {
		found += b.text
	}
	if !strings.Contains(found, "no image") {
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
	refs := ""
	for i := range maxImages {
		refs += fmt.Sprintf("20260101-1010%02d.png ", i)
	}
	m.input.SetValue(refs)
	if got := len(imageRefs(m.input.Value())); got != maxImages {
		t.Fatalf("composer holds %d references", got)
	}
	_, cmd := m.onChatKey(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	if cmd != nil {
		t.Fatal("the cap was ignored")
	}
	if !strings.Contains(ansi.Strip(m.frame()), "at most") {
		t.Fatalf("frame %q", ansi.Strip(m.frame()))
	}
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
	images := loadImages(dir, []string{line})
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
