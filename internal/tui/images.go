package tui

import (
	"encoding/base64"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/kevinjom/co/internal/llm"
	"github.com/kevinjom/co/internal/transcript"
)

// imageDir is the folder inside a session directory that holds pasted pictures.
// The folder sits under ~/.co/projects/<project>/sessions/<id>, so a picture is
// session data and never a file of the project.
const imageDir = "images"

// imageExt is the written format. The macOS pasteboard read is PNG.
const imageExt = "png"

// imageRef is a reference to a pasted picture inside a message: the bare file
// name in the session image folder, one token.
var imageRef = transcript.ImageRef

// saveImage writes data under dir and returns the file name to reference.
// The name carries the local time, so pictures keep their order.
func saveImage(dir string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", errNoImage
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("creating %s: %w", imageDir, err)
	}
	name := time.Now().Format("20060102-150405") + "." + imageExt
	full := filepath.Join(dir, name)
	for n := 1; fileExists(full); n++ {
		full = filepath.Join(dir, fmt.Sprintf("%s-%d.%s", strings.TrimSuffix(name, "."+imageExt), n, imageExt))
	}
	if err := os.WriteFile(full, data, 0o600); err != nil {
		return "", fmt.Errorf("writing picture: %w", err)
	}
	return filepath.Base(full), nil
}

func fileExists(full string) bool {
	_, err := os.Stat(full)
	return err == nil
}

// imageRefs returns the pasted picture names in text, in order, without repeats.
// The result is empty for a message with no picture.
func imageRefs(text string) []string {
	found := imageRef.FindAllString(text, -1)
	seen := map[string]bool{}
	refs := []string{}
	for _, ref := range found {
		if !strings.HasSuffix(ref, "."+imageExt) || seen[ref] {
			continue
		}
		seen[ref] = true
		refs = append(refs, ref)
	}
	return refs
}

// imageFor reads a pasted picture from dir into a wire image.
func imageFor(dir, ref string) (mime string, data string, err error) {
	if path.Base(ref) != ref || path.Ext(ref) != "."+imageExt {
		return "", "", fmt.Errorf("%s is not a picture in %s", ref, imageDir)
	}
	full, err := filepath.Abs(filepath.Join(dir, filepath.FromSlash(ref)))
	if err != nil {
		return "", "", err
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return "", "", err
	}
	return "image/" + imageExt, base64.StdEncoding.EncodeToString(raw), nil
}

// insertImageRef appends a picture reference to the composer text, on the last
// line, so the composer reads the same as a hand-written mention.
func insertImageRef(value, ref string) string {
	value = strings.TrimRight(value, "\n")
	if value == "" {
		return ref + " "
	}
	if strings.HasSuffix(value, " ") {
		return value + ref + " "
	}
	return value + " " + ref + " "
}

// caretAfterRef returns the caret offset just past the reference in value.
func caretAfterRef(value, ref string) int {
	if at := strings.LastIndex(value, ref); at >= 0 {
		return at + len(ref)
	}
	return len([]rune(value))
}

// loadImages turns the picture names in the lines into wire images.
// A name whose file is gone is skipped, so the turn still runs.
func loadImages(dir string, lines []string) []llm.Image {
	images := []llm.Image{}
	for _, ref := range imageRefs(strings.Join(lines, "\n")) {
		mime, data, err := imageFor(dir, ref)
		if err != nil {
			continue
		}
		images = append(images, llm.Image{MIME: mime, Data: data, FileName: path.Base(ref)})
	}
	return images
}
