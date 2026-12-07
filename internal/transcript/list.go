package transcript

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kevinjom/co/internal/llm"
)

const previewRunes = 60

// Summary is one saved session for a directory.
// Updated is the transcript file's modification time.
// Model is the latest model, after any model-change records.
// Title is the stored session name. When the transcript has none, it is the
// first line of the first prompt, at most ten words.
type Summary struct {
	ID      string
	Updated time.Time
	Model   string
	Title   string
}

// List returns up to limit saved sessions for cwd, newest first.
// Newest is the most recently modified transcript, the same session resume latest opens.
// A missing sessions directory is an empty list.
func List(home, cwd string, limit int) ([]Summary, error) {
	if strings.TrimSpace(home) == "" {
		return nil, fmt.Errorf("session history: home directory is empty")
	}
	if limit < 1 {
		return nil, fmt.Errorf("session history: limit must be at least 1")
	}
	resolved, err := resolveCwd(cwd)
	if err != nil {
		return nil, err
	}
	files, err := collectSessions(projectSessionDirs(home, resolved))
	if err != nil {
		if os.IsNotExist(err) {
			return []Summary{}, nil
		}
		return nil, fmt.Errorf("session history: %w", err)
	}

	summaries := []Summary{}
	for _, item := range files {
		if len(summaries) == limit {
			break
		}
		summary, err := readSummary(
			item.path,
			item.id,
			resolved,
			item.mod,
		)
		if err != nil {
			var input *InputError
			if errors.As(err, &input) {
				slog.Warn("skipping session", "id", item.id, "err", err)
				continue
			}
			return nil, err
		}
		summaries = append(summaries, summary)
	}
	return summaries, nil
}

// storedSession is one transcript on disk.
// mod is the transcript file's modification time, not the directory's.
type storedSession struct {
	id   string
	path string
	mod  time.Time
}

// storedSessions returns transcripts in dir, newest first.
// A session is a child directory with a valid id and a transcript.jsonl file.
// A directory without that file is skipped. Equal modification times order the greater id first.
func storedSessions(dir string) ([]storedSession, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := []storedSession{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id := entry.Name()
		if !validSessionID(id) {
			continue
		}
		path := filepath.Join(dir, id, transcriptFile)
		info, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if info.IsDir() {
			continue
		}
		files = append(files, storedSession{
			id:   id,
			path: path,
			mod:  info.ModTime(),
		})
	}
	slices.SortFunc(files, func(a, b storedSession) int {
		if a.mod.Equal(b.mod) {
			return strings.Compare(b.id, a.id)
		}
		if a.mod.After(b.mod) {
			return -1
		}
		return 1
	})
	return files, nil
}

// collectSessions returns transcripts under dirs, newest first.
// The first directory wins when the same id is stored in more than one.
// A missing directory is skipped. The error is os.ErrNotExist only when every directory is missing.
func collectSessions(dirs []string) ([]storedSession, error) {
	seen := map[string]bool{}
	files := []storedSession{}
	saw := false
	for _, dir := range dirs {
		found, err := storedSessions(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		saw = true
		for _, item := range found {
			if seen[item.id] {
				continue
			}
			seen[item.id] = true
			files = append(files, item)
		}
	}
	if !saw {
		return nil, os.ErrNotExist
	}
	slices.SortFunc(files, func(a, b storedSession) int {
		if a.mod.Equal(b.mod) {
			return strings.Compare(b.id, a.id)
		}
		if a.mod.After(b.mod) {
			return -1
		}
		return 1
	})
	return files, nil
}

func readSummary(path, id, cwd string, updated time.Time) (Summary, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Summary{}, fmt.Errorf("session history: %w", err)
	}
	parsed, err := parseSession(id, cwd, raw)
	if err != nil {
		return Summary{}, err
	}
	title := parsed.title
	if title == "" {
		title = FallbackTitle(firstUserText(parsed.messages))
	}
	return Summary{
		ID:      id,
		Updated: updated,
		Model:   parsed.model,
		Title:   oneLine(title),
	}, nil
}

const fallbackWords = 10

// FallbackTitle is the first line of a prompt, at most ten words.
func FallbackTitle(text string) string {
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		text = text[:i]
	}
	words := strings.Fields(text)
	if len(words) > fallbackWords {
		words = words[:fallbackWords]
	}
	return strings.Join(words, " ")
}

func firstUserText(messages []llm.Message) string {
	for _, msg := range messages {
		if msg.Role == "user" {
			return msg.Content.Text()
		}
	}
	return ""
}

func oneLine(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= previewRunes {
		return text
	}
	return string(runes[:previewRunes-len("...")]) + "..."
}
