package transcript

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kevinjom/co/internal/llm"
)

func TestRecordShape(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.path); !os.IsNotExist(err) {
		t.Fatalf("file created before Record: %v", err)
	}

	user := llm.Message{Role: "user", Content: llm.Text("hi")}
	assistant := llm.Message{Role: "assistant", Content: llm.Text("partial")}
	if err := w.Record(user, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Record(assistant, true); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(w.path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %o", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(filepath.Dir(w.path))
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %o", dirInfo.Mode().Perm())
	}

	lines := readLines(t, w.path)
	if len(lines) != 3 {
		t.Fatalf("lines = %d", len(lines))
	}
	var header struct {
		Type  string `json:"type"`
		V     int    `json:"v"`
		ID    string `json:"id"`
		Cwd   string `json:"cwd"`
		Model string `json:"model"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		t.Fatal(err)
	}
	if header.Type != "session" || header.V != 1 || header.Model != "test-model" || header.ID == "" {
		t.Fatalf("header %+v", header)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		t.Fatal(err)
	}
	if header.Cwd != resolved {
		t.Fatalf("cwd %q want %q", header.Cwd, resolved)
	}

	for i, line := range lines[1:] {
		var rec struct {
			Type        string      `json:"type"`
			V           int         `json:"v"`
			Seq         int         `json:"seq"`
			TS          string      `json:"ts"`
			Interrupted bool        `json:"interrupted"`
			Message     llm.Message `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		if rec.Type != "message" || rec.V != 1 || rec.Seq != i+1 || rec.TS == "" {
			t.Fatalf("record %+v", rec)
		}
		if !json.Valid([]byte(line)) {
			t.Fatalf("invalid json %s", line)
		}
	}

	var first struct {
		Interrupted bool        `json:"interrupted"`
		Message     llm.Message `json:"message"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &first); err != nil {
		t.Fatal(err)
	}
	if first.Interrupted || first.Message.Role != "user" || first.Message.Content.Text() != "hi" {
		t.Fatalf("user %+v", first)
	}
	var second struct {
		Interrupted bool        `json:"interrupted"`
		Message     llm.Message `json:"message"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &second); err != nil {
		t.Fatal(err)
	}
	if !second.Interrupted || second.Message.Content.Text() != "partial" || len(second.Message.ToolCalls) != 0 {
		t.Fatalf("assistant %+v", second)
	}
}

func TestProjectNameReplacesSeparators(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(t.TempDir(), "a", "b")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	w, err := Open(home, dir, "m")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		t.Fatal(err)
	}
	want := projectName(resolved)
	if !strings.Contains(w.path, filepath.Join("projects", want, "sessions")) {
		t.Fatalf("path %s want project %s", w.path, want)
	}
	if strings.Contains(want, string(os.PathSeparator)) {
		t.Fatalf("project name kept a separator: %s", want)
	}
}

func TestProjectNameFollowsSymlink(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "real")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	real, err := Open(home, target, "m")
	if err != nil {
		t.Fatal(err)
	}
	via, err := Open(home, link, "m")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(filepath.Dir(real.path)) != filepath.Dir(filepath.Dir(via.path)) {
		t.Fatalf("real %s link %s", real.path, via.path)
	}
}

func TestRecordFailsWhenParentIsAFile(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".co"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := Open(home, t.TempDir(), "m")
	if err != nil {
		t.Fatal(err)
	}
	err = w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false)
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestRecordModelLeavesHeader(t *testing.T) {
	home := t.TempDir()
	w, err := Open(home, t.TempDir(), "ollama/first")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.RecordModel("openrouter/qwen/qwen3-coder"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	lines := readLines(t, w.path)
	if len(lines) != 3 {
		t.Fatalf("lines = %d", len(lines))
	}
	var header struct {
		Type  string `json:"type"`
		Model string `json:"model"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		t.Fatal(err)
	}
	if header.Type != "session" || header.Model != "ollama/first" {
		t.Fatalf("header %+v", header)
	}
	var change struct {
		Type  string `json:"type"`
		V     int    `json:"v"`
		Seq   int    `json:"seq"`
		Model string `json:"model"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &change); err != nil {
		t.Fatal(err)
	}
	if change.Type != "model" || change.V != 1 || change.Seq != 2 || change.Model != "openrouter/qwen/qwen3-coder" {
		t.Fatalf("change %+v", change)
	}
}

func TestResumeAppendsWithoutRewritingTheHeader(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "ollama/first")
	if err != nil {
		t.Fatal(err)
	}
	call := llm.Message{
		Role: "assistant",
		ToolCalls: []llm.ToolCall{{
			ID:   "call_1",
			Type: "function",
			Function: llm.FunctionCall{
				Name:      "list_dir",
				Arguments: llm.Arguments{"path": "."},
			},
		}},
	}
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Record(call, false); err != nil {
		t.Fatal(err)
	}
	if err := w.RecordModel("openrouter/qwen/qwen3-coder"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	loaded, err := Resume(home, dir, w.ID()+".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Writer.path != w.path {
		t.Fatalf("opened %s want %s", loaded.Writer.path, w.path)
	}
	if loaded.Model != "openrouter/qwen/qwen3-coder" {
		t.Fatalf("model %q", loaded.Model)
	}
	if loaded.Writer.model != "ollama/first" {
		t.Fatalf("header model %q", loaded.Writer.model)
	}
	if len(loaded.Messages) != 2 || loaded.Messages[1].ToolCalls[0].Function.Name != "list_dir" {
		t.Fatalf("messages %+v", loaded.Messages)
	}
	path, _ := loaded.Messages[1].ToolCalls[0].Function.Arguments["path"].(string)
	if path != "." {
		t.Fatalf("path %q", path)
	}
	if err := loaded.Writer.Record(llm.Message{Role: "user", Content: llm.Text("next")}, false); err != nil {
		t.Fatal(err)
	}
	if err := loaded.Writer.Close(); err != nil {
		t.Fatal(err)
	}

	lines := readLines(t, w.path)
	if len(lines) != 5 {
		t.Fatalf("lines = %d", len(lines))
	}
	var headers int
	for _, line := range lines {
		var kind struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal([]byte(line), &kind); err != nil {
			t.Fatal(err)
		}
		if kind.Type == "session" {
			headers++
		}
	}
	if headers != 1 {
		t.Fatalf("headers = %d", headers)
	}
	var last struct {
		Seq     int         `json:"seq"`
		Message llm.Message `json:"message"`
	}
	if err := json.Unmarshal([]byte(lines[4]), &last); err != nil {
		t.Fatal(err)
	}
	if last.Seq != 4 || last.Message.Content.Text() != "next" {
		t.Fatalf("last %+v", last)
	}
}

func TestResumeDropsATornTail(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "ollama/first")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(w.path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"type":"message","broken`); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	loaded, err := Resume(home, dir, w.ID())
	if err != nil {
		t.Fatal(err)
	}
	if err := loaded.Writer.Record(llm.Message{Role: "user", Content: llm.Text("next")}, false); err != nil {
		t.Fatal(err)
	}
	if err := loaded.Writer.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(w.path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("broken")) {
		t.Fatalf("torn tail kept: %s", data)
	}
	lines := readLines(t, w.path)
	if len(lines) != 3 {
		t.Fatalf("lines = %d file %s", len(lines), data)
	}
}

func TestResumeLeavesACorruptLine(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "ollama/first")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{Role: "assistant", Content: llm.Text("ok")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	lines := readLines(t, w.path)
	lines[1] = "not-json"
	corrupt := []byte(strings.Join(lines, "\n") + "\n")
	if err := os.WriteFile(w.path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Resume(home, dir, w.ID()); err == nil {
		t.Fatal("expected an error")
	}
	got, err := os.ReadFile(w.path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, corrupt) {
		t.Fatalf("file changed: %s", got)
	}
}

func TestResumeLatestUsesTheNewestFile(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	older, err := Open(home, dir, "ollama/first")
	if err != nil {
		t.Fatal(err)
	}
	if err := older.Record(llm.Message{Role: "user", Content: llm.Text("old")}, false); err != nil {
		t.Fatal(err)
	}
	if err := older.Close(); err != nil {
		t.Fatal(err)
	}
	newer, err := Open(home, dir, "ollama/first")
	if err != nil {
		t.Fatal(err)
	}
	if err := newer.Record(llm.Message{Role: "user", Content: llm.Text("new")}, false); err != nil {
		t.Fatal(err)
	}
	if err := newer.Close(); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(older.path, past, past); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newer.path, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}

	loaded, err := Resume(home, dir, "latest")
	if err != nil {
		t.Fatal(err)
	}
	defer loaded.Writer.Close()
	if loaded.Writer.ID() != newer.ID() {
		t.Fatalf("id %s want %s", loaded.Writer.ID(), newer.ID())
	}
	if len(loaded.Messages) != 1 || loaded.Messages[0].Content.Text() != "new" {
		t.Fatalf("messages %+v", loaded.Messages)
	}
}

func TestResumeRejectsBadInput(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	assertInput := func(id, want string) {
		t.Helper()
		_, err := Resume(home, dir, id)
		var input *InputError
		if !errors.As(err, &input) || !strings.Contains(err.Error(), want) {
			t.Fatalf("Resume %q err = %v", id, err)
		}
	}
	assertInput("latest", "no session")
	assertInput("../secret", "invalid session")
	assertInput("missing", "not found")
}

func TestResumeRejectsADifferentDirectory(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "ollama/first")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	lines := readLines(t, w.path)
	var header map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		t.Fatal(err)
	}
	header["cwd"] = "/somewhere/else"
	raw, err := json.Marshal(header)
	if err != nil {
		t.Fatal(err)
	}
	body := append(append(raw, '\n'), []byte(strings.Join(lines[1:], "\n")+"\n")...)
	if err := os.WriteFile(w.path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Resume(home, dir, w.ID())
	var input *InputError
	if !errors.As(err, &input) || !strings.Contains(err.Error(), "belongs to") {
		t.Fatalf("err = %v", err)
	}
}

func TestResumeAttachesSkillToItsMessage(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	const typed = "/grilling fix the parser"
	const body = "---\nname: grilling\ndescription: Grill a plan.\n---\nAsk one question.\n"
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text(typed)}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.RecordSkillUse("grilling", ".agents/skills/grilling", body); err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{Role: "assistant", Content: llm.Text("What should the parser accept?")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	loaded, err := Resume(home, dir, w.ID())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = loaded.Writer.Close() })
	if len(loaded.Messages) != 2 || loaded.Messages[0].Content.Text() != typed {
		t.Fatalf("messages %+v", loaded.Messages)
	}
	if len(loaded.Skills) != 0 {
		t.Fatalf("names %v", loaded.Skills)
	}
	if len(loaded.MessageSkills) != 2 || len(loaded.MessageSkills[1]) != 0 {
		t.Fatalf("skills %#v", loaded.MessageSkills)
	}
	got := loaded.MessageSkills[0]
	if len(got) != 1 || got[0].Name != "grilling" || got[0].Dir != ".agents/skills/grilling" || got[0].Body != body {
		t.Fatalf("skill %+v", got)
	}

	lines := readLines(t, w.path)
	var skillLine struct {
		At   int    `json:"at"`
		Name string `json:"name"`
		Dir  string `json:"dir"`
		Body string `json:"body"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &skillLine); err != nil {
		t.Fatal(err)
	}
	if skillLine.At != 1 || skillLine.Name != "grilling" || skillLine.Body != body {
		t.Fatalf("record %+v", skillLine)
	}
	if skillLine.Dir != ".agents/skills/grilling" {
		t.Fatalf("dir %q", skillLine.Dir)
	}
}

func TestRecordSkillUseNeedsAMessage(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	err = w.RecordSkillUse("grilling", "", "Ask one question.\n")
	if err == nil || !strings.Contains(err.Error(), "not attached") {
		t.Fatalf("err = %v", err)
	}
}

func TestResumeRejectsASkillWithoutItsMessage(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	extra := []byte(strings.Join([]string{
		`{"type":"skill","v":1,"seq":2,"ts":"2026-11-12T00:00:00Z",`,
		`"at":9,"name":"grilling","body":"Ask.\n"}`,
	}, "") + "\n")
	raw, err := os.ReadFile(w.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.path, append(raw, extra...), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Resume(home, dir, w.ID())
	var input *InputError
	if !errors.As(err, &input) || !strings.Contains(err.Error(), "not attached") {
		t.Fatalf("err = %v", err)
	}
}

func TestResumeKeepsSkillNames(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.RecordSkill("grilling"); err != nil {
		t.Fatal(err)
	}
	if err := w.RecordSkill("notes"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	loaded, err := Resume(home, dir, w.ID())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = loaded.Writer.Close() })
	if len(loaded.Skills) != 2 || loaded.Skills[0] != "grilling" || loaded.Skills[1] != "notes" {
		t.Fatalf("skills %v", loaded.Skills)
	}
	if len(loaded.Messages) != 0 {
		t.Fatalf("messages %v", loaded.Messages)
	}
}

func TestResumeRestoresUsage(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Record(llm.Message{
		Role:    "assistant",
		Content: llm.Text("hello"),
		Usage:   &llm.Usage{Input: 12, Output: 3},
	}, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	lines := readLines(t, w.path)
	if strings.Contains(lines[1], `"usage"`) {
		t.Fatalf("user line stored usage %s", lines[1])
	}
	if !strings.Contains(lines[2], `"usage":{"input":12,"output":3}`) {
		t.Fatalf("assistant line %s", lines[2])
	}

	loaded, err := Resume(home, dir, w.ID())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = loaded.Writer.Close() })
	if loaded.Messages[0].Usage != nil {
		t.Fatal("user usage")
	}
	got := loaded.Messages[1].Usage
	if got == nil || got.Input != 12 || got.Output != 3 {
		t.Fatalf("usage %+v", got)
	}
}

func TestSessionDirectoriesArePrivate(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	w, err := Open(home, dir, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(w.path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("transcript mode %o", info.Mode().Perm())
	}
	session := filepath.Dir(w.path)
	sessions := filepath.Dir(session)
	for _, path := range []string{session, sessions} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("%s mode %o", path, info.Mode().Perm())
		}
	}
}

func TestSessionDirSitsBesideTheTranscript(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	// Open resolves symlinks, so the project key follows the resolved path.
	// macOS temp dirs live under /var, which is a symlink to /private/var.
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Open(home, dir, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	if err := w.Record(llm.Message{Role: "user", Content: llm.Text("hi")}, false); err != nil {
		t.Fatal(err)
	}
	got := w.SessionDir()
	parent := filepath.Dir(filepath.Dir(got))
	want := filepath.Join(home, ".co", "projects", projectName(dir), "sessions")
	if parent != want {
		t.Fatalf("session dir %q, want it under %q", got, want)
	}
	if filepath.Base(got) != imageDirName || filepath.Base(filepath.Dir(got)) != w.ID() {
		t.Fatalf("session dir %q is not %s of session %q", got, imageDirName, w.ID())
	}
	if w.path != filepath.Join(filepath.Dir(got), transcriptFile) {
		t.Fatalf("transcript %s is not beside %s", w.path, got)
	}
}

func TestProjectNamesDoNotCollide(t *testing.T) {
	base := t.TempDir()
	left := filepath.Join(base, "a", "b-c")
	right := filepath.Join(base, "a-b", "c")
	for _, dir := range []string{left, right} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	leftAbs, err := resolveCwd(left)
	if err != nil {
		t.Fatal(err)
	}
	rightAbs, err := resolveCwd(right)
	if err != nil {
		t.Fatal(err)
	}
	if projectName(leftAbs) == projectName(rightAbs) {
		t.Fatalf("project names collide: %s", projectName(leftAbs))
	}
	if legacyProjectName(leftAbs) != legacyProjectName(rightAbs) {
		t.Fatalf("legacy names differ: %s vs %s", legacyProjectName(leftAbs), legacyProjectName(rightAbs))
	}

	home := t.TempDir()
	open := func(dir, text string) {
		t.Helper()
		w, err := Open(home, dir, "m")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = w.Close() })
		if err := w.Record(llm.Message{Role: "user", Content: llm.Text(text)}, false); err != nil {
			t.Fatal(err)
		}
	}
	open(left, "from left")
	open(right, "from right")

	// A newer transcript in the shared legacy directory belongs to the right-hand path.
	legacyID := "20260101T000000Z-ffff"
	legacyPath := writeSessionFile(t, home, legacyProjectName(rightAbs), legacyID, rightAbs, "legacy right")
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(legacyPath, future, future); err != nil {
		t.Fatal(err)
	}

	loaded, err := Resume(home, left, "latest")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = loaded.Writer.Close() })
	if len(loaded.Messages) != 1 || loaded.Messages[0].Content.Text() != "from left" {
		t.Fatalf("left latest %+v", loaded.Messages)
	}
	loaded, err = Resume(home, right, "latest")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = loaded.Writer.Close() })
	if len(loaded.Messages) != 1 || loaded.Messages[0].Content.Text() != "legacy right" {
		t.Fatalf("right latest %+v", loaded.Messages)
	}
}

func TestResumeOpensALegacyProjectDirectory(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(t.TempDir(), "b-c")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveCwd(dir)
	if err != nil {
		t.Fatal(err)
	}
	id := "20260101T000000Z-abcd"
	writeSessionFile(t, home, legacyProjectName(resolved), id, resolved, "from legacy")

	loaded, err := Resume(home, dir, id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = loaded.Writer.Close() })
	if len(loaded.Messages) != 1 || loaded.Messages[0].Content.Text() != "from legacy" {
		t.Fatalf("messages %+v", loaded.Messages)
	}
	listed, err := List(home, dir, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != id {
		t.Fatalf("list %+v", listed)
	}
}

func writeSessionFile(t *testing.T, home, project, id, cwd, text string) string {
	t.Helper()
	dir := filepath.Join(home, ".co", "projects", project, "sessions", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	header := sessionHeader{
		Type:    "session",
		V:       version,
		ID:      id,
		Cwd:     cwd,
		Model:   "m",
		Started: time.Now().UTC().Format(time.RFC3339),
	}
	msg := messageRecord{
		Type:    "message",
		V:       version,
		Seq:     1,
		TS:      time.Now().UTC().Format(time.RFC3339Nano),
		Message: llm.Message{Role: "user", Content: llm.Text(text)},
	}
	var buf bytes.Buffer
	for _, rec := range []any{header, msg} {
		raw, err := json.Marshal(rec)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(raw)
		buf.WriteByte('\n')
	}
	path := filepath.Join(dir, transcriptFile)
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(data), "\n") {
		t.Fatalf("missing trailing newline: %q", data)
	}
	text := strings.TrimSuffix(string(data), "\n")
	return strings.Split(text, "\n")
}
