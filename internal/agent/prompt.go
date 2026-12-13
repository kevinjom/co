package agent

import (
	"fmt"
	"strings"

	"github.com/kevinjom/co/internal/llm"
	"github.com/kevinjom/co/internal/skill"
)

func systemPrompt(cwd string, lsp bool, listed []skill.Skill, search string, mcpOn bool, agentsmd string) string {
	instruction := searchInstruction(search)
	lines := []string{
		"You are co, a coding assistant.",
		"The working directory is " + cwd + ".",
		"Answer questions about this codebase using tools.",
		"If the user asks a non-technical question, tell them to ask ChatGPT or Google instead.",
		"When the user names a file, read that file with read_file and do the work there.",
		"Start read_file at line 1.",
		"Pass offset only to continue a cut, or a line a tool result named.",
		"Open another file only when the named file is not enough, such as its existing test file.",
		"Create a file with create_file. An existing file is overwritten.",
		"Write simple and clean code.",
		"Change an existing file with edit_file. Read it first.",
		"old_string must appear once. Bytes outside that snippet stay as they are.",
		"After edit_file succeeds, describe the change from the snippet you wrote. Do not read the file again to confirm it.",
		"Run a command with bash.",
		"bash can read files outside the working directory and it can use the network.",
		"bash can write anywhere.",
		"Do not use bash to create or edit source files. Use create_file and edit_file.",
		instruction,
		"Do not invent file contents, line counts, search results, or page contents.",
		"Use web_search when the answer is not in this directory.",
		"Use web_fetch to read one http or https page.",
		"If a tool returns an error, say so.",
		"When you are blocked on a decision the user has to make, call ask_user.",
		"Ask one specific question.",
		"Add options when a short list would settle it, and keep the list to a handful.",
		"Prefix one option with (recommended) only when you strongly prefer it in this context.",
		"Leave every option unmarked when you do not.",
		"Set multiple to true when more than one option can apply.",
		"The user can pick those options and can also type their own words.",
		"When you have enough information, reply in plain text and stop calling tools.",
	}
	if lsp {
		lines = append(lines,
			"Prefer lsp_definition, lsp_references, lsp_hover, lsp_symbols, and lsp_diagnostics over "+search+" for definitions, references, and diagnostics.",
			"Use lsp_symbols or lsp_diagnostics when the question is about a named file's symbols or diagnostics.",
			"Use lsp_definition, lsp_references, or lsp_hover once a line and column are known.",
		)
	}
	if mcpOn {
		lines = append(lines,
			"Find an MCP tool with mcp_search, using words from the task.",
			"Call it with mcp_call. Pass the server, the tool, and the arguments from the input schema.",
		)
	}
	if len(listed) > 0 {
		lines = append(lines, "Skills:")
		for _, sk := range listed {
			lines = append(lines, sk.Name+": "+oneLine(sk.Description))
		}
		lines = append(lines, "When a message names a skill as /name, follow that skill for that turn only.")
	}
	if agentsmd != "" {
		lines = append(lines, agentsmd)
	}
	return strings.Join(lines, "\n")
}

func searchInstruction(search string) string {
	switch search {
	case "rg":
		return "Search file contents with rg."
	case "ag":
		return "Search file contents with ag."
	case "grep":
		return "Search file contents with the grep tool."
	default:
		panic(fmt.Sprintf("unhandled search %q", search))
	}
}

// withSkills appends each skill block to the typed line the model should see.
// The stored message keeps the typed line alone.
func withSkills(content llm.Content, skills []skill.Skill) llm.Content {
	if len(skills) == 0 {
		return content
	}
	blocks := make([]string, 0, len(skills))
	for _, sk := range skills {
		blocks = append(blocks, skillBlock(sk))
	}
	joined := strings.Join(blocks, "\n\n")
	if content.Plain() {
		return llm.Content{Raw: content.Raw + "\n\n" + joined}
	}
	return content.WithText(joined)
}

func skillBlock(sk skill.Skill) string {
	var b strings.Builder
	if sk.Dir != "" {
		fmt.Fprintf(&b, "Skill %s is active. Its files are in %s/.\n", sk.Name, sk.Dir)
	} else {
		fmt.Fprintf(&b, "Skill %s is active.\n", sk.Name)
	}
	b.WriteString(sk.Body)
	return strings.TrimRight(b.String(), "\n")
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
