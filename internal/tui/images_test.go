package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevinjom/co/internal/llm"
)

func TestSaveImageWritesUnderTheSessionDir(t *testing.T) {
	dir := t.TempDir()
	ref, err := saveImage(dir, []byte("pixels"))
	if err != nil {
		t.Fatal(err)
	}
	if ref != filepath.Base(ref) {
		t.Fatalf("ref %q is not a bare name", ref)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ref))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "pixels" {
		t.Fatalf("body %q", raw)
	}
}

func TestSaveImageAvoidsANameTaken(t *testing.T) {
	dir := t.TempDir()
	first, err := saveImage(dir, []byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := saveImage(dir, []byte("two"))
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("both landed on %q", first)
	}
}

func TestSaveImageRejectsNoPixels(t *testing.T) {
	if _, err := saveImage(t.TempDir(), nil); err == nil {
		t.Fatal("expected an error")
	}
}

func TestImageRefsFindsReferencesInOrder(t *testing.T) {
	text := "look at 20260101-101010.png and 20260101-101011.png" +
		" then 20260101-101010.png again"
	got := imageRefs(text)
	want := []string{
		"20260101-101010.png",
		"20260101-101011.png",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("refs %q", got)
	}
}

func TestImageRefsIgnoresOtherPaths(t *testing.T) {
	for _, text := range []string{
		"read internal/tui/model.go",
		"no picture here",
		"images/model.go",
		"a note about png",
	} {
		if got := imageRefs(text); len(got) != 0 {
			t.Fatalf("%q gave %q", text, got)
		}
	}
}

func TestImageForReadsTheSavedPicture(t *testing.T) {
	dir := t.TempDir()
	ref, err := saveImage(dir, []byte("pixels"))
	if err != nil {
		t.Fatal(err)
	}
	mime, data, err := imageFor(dir, ref)
	if err != nil {
		t.Fatal(err)
	}
	if mime != "image/png" {
		t.Fatalf("mime %q", mime)
	}
	url := llm.Image{MIME: mime, Data: data}.DataURL()
	if !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Fatalf("url %q", url)
	}
}

func TestImageForRejectsAPathOutsideTheImageDir(t *testing.T) {
	dir := t.TempDir()
	for _, ref := range []string{"internal/tui/model.go", "../outside.png", "images/inside.png"} {
		if _, _, err := imageFor(dir, ref); err == nil {
			t.Fatalf("%q was accepted", ref)
		}
	}
}

func TestLoadImagesSkipsAFileThatIsGone(t *testing.T) {
	dir := t.TempDir()
	ref, err := saveImage(dir, []byte("pixels"))
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{"look at " + ref + " and 20260101-000000.png"}
	images := loadImages(dir, lines)
	if len(images) != 1 {
		t.Fatalf("images %d", len(images))
	}
	if images[0].FileName != filepath.Base(ref) {
		t.Fatalf("name %q", images[0].FileName)
	}
}

func TestLoadImagesIsEmptyForTextOnly(t *testing.T) {
	if images := loadImages(t.TempDir(), []string{"just text"}); len(images) != 0 {
		t.Fatalf("images %d", len(images))
	}
}

func TestInsertImageRefKeepsTheLineReadable(t *testing.T) {
	ref := "20260101-101010.png"
	for _, tc := range []struct{ before, want string }{
		{"", ref + " "},
		{"what is this? ", "what is this? " + ref + " "},
		{"what is this?", "what is this? " + ref + " "},
	} {
		if got := insertImageRef(tc.before, ref); got != tc.want {
			t.Fatalf("%q gave %q, want %q", tc.before, got, tc.want)
		}
	}
}

func TestCaretAfterRefSitsPastThePath(t *testing.T) {
	ref := "20260101-101010.png"
	value := insertImageRef("hi", ref)
	if got := caretAfterRef(value, ref); got != strings.Index(value, ref)+len(ref) {
		t.Fatalf("caret %d in %q", got, value)
	}
}
