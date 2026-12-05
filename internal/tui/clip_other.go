//go:build !darwin

package tui

import "errors"

// errNoImage reports a clipboard that holds no picture.
var errNoImage = errors.New("image paste needs macOS")

// clipboardImage returns the clipboard picture and its MIME type.
// Only the macOS pasteboard is reached here. Every other platform has no path
// for image bytes into a terminal.
func clipboardImage() (mime string, data []byte, err error) {
	return "", nil, errNoImage
}
