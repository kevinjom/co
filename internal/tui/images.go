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
		if err := os.Chmod(full, 0o600); err != nil {
			os.Remove(full)
			return "", fmt.Errorf("writing picture: %w", err)
		}
		return name, nil
	}
	return "", fmt.Errorf("writing picture: too many in one second")
}

func fileExists(full string) bool {
	_, err := os.Stat(full)
	return err == nil
}

// tokenPunct is the punctuation stripped from a token when reading a
// picture reference out of a message.
const tokenPunct = ".,;:!?()[]{}\"'`<>"

// imageRefs returns the pasted picture names in text, in order, without repeats.
// A name has to be the whole token. The last segment of a project path is not
// a pasted picture, and the result is empty for a message with no picture.
func imageRefs(text string) []string {
	seen := map[string]bool{}
	refs := []string{}
	for _, field := range strings.Fields(text) {
		ref := strings.Trim(field, tokenPunct)
		if !imageRef.MatchString(ref) || seen[ref] {
			continue
		}
		seen[ref] = true
		refs = append(refs, ref)
	}
	return refs
}

// imageRefsIn returns the pictures named in text, in order, without repeats.
// A pasted picture is a bare name whose file is in dir. An @ mention is a path
// whose file is an image in root. An empty dir or root does not fall back to
// the process working directory.
func imageRefsIn(dir, root, text string) []string {
	refs := []string{}
	for _, pic := range picturesIn(dir, root, text) {
		refs = append(refs, pic.name)
	}
	return refs
}

// picture is one image named in a message, ready to read.
type picture struct {
	name string
	full string
	mime string
}

// picturesIn finds each picture a message names. The paste name and an @ path
// are the same kind of reference: a file the turn sends as an image part.
func picturesIn(dir, root, text string) []picture {
	seen := map[string]bool{}
	out := []picture{}
	for _, field := range strings.Fields(text) {
		token := strings.Trim(field, tokenPunct)
		pic, ok := pictureAt(dir, root, token)
		if !ok || seen[pic.full] {
			continue
		}
		seen[pic.full] = true
		out = append(out, pic)
	}
	return out
}

// pictureAt resolves one token. A timestamp name is a pasted file in dir.
// A token that starts with @ is a path in root, and only an image file counts.
func pictureAt(dir, root, token string) (picture, bool) {
	if imageRef.MatchString(token) {
		full, err := imagePath(dir, token)
		if err == nil && fileExists(full) {
			return picture{name: token, full: full, mime: "image/png"}, true
		}
	}
	rel, ok := mentionPath(token)
	if !ok {
		return picture{}, false
	}
	mime, ok := imageMIME(rel)
	if !ok {
		return picture{}, false
	}
	full, err := projectImage(root, rel)
	if err != nil {
		return picture{}, false
	}
	return picture{name: rel, full: full, mime: mime}, true
}

// mentionPath is the path inside an @token. A bare path is not a mention.
func mentionPath(token string) (string, bool) {
	if !strings.HasPrefix(token, "@") || len(token) < 2 {
		return "", false
	}
	return token[1:], true
}

// imageMIME reports the data-URL type for an image file name.
func imageMIME(name string) (string, bool) {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png", true
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	case ".gif":
		return "image/gif", true
	case ".webp":
		return "image/webp", true
	default:
		return "", false
	}
}

// projectImage is the file for rel inside root.
// root must be the working directory. An empty root is refused, and a symlink
// that leaves root is refused, so a mention cannot read another directory.
func projectImage(root, rel string) (string, error) {
	rel = path.Clean(rel)
	if root == "" || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) {
		return "", fmt.Errorf("%s is not a picture in the working directory", rel)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", err
	}
	full := filepath.Join(realRoot, filepath.FromSlash(rel))
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", err
	}
	back, err := filepath.Rel(realRoot, real)
	if err != nil || back == ".." || strings.HasPrefix(back, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is not a picture in the working directory", rel)
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a picture in the working directory", rel)
	}
	return real, nil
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

// loadImages turns picture references in the lines into wire images.
// A pasted name and an @ image path both count. A file that is gone is
// skipped, so the turn still runs.
func loadImages(dir, root string, lines []string) []llm.Image {
	images := []llm.Image{}
	for _, pic := range picturesIn(dir, root, strings.Join(lines, "\n")) {
		raw, err := os.ReadFile(pic.full)
		if err != nil {
			continue
		}
		images = append(images, llm.Image{
			MIME:     pic.mime,
			Data:     base64.StdEncoding.EncodeToString(raw),
			FileName: pic.full,
		})
	}
	return images
}
