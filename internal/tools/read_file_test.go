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
	line := strings.Repeat("a", 100)
	// Past the byte cap, with the line limit above the file, so the cut is from bytes.
	total := maxReadBytes/len(line) + 10
	big.Grow(total * (len(line) + 1))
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

	got, err = readFileWindow(t.Context(), large, 1, 1, total)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, fmt.Sprintf("lines: %d\n", total)) {
		t.Fatalf("missing line count: %q", got[:80])
	}
	if !strings.Contains(got, "truncated: true\n") {
		t.Fatalf("missing truncation marker: %q", got)
	}
}

func TestReadFileKeepsBlankLines(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, "blank.txt")
	if err := os.WriteFile(full, []byte("a\n\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := readFileWindow(t.Context(), full, 1, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	want := "lines: 3\n1|a\n2|\n3|b"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestReadFilePastTheEndStartsAtLineOne(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, "n.txt")
	if err := os.WriteFile(full, []byte("a\n\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := readFileWindow(t.Context(), full, 80, 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	want := "lines: 3\noffset: 80 is past the end\n1|a\n2|\n3|b"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	empty := filepath.Join(root, "empty.txt")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = readFileWindow(t.Context(), empty, 5, 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got != "lines: 0" {
		t.Fatalf("empty file: %q", got)
	}
}

func TestReadFileMarksAShortLineWindow(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, "n.txt")
	if err := os.WriteFile(full, []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := readFileWindow(t.Context(), full, 1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "truncated: true\n") || !strings.Contains(got, "1|a") || strings.Contains(got, "2|b") {
		t.Fatalf("short window: %q", got)
	}

	got, err = readFileWindow(t.Context(), full, 1, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "truncated: true") {
		t.Fatalf("full window marked truncated: %q", got)
	}
}

func TestReadFileNamesALineThatDoesNotFit(t *testing.T) {
	root := t.TempDir()
	first := strings.Repeat("a", maxReadBytes-len("1|")-1)
	full := filepath.Join(root, "edge.txt")
	if err := os.WriteFile(full, []byte(first+"\nsecond\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := readFileWindow(t.Context(), full, 1, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "truncated: true\n") || !strings.Contains(got, "cut: 2\ncolumn: 1\n") {
		t.Fatalf("header: %q", got[:80])
	}
	if strings.Contains(got, "2|second") {
		t.Fatalf("kept the line that did not fit: %q", got[len(got)-40:])
	}

	rest, err := readFileWindow(t.Context(), full, 2, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rest, "truncated: true") || !strings.Contains(rest, "2|second") {
		t.Fatalf("continuation: %q", rest)
	}
}

func TestReadFileCutsWhenARuneDoesNotFit(t *testing.T) {
	root := t.TempDir()
	// Leave one byte of room, which is not enough for a 3-byte rune.
	first := strings.Repeat("a", maxReadBytes-len("1|")-1-4)
	full := filepath.Join(root, "rune.txt")
	if err := os.WriteFile(full, []byte(first+"\n你\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := readFileWindow(t.Context(), full, 1, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "cut: 2\ncolumn: 1\n") || strings.Contains(got, "你") {
		t.Fatalf("header: %q", got[:120])
	}

	rest, err := readFileWindow(t.Context(), full, 2, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rest, "2|你") {
		t.Fatalf("continuation: %q", rest)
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
