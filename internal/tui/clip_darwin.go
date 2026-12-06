//go:build darwin

package tui

import (
	"encoding/base64"
	"errors"
	"os/exec"
	"strings"
)

// errNoImage reports a clipboard that holds no picture.
var errNoImage = errors.New("clipboard has no image")

// The terminal never carries image bytes, so the pasteboard is read from the
// platform. pngpaste is the usual tool; the osascript fallback keeps a stock
// macOS working with nothing installed. Base64 keeps the picture exact across
// the pipe.
const osascriptPaste = `use framework "Foundation"
use framework "AppKit"
set pb to current application's NSPasteboard's generalPasteboard()
if (pb's availableTypeFromArray:{current application's NSPasteboardTypePNG}) is missing value then return ""
set d to (pb's dataForType:(current application's NSPasteboardTypePNG))
if d is missing value then return ""
return (d's base64EncodedStringWithOptions:0) as text`

// clipboardImage returns the clipboard picture and its MIME type.
// Only PNG is asked for, since it is the one type both readers hand back
// without conversion.
func clipboardImage() (mime string, data []byte, err error) {
	if path, lookErr := exec.LookPath("pngpaste"); lookErr == nil {
		out, runErr := exec.Command(path).Output()
		if runErr == nil && len(out) > 0 {
			return "image/" + imageExt, out, nil
		}
	}
	out, runErr := exec.Command("osascript", "-e", osascriptPaste).Output()
	if runErr != nil {
		return "", nil, errNoImage
	}
	text := strings.TrimSpace(string(out))
	if text == "" {
		return "", nil, errNoImage
	}
	raw, decErr := base64.StdEncoding.DecodeString(text)
	if decErr != nil || len(raw) == 0 {
		return "", nil, errNoImage
	}
	return "image/" + imageExt, raw, nil
}
