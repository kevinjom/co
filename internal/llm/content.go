package llm

import (
	"encoding/json"
	"strings"
)

// Part is one piece of a message: text the model reads, or an image.
type Part struct {
	Type string `json:"type"`
	// Text is the text of a text part.
	Text string `json:"text,omitempty"`
	// Image is the image of an image part.
	Image *Image `json:"image,omitempty"`
}

// Image is a base64 image sent to the model.
type Image struct {
	MIME    string `json:"mime"`
	Data    string `json:"data"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	Resized bool   `json:"resized,omitempty"`
	// FileName is the path of the file. The request names it for the model,
	// so a pasted picture is not a name to search for in the project.
	FileName string `json:"file_name,omitempty"`
}

// Part kinds on the wire.
const (
	PartText  = "text"
	PartImage = "image"
)

// TextPart returns a text part.
func TextPart(text string) Part {
	return Part{Type: PartText, Text: text}
}

// Text returns a text-only body.
func Text(text string) Content {
	return Content{Raw: text}
}

// ImagePart returns an image part.
func ImagePart(img Image) Part {
	return Part{Type: PartImage, Image: &img}
}

// Content is the message body: either plain text or an ordered list of parts.
// The wire keeps both forms, because text-only requests stay shorter and older
// servers only accept a string.
type Content struct {
	// Plain text is the body when Parts is empty.
	Raw string
	// Parts is the ordered body when it carries images.
	Parts []Part
}

// Plain reports that the body is text only.
func (c Content) Plain() bool {
	return len(c.Parts) == 0
}

// Text joins the text parts and ignores images.
func (c Content) Text() string {
	if c.Plain() {
		return c.Raw
	}
	var b strings.Builder
	for _, part := range c.Parts {
		if part.Type != PartText || part.Text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(part.Text)
	}
	return b.String()
}

// Images returns each image part, in order.
func (c Content) Images() []Image {
	out := []Image{}
	for _, part := range c.Parts {
		if part.Type == PartImage && part.Image != nil {
			out = append(out, *part.Image)
		}
	}
	return out
}

// WithText returns a copy with a text part appended.
func (c Content) WithText(text string) Content {
	if text == "" {
		return c
	}
	if c.Plain() {
		if c.Raw == "" {
			return Content{Parts: []Part{TextPart(text)}}
		}
		return Content{Parts: []Part{TextPart(c.Raw), TextPart(text)}}
	}
	return Content{Parts: append(append([]Part{}, c.Parts...), TextPart(text))}
}

// WithImage returns a copy with an image part appended.
func (c Content) WithImage(img Image) Content {
	parts := c.Parts
	if parts == nil && c.Raw != "" {
		parts = []Part{TextPart(c.Raw)}
	}
	return Content{Parts: append(append([]Part{}, parts...), ImagePart(img))}
}

// MarshalJSON sends the plain text form as a string and the parts form as an array.
func (c Content) MarshalJSON() ([]byte, error) {
	if c.Plain() {
		return json.Marshal(c.Raw)
	}
	return json.Marshal(c.Parts)
}

// UnmarshalJSON reads both forms.
func (c *Content) UnmarshalJSON(data []byte) error {
	c.Raw = ""
	c.Parts = nil
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	if data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		c.Raw = text
		return nil
	}
	var parts []Part
	if err := json.Unmarshal(data, &parts); err != nil {
		return err
	}
	c.Parts = parts
	return nil
}

var _ json.Marshaler = Content{}

// DataURL is the image as a data URL for the request.
func (i Image) DataURL() string {
	mime := i.MIME
	if mime == "" {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + i.Data
}
