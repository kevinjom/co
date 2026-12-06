package command

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevinjom/co/internal/llm"
	"github.com/kevinjom/co/internal/provider"
)

func TestOpenKeepsSessionsIndependent(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	settings := "model: ollama/alpha\n"
	models := `
providers:
  ollama:
    base_url: http://127.0.0.1:11434
    auth: none
    models:
      - alpha
      - beta
`
	if err := os.MkdirAll(filepath.Join(home, ".co"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(provider.HomeConfig(home), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(provider.HomeModels(home), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, err := provider.Load(provider.LoadOptions{Home: home, ProjectDir: cwd})
	if err != nil {
		t.Fatal(err)
	}
	app := New(
		cat,
		home,
		cwd,
		false,
		0,
	)
	ctx := context.Background()
	if _, err := app.Open(ctx, nil); err == nil {
		t.Fatal("opened a session before a model was selected")
	}
	if err := app.Activate(ctx, "ollama/alpha"); err != nil {
		t.Fatal(err)
	}
	first := app.Session()
	second, err := app.Open(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first == nil || second == nil || first == second {
		t.Fatal("expected two sessions")
	}
	if err := app.Select(ctx, "ollama/beta", second); err != nil {
		t.Fatal(err)
	}
	if first.Model() != "alpha" || second.Model() != "beta" {
		t.Fatalf("models %q %q", first.Model(), second.Model())
	}
	if app.Model(first) != "ollama/alpha" || app.Model(second) != "ollama/beta" {
		t.Fatalf("refs %q %q", app.Model(first), app.Model(second))
	}
	third, err := app.Open(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if third.Model() != "alpha" || app.Model(third) != "ollama/alpha" {
		t.Fatalf("opened from first: wire %q ref %q", third.Model(), app.Model(third))
	}
	fourth, err := app.Open(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	if fourth.Model() != "beta" || app.Model(fourth) != "ollama/beta" {
		t.Fatalf("opened from second: wire %q ref %q", fourth.Model(), app.Model(fourth))
	}

	msg := llm.Message{Role: "user", Content: llm.Text("hello")}
	h0 := app.running[0].history
	h1 := app.running[1].history
	if err := h0.Record(msg, false); err != nil {
		t.Fatal(err)
	}
	if err := h1.Record(msg, false); err != nil {
		t.Fatal(err)
	}
	note := app.ExitNote()
	if h0.ID() == h1.ID() || !strings.Contains(note, h0.ID()) || !strings.Contains(note, h1.ID()) {
		t.Fatalf("note %q", note)
	}
	app.Close()
	if err := h0.Record(msg, false); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("first writer: %v", err)
	}
	if err := h1.Record(msg, false); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("second writer: %v", err)
	}
}

func TestResumeDoesNotKeepASkill(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".co"), 0o700); err != nil {
		t.Fatal(err)
	}
	settings := "model: ollama/alpha\n"
	models := `
providers:
  ollama:
    base_url: http://127.0.0.1:11434
    auth: none
    models:
      - alpha
`
	if err := os.WriteFile(provider.HomeConfig(home), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(provider.HomeModels(home), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(cwd, ".agents", "skills", "grilling")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: grilling\ndescription: Grill a plan.\n---\nAsk one question.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	newApp := func() *App {
		t.Helper()
		cat, err := provider.Load(provider.LoadOptions{Home: home, ProjectDir: cwd})
		if err != nil {
			t.Fatal(err)
		}
		return New(cat, home, cwd, false, 0)
	}

	ctx := context.Background()
	app := newApp()
	if err := app.Activate(ctx, "ollama/alpha"); err != nil {
		t.Fatal(err)
	}
	if err := app.running[0].history.RecordSkill("grilling"); err != nil {
		t.Fatal(err)
	}
	id := app.running[0].history.ID()
	app.Close()

	app = newApp()
	if err := app.Resume(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	prompt := app.Session().Messages()[0].Content.Text()
	if strings.Contains(prompt, "Ask one question.") {
		t.Fatalf("resumed prompt kept the skill %q", prompt)
	}
	app.Close()
}

// TestImageDirIsTheSessionFolderUnderHome covers the picture location: a pasted
// picture belongs to the session under ~/.co, not to the project directory.
func TestImageDirIsTheSessionFolderUnderHome(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".co"), 0o700); err != nil {
		t.Fatal(err)
	}
	settings := "model: ollama/alpha\n"
	models := `
providers:
  ollama:
    base_url: http://127.0.0.1:11434
    auth: none
    models:
      - alpha
`
	if err := os.WriteFile(provider.HomeConfig(home), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(provider.HomeModels(home), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, err := provider.Load(provider.LoadOptions{Home: home, ProjectDir: cwd})
	if err != nil {
		t.Fatal(err)
	}
	app := New(cat, home, cwd, false, 0)
	defer app.Close()
	ctx := context.Background()
	if got := app.ImageDir(nil); got != "" {
		t.Fatalf("image dir before a session: %q", got)
	}
	if err := app.Activate(ctx, "ollama/alpha"); err != nil {
		t.Fatal(err)
	}
	session := app.Session()
	got := app.ImageDir(session)
	if got == "" || !strings.HasPrefix(got, filepath.Join(home, ".co", "projects")) {
		t.Fatalf("image dir %q", got)
	}
	if !strings.Contains(got, app.running[0].history.ID()) || !strings.HasSuffix(got, "images") {
		t.Fatalf("image dir %q is not the session images folder", got)
	}
	if !strings.HasPrefix(app.ImageDir(nil), filepath.Join(home, ".co", "projects")) {
		t.Fatalf("nil session image dir %q", app.ImageDir(nil))
	}

	off := New(cat, home, cwd, true, 0)
	defer off.Close()
	if err := off.Activate(ctx, "ollama/alpha"); err != nil {
		t.Fatal(err)
	}
	if got := off.ImageDir(off.Session()); got != "" {
		t.Fatalf("history off still stored pictures in %q", got)
	}
}
