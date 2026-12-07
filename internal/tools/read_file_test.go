package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadFileReportsLineCountAndTruncates(t *testing.T) {
	root := t.TempDir()
	small := filepath.Join(root, "small.txt")
	if err := os.WriteFile(small, []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := readFileWindow(t.Context(), small, 1, 1, defaultReadLines)
	if err != nil {
		t.Fatal(err)
	}
	want := "lines: 3\n1|a\n2|b\n3|c"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	var big strings.Builder
	const total = 400
	line := strings.Repeat("a", 100)
	for i := range total {
		if i > 0 {
			big.WriteByte('\n')
		}
		big.WriteString(line)
	}
	large := filepath.Join(root, "large.txt")
	if err := os.WriteFile(large, []byte(big.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err = readFileWindow(t.Context(), large, 1, 1, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "lines: 400\n") {
		t.Fatalf("missing line count: %q", got)
	}
	if !strings.Contains(got, "truncated: true\n") {
		t.Fatalf("missing truncation marker: %q", got)
	}
}

func TestReadFileContinuesACutLine(t *testing.T) {
	root := t.TempDir()
	line := strings.Repeat("a", maxReadBytes) + "TAIL"
	full := filepath.Join(root, "long.txt")
	if err := os.WriteFile(full, []byte(line+"\nnext\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := readFileWindow(t.Context(), full, 1, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "lines: 2\n") || !strings.Contains(got, "truncated: true\n") {
		t.Fatalf("header %q", got)
	}
	if !strings.Contains(got, "cut: 1\n") || !strings.HasPrefix(lineBody(got), "1|a") {
		t.Fatalf("cut line missing: %q", got)
	}
	if strings.Contains(got, "TAIL") || strings.Contains(got, "2|next") {
		t.Fatalf("window kept more than the first slice: %q", got)
	}

	column := cutColumn(t, got)
	rest, err := readFileWindow(t.Context(), full, 1, column, 10)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rest, "truncated: true") {
		t.Fatalf("remainder still truncated: %q", rest)
	}
	if !strings.Contains(rest, "TAIL") || !strings.Contains(rest, "2|next") {
		t.Fatalf("remainder %q", rest)
	}
}

func TestReadFileStopsWhenCanceled(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, "note.txt")
	if err := os.WriteFile(full, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := readFileWindow(ctx, full, 1, 1, 10)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func lineBody(got string) string {
	if i := strings.Index(got, "\n1|"); i >= 0 {
		return got[i+1:]
	}
	return got
}

func cutColumn(t *testing.T, got string) int {
	t.Helper()
	for _, line := range strings.Split(got, "\n") {
		if !strings.HasPrefix(line, "column: ") {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(line, "column: %d", &n); err != nil || n < 2 {
			t.Fatalf("column line %q", line)
		}
		return n
	}
	t.Fatalf("no column in %q", got)
	return 0
}
