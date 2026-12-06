package openai

import (
	"testing"

	"github.com/kevinjom/co/internal/llm"
)

func TestWireContentNamesTheImageFile(t *testing.T) {
	const name = "20261206-215352.png"
	const full = "/Users/me/.co/sessions/abc/images/" + name
	content := llm.Text("what is this? " + name).WithImage(llm.Image{
		MIME:     "image/png",
		Data:     "abc",
		FileName: full,
	})

	got, ok := wireContent(content).([]wirePart)
	if !ok || len(got) != 2 {
		t.Fatalf("parts %#v", wireContent(content))
	}
	if got[0].Text != "what is this? "+full {
		t.Fatalf("text %q", got[0].Text)
	}
	if got[1].Type != "image_url" || got[1].ImageURL == nil || got[1].ImageURL.URL == "" {
		t.Fatalf("image %#v", got[1])
	}
}

func TestWireContentKeepsAMentionPath(t *testing.T) {
	content := llm.Text("see @shots/pic.jpg").WithImage(llm.Image{
		MIME:     "image/jpeg",
		Data:     "abc",
		FileName: "/work/shots/pic.jpg",
	})
	got, ok := wireContent(content).([]wirePart)
	if !ok || len(got) != 2 {
		t.Fatalf("parts %#v", wireContent(content))
	}
	if got[0].Text != "see @shots/pic.jpg" {
		t.Fatalf("text %q", got[0].Text)
	}
}

func TestWireContentLeavesABareName(t *testing.T) {
	content := llm.Text("see shot.png").WithImage(llm.Image{
		MIME:     "image/png",
		Data:     "abc",
		FileName: "shot.png",
	})
	got, ok := wireContent(content).([]wirePart)
	if !ok || len(got) != 2 {
		t.Fatalf("parts %#v", wireContent(content))
	}
	if got[0].Text != "see shot.png" {
		t.Fatalf("text %q", got[0].Text)
	}
}
