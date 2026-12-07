package agent

import (
	"testing"

	"github.com/kevinjom/co/internal/llm"
)

// effortChat records the reasoning level a session pushes onto its client.
// enabled is false for a provider that does not send reasoning_effort.
type effortChat struct {
	scriptChat
	enabled bool
	level   string
}

func (c *effortChat) SetReasoningEffort(level string) {
	if !c.enabled {
		return
	}
	c.level = level
}

func TestSessionReasoningEffort(t *testing.T) {
	on := &effortChat{enabled: true}
	session := NewSession(on, "m", t.TempDir(), nil)
	if session.ReasoningEffort() != llm.DefaultReasoningEffort || on.level != llm.DefaultReasoningEffort {
		t.Fatalf("start session %q client %q", session.ReasoningEffort(), on.level)
	}

	session.SetReasoningEffort("low")
	session.SetReasoningEffort("  ")
	if session.ReasoningEffort() != "low" || on.level != "low" {
		t.Fatalf("after set session %q client %q", session.ReasoningEffort(), on.level)
	}

	off := &effortChat{}
	session.SetModel(off, "other")
	if off.level != "" || session.ReasoningEffort() != "low" {
		t.Fatalf("disabled client %q session %q", off.level, session.ReasoningEffort())
	}

	again := &effortChat{enabled: true}
	session.SetModel(again, "m")
	if again.level != "low" || session.ReasoningEffort() != "low" {
		t.Fatalf("restored client %q session %q", again.level, session.ReasoningEffort())
	}
}
