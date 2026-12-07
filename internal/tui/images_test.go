package tui

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kevinjom/co/internal/llm"
)

func freezeImageClock(t *testing.T, at time.Time) {
	t.Helper()
	prev := imageNow
	imageNow = func() time.Time { return at }
	t.Cleanup(func() { imageNow = prev })
}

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
	info, err := os.Stat(filepath.Join(dir, ref))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("picture mode %o", info.Mode().Perm())
	}
}

func TestSaveImageAvoidsANameTaken(t *testing.T) {
	freezeImageClock(t, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	dir := t.TempDir()
	first, err := saveImage(dir, []byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := saveImage(dir, []byte("two"))
	if err != nil {
		t.Fatal(err)
	}
	if first != "20260102-030405.png" || second != "20260102-030405-1.png" {
		t.Fatalf("names %s %s", first, second)
	}
	raw, err := os.ReadFile(filepath.Join(dir, first))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "one" {
		t.Fatalf("first body %q", raw)
	}
}

func TestSaveImageKeepsConcurrentPictures(t *testing.T) {
	freezeImageClock(t, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	dir := t.TempDir()
	const n = 8
	var wg sync.WaitGroup
	refs := make([]string, n)
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			refs[i], errs[i] = saveImage(dir, []byte{byte(i + 1)})
		}(i)
	}
	wg.Wait()
	seen := map[string]bool{}
	for i := range n {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if seen[refs[i]] {
			t.Fatalf("duplicate name %s", refs[i])
		}
		seen[refs[i]] = true
		raw, err := os.ReadFile(filepath.Join(dir, refs[i]))
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) != 1 || raw[0] != byte(i+1) {
			t.Fatalf("picture %d body %q", i, raw)
		}
	}
}

func TestSaveImageRejectsNoPixels(t *testing.T) {
	if _, err := saveImage(t.TempDir(), nil); err == nil {
		t.Fatal("expected an error")
	}
}

func TestImageRefsFindsReferencesInOrder(t *testing.T) {
	text := "look at 20260101-101010.png and 20260101-101011.png" +
		" then 20260101-101010.png again, plus 20260101-101012-2.png."
	got := imageRefs(text)
	want := []string{
		"20260101-101010.png",
		"20260101-101011.png",
		"20260101-101012-2.png",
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
		"site/public/favicon.png",
		"see secret.png",
		"dir/20260101-101010.png",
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

func TestImageForRejectsAnEmptyDir(t *testing.T) {
	ref := "20260101-101010.png"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ref), []byte("pixels"), 0o600); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})
	if _, _, err := imageFor("", ref); err == nil {
		t.Fatal("empty dir read the working directory")
	}
	if images := loadImages("", "", []string{"look at " + ref}); len(images) != 0 {
		t.Fatalf("loaded %d", len(images))
	}
	if err := os.WriteFile(filepath.Join(dir, "shot.png"), []byte("pixels"), 0o644); err != nil {
		t.Fatal(err)
	}
	if images := loadImages("", "", []string{"look at @shot.png"}); len(images) != 0 {
		t.Fatalf("@ mention loaded %d from the process directory", len(images))
	}
}

func TestLoadImagesSkipsAFileThatIsGone(t *testing.T) {
	dir := t.TempDir()
	ref, err := saveImage(dir, []byte("pixels"))
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{"look at " + ref + " and 20260101-000000.png"}
	images := loadImages(dir, "", lines)
	if len(images) != 1 {
		t.Fatalf("images %d", len(images))
	}
	if images[0].FileName != filepath.Join(dir, ref) {
		t.Fatalf("name %q", images[0].FileName)
	}
}

func TestImageRefsInSkipsANameWithNoFile(t *testing.T) {
	dir := t.TempDir()
	text := "site/public/favicon.png 20260101-101010.png"
	if got := imageRefsIn(dir, "", text); len(got) != 0 {
		t.Fatalf("refs %q", got)
	}
	if got := imageRefsIn("", "", "20260101-101010.png"); len(got) != 0 {
		t.Fatalf("empty dir refs %q", got)
	}
}

func TestLoadImagesIsEmptyForTextOnly(t *testing.T) {
	if images := loadImages(t.TempDir(), "", []string{"just text"}); len(images) != 0 {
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
	if got := caretAfterRef(value, ref); got != len([]rune(value[:strings.Index(value, ref)+len(ref)])) {
		t.Fatalf("caret %d in %q", got, value)
	}
}

func TestMentionedImageLoadsLikeAPaste(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "shots"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "shots", "pic.jpg"), []byte("pixels"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ref, err := saveImage(dir, []byte("pasted"))
	if err != nil {
		t.Fatal(err)
	}
	line := "compare " + ref + " with @shots/pic.jpg and @shots/pic.jpg again"
	got := imageRefsIn(dir, root, line)
	want := []string{ref, "shots/pic.jpg"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("refs %q", got)
	}
	images := loadImages(dir, root, []string{line})
	if len(images) != 2 {
		t.Fatalf("images %d", len(images))
	}
	if images[0].FileName != filepath.Join(dir, ref) || images[0].MIME != "image/png" {
		t.Fatalf("paste %+v", images[0])
	}
	file, err := filepath.EvalSymlinks(filepath.Join(root, "shots", "pic.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if images[1].FileName != file || images[1].MIME != "image/jpeg" {
		t.Fatalf("mention %+v", images[1])
	}
	raw, err := base64.StdEncoding.DecodeString(images[1].Data)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "pixels" {
		t.Fatalf("body %q", raw)
	}
}

func TestMentionedImageIgnoresABareProjectPath(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "secret.png"), []byte("pixels"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"secret.png", "see secret.png", "@note.go", "@missing.png"} {
		if got := imageRefsIn("", root, text); len(got) != 0 {
			t.Fatalf("%q gave %q", text, got)
		}
	}
	if got := imageRefsIn("", root, "see @secret.png."); len(got) != 1 || got[0] != "secret.png" {
		t.Fatalf("refs %q", got)
	}
}

func TestMentionedImageStaysInsideTheRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.png"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(root, "link.png")); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"@../secret.png", "@link.png", "@/tmp/secret.png"} {
		if got := imageRefsIn("", root, text); len(got) != 0 {
			t.Fatalf("%q gave %q", text, got)
		}
	}
}

func TestCaretAfterRefCountsRunes(t *testing.T) {
	ref := "20260101-101010.png"
	value := insertImageRef("你好", ref)
	at := strings.LastIndex(value, ref)
	want := len([]rune(value[:at+len(ref)]))
	got := caretAfterRef(value, ref)
	if got != want {
		t.Fatalf("caret %d want %d", got, want)
	}
	if got == at+len(ref) {
		t.Fatal("caret used a byte offset")
	}
}
