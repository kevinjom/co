package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListDirMarksASymlinkToADirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "note.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sub", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("note.txt", filepath.Join(root, "file-link")); err != nil {
		t.Fatal(err)
	}

	set := New(root)
	got, err := set.Run(t.Context(), "list_dir", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"dir sub", "dir link", "file note.txt", "file file-link"} {
		if !strings.Contains(got, want) {
			t.Fatalf("listing %q missing %q", got, want)
		}
	}
}
