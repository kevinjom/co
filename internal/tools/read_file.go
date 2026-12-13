package tools

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

const (
	defaultReadLines = 2000
	maxReadBytes     = 256 * 1024
)

func readFileSchema() Schema {
	return Schema{
		Name: "read_file",
		Description: "Read a window of a text file. The result starts with the total line count. " +
			"A window that stops early says truncated. " +
			"A line that does not fit names the line and the column to pass to continue it. " +
			"An offset past the end returns the file from line 1 and says the offset is past the end.",
		Parameters: objectSchema(
			map[string]any{
				"path":   stringProp("File to read, relative to the working directory."),
				"offset": intProp("First line to return, counting from 1. Defaults to 1."),
				"column": intProp("First byte of that line to return, counting from 1. Pass the column from a cut result to read the rest of the line."),
				"limit":  intProp("Maximum lines to return. Defaults to 2000."),
			},
			[]string{"path"},
		),
	}
}

func (s *Set) readFile(ctx context.Context, args map[string]any) (string, error) {
	path, ok, err := requiredString(args, "path")
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("path is required")
	}

	offset, err := intArg(args, "offset", 1)
	if err != nil {
		return "", err
	}
	column, err := intArg(args, "column", 1)
	if err != nil {
		return "", err
	}
	limit, err := intArg(args, "limit", defaultReadLines)
	if err != nil {
		return "", err
	}
	if offset < 1 {
		offset = 1
	}
	if column < 1 {
		column = 1
	}
	if limit < 1 {
		limit = defaultReadLines
	}

	full, err := resolve(s.root, path)
	if err != nil {
		return "", err
	}
	return readFileWindow(ctx, full, offset, column, limit)
}

func readFileWindow(ctx context.Context, full string, offset, column, limit int) (string, error) {
	return readWindow(ctx, full, offset, column, limit, true)
}

func readWindow(ctx context.Context, full string, offset, column, limit int, notePastEnd bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	file, err := os.Open(full)
	if err != nil {
		return "", fmt.Errorf("opening file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)

	var window strings.Builder
	lineNo := 0
	kept := 0
	truncated := false
	cutLine := 0
	nextColumn := 0
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		lineNo++
		if lineNo < offset {
			continue
		}
		if kept >= limit || truncated {
			truncated = true
			continue
		}
		text := scanner.Text()
		start := 0
		if lineNo == offset && column > 1 {
			start = byteColumn(text, column)
			text = text[start:]
			if text == "" {
				continue
			}
		}
		prefix := fmt.Sprintf("%d|", lineNo)
		room := maxReadBytes - window.Len() - len(prefix) - 1
		if room <= 0 {
			truncated = true
			cutLine = lineNo
			nextColumn = start + 1
			continue
		}
		piece, cut := clipBytes(text, room)
		if text != "" && piece == "" {
			truncated = true
			cutLine = lineNo
			nextColumn = start + 1
			continue
		}
		window.WriteString(prefix)
		window.WriteString(piece)
		window.WriteByte('\n')
		kept++
		if cut {
			truncated = true
			cutLine = lineNo
			nextColumn = start + len(piece) + 1
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("reading file: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "lines: %d\n", lineNo)
	if truncated {
		b.WriteString("truncated: true\n")
	}
	if cutLine > 0 {
		fmt.Fprintf(&b, "cut: %d\ncolumn: %d\n", cutLine, nextColumn)
	}
	b.WriteString(window.String())
	out := strings.TrimRight(b.String(), "\n")
	// A guessed offset past the end used to return only "lines: N".
	// The model then read the same file again from line 1.
	pastEnd := lineNo > 0 && offset > lineNo && kept == 0
	if !notePastEnd || !pastEnd {
		return out, nil
	}
	body, err := readWindow(ctx, full, 1, 1, limit, false)
	if err != nil {
		return "", err
	}
	note := fmt.Sprintf("offset: %d is past the end\n", offset)
	line, rest, found := strings.Cut(body, "\n")
	if !found {
		return line + "\n" + strings.TrimRight(note, "\n"), nil
	}
	return line + "\n" + note + rest, nil
}

// byteColumn is the byte index of a 1-based column, snapped forward to a rune boundary.
func byteColumn(text string, column int) int {
	start := column - 1
	if start > len(text) {
		return len(text)
	}
	if start < 0 {
		return 0
	}
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return start
}

// clipBytes keeps text up to room bytes and does not split a rune.
func clipBytes(text string, room int) (string, bool) {
	if len(text) <= room {
		return text, false
	}
	end := room
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	if end <= 0 {
		return "", true
	}
	return text[:end], true
}
