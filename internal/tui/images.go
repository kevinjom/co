package tui

import (
	"encoding/base64"
	"errors"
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

// imageNow is the clock for picture names. Tests freeze it.
var imageNow = time.Now

// saveImage writes data under dir and returns the file name to reference.
// The name carries the local time, so pictures keep their order.
// The create is exclusive, so two pastes in the same second keep both files.
func saveImage(dir string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", errNoImage
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("creating %s: %w", imageDir, err)
	}
	stamp := imageNow().Format("20060102-150405")
	for n := 0; n < 1000; n++ {
		name := stamp + "." + imageExt
		if n > 0 {
			name = fmt.Sprintf("%s-%d.%s", stamp, n, imageExt)
		}
		full := filepath.Join(dir, name)
		f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("writing picture: %w", err)
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if werr != nil {
			os.Remove(full)
			return "", fmt.Errorf("writing picture: %w", werr)
		}
		if cerr != nil {
			os.Remove(full)
			return "", fmt.Errorf("writing picture: %w", cerr)
		}
		return name, nil
	}
	return "", fmt.Errorf("writing picture: too many in one second")
}

func fileExists(full string) bool {
	_, err := os.Stat(full)
	return err == nil
}

// imageRefs returns the pasted picture names in text, in order, without repeats.
// A name has to be the whole token. The last segment of a project path is not
// a pasted picture, and the result is empty for a message with no picture.
func imageRefs(text string) []string {
	seen := map[string]bool{}
	refs := []string{}
	for _, field := range strings.Fields(text) {
		ref := strings.Trim(field, ".,;:!?()[]{}\"'`<>")
		if !imageRef.MatchString(ref) || seen[ref] {
			continue
		}
		seen[ref] = true
		refs = append(refs, ref)
	}
	return refs
}

// imageRefsIn returns the names from imageRefs whose file is in dir.
// An empty dir has none, so a mention cannot read the working directory.
func imageRefsIn(dir, text string) []string {
	refs := []string{}
	for _, ref := range imageRefs(text) {
		full, err := imagePath(dir, ref)
		if err != nil || !fileExists(full) {
			continue
		}
		refs = append(refs, ref)
	}
	return refs
}

// imagePath is the file for ref inside dir.
// dir must be the session picture folder. An empty dir is refused.
func imagePath(dir, ref string) (string, error) {
	if dir == "" || path.Base(ref) != ref || path.Ext(ref) != "."+imageExt {
		return "", fmt.Errorf("%s is not a picture in %s", ref, imageDir)
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	full := filepath.Join(root, ref)
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is not a picture in %s", ref, imageDir)
	}
	return full, nil
}

// imageFor reads a pasted picture from dir into a wire image.
func imageFor(dir, ref string) (mime string, data string, err error) {
	full, err := imagePath(dir, ref)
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
// The offset counts runes, which is what the composer caret uses.
func caretAfterRef(value, ref string) int {
	if at := strings.LastIndex(value, ref); at >= 0 {
		return len([]rune(value[:at+len(ref)]))
	}
	return len([]rune(value))
}

// loadImages turns the picture names in the lines into wire images.
// A name whose file is gone is skipped, so the turn still runs.
func loadImages(dir string, lines []string) []llm.Image {
	images := []llm.Image{}
	for _, ref := range imageRefsIn(dir, strings.Join(lines, "\n")) {
		mime, data, err := imageFor(dir, ref)
		if err != nil {
			continue
		}
		images = append(images, llm.Image{MIME: mime, Data: data, FileName: path.Base(ref)})
	}
	return images
}
