package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func listDirSchema() Schema {
	return Schema{
		Name:        "list_dir",
		Description: "List one directory level. Each entry is marked file or dir. A symlink to a directory is marked dir. Path defaults to the working directory.",
		Parameters: objectSchema(
			map[string]any{
				"path": stringProp("Directory to list, relative to the working directory. Defaults to ."),
			},
			[]string{},
		),
	}
}

func (s *Set) listDir(_ context.Context, args map[string]any) (string, error) {
	path, err := optionalPath(args)
	if err != nil {
		return "", err
	}
	full, err := resolve(s.root, path)
	if err != nil {
		return "", err
	}

	info, err := os.Stat(full)
	if err != nil {
		return "", fmt.Errorf("path %q: %w", path, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("path %q is not a directory", path)
	}

	entries, err := os.ReadDir(full)
	if err != nil {
		return "", fmt.Errorf("listing %q: %w", path, err)
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int {
		return strings.Compare(a.Name(), b.Name())
	})

	var b strings.Builder
	fmt.Fprintf(&b, "entries: %d\n", len(entries))
	for _, entry := range entries {
		kind := "file"
		if entry.IsDir() || symlinkDir(full, entry) {
			kind = "dir"
		}
		fmt.Fprintf(&b, "%s %s\n", kind, entry.Name())
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// symlinkDir reports a symlink whose target is a directory.
// DirEntry.IsDir is false for every symlink, including one that points at a directory.
func symlinkDir(dir string, entry os.DirEntry) bool {
	if entry.Type()&os.ModeSymlink == 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, entry.Name()))
	return err == nil && info.IsDir()
}
